package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const operationResultTacticalPatternsPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"

// OperationResultAnalyzer checks direct AggregateResult construction and
// duplicate specifications in direct tacticalpatterns.Commit chains.
var OperationResultAnalyzer = &analysis.Analyzer{
	Name:             "operationresult",
	Doc:              "QG-017, QG-023, and QG-025 direct AggregateResult construction and duplicate specification checks; this is not full runtime validation",
	URL:              qualityGateURL,
	Run:              operationResultRun,
	RunDespiteErrors: true,
}

type operationResultMethodKind uint8

const (
	operationResultUnknownMethod operationResultMethodKind = iota
	operationResultValidateCommand
	operationResultWithoutCommandValidation
	operationResultCommandValidateState
	operationResultCommandWithoutStateAssertions
	operationResultWithoutValidation
	operationResultValidateState
	operationResultToAggregateResult
	operationResultStateWithoutStateAssertions
)

type operationResultChainStep struct {
	call     *ast.CallExpr
	selector *ast.SelectorExpr
	kind     operationResultMethodKind
}

type operationResultDuplicateType struct {
	typeOfSpecification types.Type
	reported            bool
}

func operationResultRun(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil {
		return nil, nil
	}

	switch pass.Pkg.Path() {
	case resultPackagePath, invariantsPackagePath, operationResultTacticalPatternsPackagePath:
		return nil, nil
	}

	resultPackage := findImportedPackage(pass.Pkg, resultPackagePath, make(map[string]bool))
	if resultPackage == nil {
		return nil, nil
	}
	aggregateResult, ok := resultPackage.Scope().Lookup("AggregateResult").(*types.TypeName)
	if !ok {
		return nil, nil
	}

	constructors := operationResultConstructors(resultPackage)
	var commit *types.Func
	var builderMethods map[*types.Func]operationResultMethodKind
	if tacticalPatterns := findImportedPackage(pass.Pkg, operationResultTacticalPatternsPackagePath, make(map[string]bool)); tacticalPatterns != nil {
		commit, _ = tacticalPatterns.Scope().Lookup("Commit").(*types.Func)
		builderMethods = operationResultBuilderMethods(tacticalPatterns)
	}

	for _, file := range pass.Files {
		if !operationResultProductionFile(pass, file) {
			continue
		}
		parents := operationResultParentMap(file)
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.ReturnStmt:
				for _, returned := range node.Results {
					operationResultCheckReturn(pass, returned, parents, aggregateResult, constructors, commit, builderMethods)
				}
			case *ast.CompositeLit:
				if operationResultIsAggregateValue(pass.TypesInfo.TypeOf(node), aggregateResult) {
					pass.Reportf(node.Pos(), "QG-023 direct result constructor: construct AggregateResult through a direct tacticalpatterns.Commit chain")
				}
			case *ast.CallExpr:
				if operationResultIsNewAggregateResult(node, pass.TypesInfo, aggregateResult) || operationResultIsResultConstructor(node, pass.TypesInfo, constructors) {
					pass.Reportf(node.Pos(), "QG-023 direct result constructor: construct AggregateResult through a direct tacticalpatterns.Commit chain")
				}
				if !operationResultHasChainParent(node, parents) {
					if steps, rooted := operationResultParseCommitChain(node, pass.TypesInfo, commit, builderMethods); rooted {
						operationResultCheckDuplicates(pass, steps)
					}
				}
			}
			return true
		})
	}

	return nil, nil
}

func operationResultProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}

func operationResultParentMap(file *ast.File) map[ast.Node]ast.Node {
	parents := make(map[ast.Node]ast.Node)
	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if len(stack) != 0 {
			parents[node] = stack[len(stack)-1]
		}
		stack = append(stack, node)
		return true
	})
	return parents
}

func operationResultConstructors(resultPackage *types.Package) map[*types.Func]struct{} {
	constructors := make(map[*types.Func]struct{}, 3)
	for _, name := range []string{"NewAggregateResultSuccess", "NewAggregateResultException", "NewAggregateResultWithWarnings"} {
		if constructor, ok := resultPackage.Scope().Lookup(name).(*types.Func); ok {
			constructors[constructor.Origin()] = struct{}{}
		}
	}
	return constructors
}

func operationResultBuilderMethods(tacticalPatterns *types.Package) map[*types.Func]operationResultMethodKind {
	methods := make(map[*types.Func]operationResultMethodKind)
	add := func(receiverName, methodName string, kind operationResultMethodKind) {
		receiver, ok := tacticalPatterns.Scope().Lookup(receiverName).(*types.TypeName)
		if !ok {
			return
		}
		named, ok := types.Unalias(receiver.Type()).(*types.Named)
		if !ok {
			return
		}
		for index := 0; index < named.NumMethods(); index++ {
			method := named.Method(index)
			if method.Name() == methodName {
				methods[method.Origin()] = kind
				return
			}
		}
	}

	add("CommandValidationBuilder", "ValidateCommand", operationResultValidateCommand)
	add("CommandValidationBuilder", "WithoutCommandValidation", operationResultWithoutCommandValidation)
	add("CommandValidationBuilder", "ValidateState", operationResultCommandValidateState)
	add("CommandValidationBuilder", "WithoutStateAssertions", operationResultCommandWithoutStateAssertions)
	add("CommandValidationBuilder", "WithoutValidation", operationResultWithoutValidation)
	add("StateValidationBuilder", "ValidateState", operationResultValidateState)
	add("StateValidationBuilder", "ToAggregateResult", operationResultToAggregateResult)
	add("StateValidationBuilder", "WithoutStateAssertions", operationResultStateWithoutStateAssertions)
	return methods
}

func operationResultCheckReturn(
	pass *analysis.Pass,
	returned ast.Expr,
	parents map[ast.Node]ast.Node,
	aggregateResult *types.TypeName,
	constructors map[*types.Func]struct{},
	commit *types.Func,
	builderMethods map[*types.Func]operationResultMethodKind,
) {
	if !operationResultIsAggregatePointer(pass.TypesInfo.TypeOf(returned), aggregateResult) {
		return
	}
	if operationResultIsRawReturnedConstructor(returned, pass.TypesInfo, aggregateResult, constructors) {
		return
	}
	if operationResultInsideExecutorCallback(returned, parents, pass.TypesInfo) {
		return
	}

	valid := false
	if call, ok := operationResultUnparen(returned).(*ast.CallExpr); ok {
		steps, rooted := operationResultParseCommitChain(call, pass.TypesInfo, commit, builderMethods)
		valid = rooted && operationResultCanonicalChain(steps)
	}
	if !valid {
		pass.Reportf(returned.Pos(), "QG-017 AggregateResult return must be a direct tacticalpatterns.Commit chain using the canonical builder grammar")
	}
}

func operationResultParseCommitChain(
	call *ast.CallExpr,
	info *types.Info,
	commit *types.Func,
	builderMethods map[*types.Func]operationResultMethodKind,
) ([]operationResultChainStep, bool) {
	var reversed []operationResultChainStep
	current := call
	for current != nil {
		if operationResultIsCommitCall(current, info, commit) {
			steps := make([]operationResultChainStep, len(reversed))
			for index := range reversed {
				steps[len(reversed)-1-index] = reversed[index]
			}
			return steps, true
		}

		selector, ok := operationResultUnparen(current.Fun).(*ast.SelectorExpr)
		if !ok {
			return nil, false
		}
		kind := operationResultUnknownMethod
		if selection := info.Selections[selector]; selection != nil {
			if method, ok := selection.Obj().(*types.Func); ok {
				kind = builderMethods[method.Origin()]
			}
		}
		reversed = append(reversed, operationResultChainStep{call: current, selector: selector, kind: kind})

		receiver, ok := operationResultUnparen(selector.X).(*ast.CallExpr)
		if !ok {
			return nil, false
		}
		current = receiver
	}
	return nil, false
}

func operationResultCanonicalChain(steps []operationResultChainStep) bool {
	if len(steps) == 0 {
		return false
	}
	if len(steps) == 1 {
		return steps[0].kind == operationResultWithoutValidation
	}

	terminal := steps[len(steps)-1].kind
	if terminal == operationResultStateWithoutStateAssertions {
		return len(steps) == 2 && steps[0].kind == operationResultWithoutCommandValidation
	}
	if terminal == operationResultCommandWithoutStateAssertions {
		for _, step := range steps[:len(steps)-1] {
			if step.kind != operationResultValidateCommand {
				return false
			}
		}
		return true
	}
	if terminal != operationResultToAggregateResult {
		return false
	}

	beforeTerminal := steps[:len(steps)-1]
	if len(beforeTerminal) >= 2 && beforeTerminal[0].kind == operationResultWithoutCommandValidation {
		for _, step := range beforeTerminal[1:] {
			if step.kind != operationResultValidateState {
				return false
			}
		}
		return true
	}

	index := 0
	for index < len(beforeTerminal) && beforeTerminal[index].kind == operationResultValidateCommand {
		index++
	}
	if index == 0 || index == len(beforeTerminal) || beforeTerminal[index].kind != operationResultCommandValidateState {
		return false
	}
	index++
	for ; index < len(beforeTerminal); index++ {
		if beforeTerminal[index].kind != operationResultValidateState {
			return false
		}
	}
	return true
}

func operationResultCheckDuplicates(pass *analysis.Pass, steps []operationResultChainStep) {
	var commandTypes []operationResultDuplicateType
	var stateTypes []operationResultDuplicateType
	for _, step := range steps {
		var stage string
		var seen *[]operationResultDuplicateType
		switch step.kind {
		case operationResultValidateCommand:
			stage = "command"
			seen = &commandTypes
		case operationResultCommandValidateState, operationResultValidateState:
			stage = "state"
			seen = &stateTypes
		default:
			continue
		}
		if len(step.call.Args) == 0 {
			continue
		}
		specificationType := operationResultConcreteSpecificationType(pass.TypesInfo.TypeOf(step.call.Args[0]))
		if specificationType == nil {
			continue
		}

		duplicate := false
		for index := range *seen {
			if !types.Identical((*seen)[index].typeOfSpecification, specificationType) {
				continue
			}
			duplicate = true
			if !(*seen)[index].reported {
				pass.Reportf(step.selector.Sel.Pos(), "QG-025 duplicate %s specification type %s in the same %s stage", stage, operationResultSpecificationName(specificationType), stage)
				(*seen)[index].reported = true
			}
			break
		}
		if !duplicate {
			*seen = append(*seen, operationResultDuplicateType{typeOfSpecification: specificationType})
		}
	}
}

func operationResultConcreteSpecificationType(specificationType types.Type) types.Type {
	if specificationType == nil {
		return nil
	}
	for {
		specificationType = types.Unalias(specificationType)
		pointer, ok := specificationType.(*types.Pointer)
		if !ok {
			break
		}
		specificationType = pointer.Elem()
	}
	named, ok := specificationType.(*types.Named)
	if !ok || named.Obj() == nil {
		return nil
	}
	structure, ok := named.Underlying().(*types.Struct)
	if !ok || structure.NumFields() != 0 {
		// Like the .NET generic-rule check, only stateless specifications are
		// unambiguous duplicates. Input-aware instances may carry different input.
		return nil
	}
	return named
}

func operationResultInsideExecutorCallback(returned ast.Expr, parents map[ast.Node]ast.Node, info *types.Info) bool {
	var node ast.Node = returned
	for node != nil {
		parent := parents[node]
		switch parent := parent.(type) {
		case *ast.FuncDecl:
			return false
		case *ast.FuncLit:
			call, ok := parents[parent].(*ast.CallExpr)
			return ok && operationResultIsExecutorExecuteCall(call, info)
		}
		node = parent
	}
	return false
}

func operationResultIsExecutorExecuteCall(call *ast.CallExpr, info *types.Info) bool {
	selector, ok := operationResultUnparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	selection := info.Selections[selector]
	if selection == nil {
		return false
	}
	method, ok := selection.Obj().(*types.Func)
	if !ok || method.Name() != "Execute" || method.Pkg() == nil || method.Pkg().Path() != operationResultTacticalPatternsPackagePath {
		return false
	}
	signature, ok := method.Type().(*types.Signature)
	if !ok || signature.Recv() == nil {
		return false
	}
	receiver := types.Unalias(signature.Recv().Type())
	if pointer, ok := receiver.(*types.Pointer); ok {
		receiver = types.Unalias(pointer.Elem())
	}
	named, ok := receiver.(*types.Named)
	return ok && named.Obj() != nil && named.Obj().Name() == "AggregateExecutor"
}

func operationResultSpecificationName(specificationType types.Type) string {
	if named, ok := types.Unalias(specificationType).(*types.Named); ok && named.Obj() != nil {
		return named.Obj().Name()
	}
	return types.TypeString(specificationType, nil)
}

func operationResultIsRawReturnedConstructor(
	returned ast.Expr,
	info *types.Info,
	aggregateResult *types.TypeName,
	constructors map[*types.Func]struct{},
) bool {
	switch expression := operationResultUnparen(returned).(type) {
	case *ast.CompositeLit:
		return operationResultIsAggregateValue(info.TypeOf(expression), aggregateResult)
	case *ast.UnaryExpr:
		if expression.Op != token.AND {
			return false
		}
		literal, ok := operationResultUnparen(expression.X).(*ast.CompositeLit)
		return ok && operationResultIsAggregateValue(info.TypeOf(literal), aggregateResult)
	case *ast.CallExpr:
		return operationResultIsNewAggregateResult(expression, info, aggregateResult) || operationResultIsResultConstructor(expression, info, constructors)
	default:
		return false
	}
}

func operationResultIsAggregateValue(candidate types.Type, aggregateResult *types.TypeName) bool {
	return candidate != nil && aggregateResult != nil && types.Identical(types.Unalias(candidate), types.Unalias(aggregateResult.Type()))
}

func operationResultIsAggregatePointer(candidate types.Type, aggregateResult *types.TypeName) bool {
	if candidate == nil {
		return false
	}
	pointer, ok := types.Unalias(candidate).(*types.Pointer)
	return ok && operationResultIsAggregateValue(pointer.Elem(), aggregateResult)
}

func operationResultIsNewAggregateResult(call *ast.CallExpr, info *types.Info, aggregateResult *types.TypeName) bool {
	identifier, ok := operationResultUnparen(call.Fun).(*ast.Ident)
	if !ok {
		return false
	}
	builtin, ok := info.Uses[identifier].(*types.Builtin)
	return ok && builtin.Name() == "new" && operationResultIsAggregatePointer(info.TypeOf(call), aggregateResult)
}

func operationResultIsResultConstructor(call *ast.CallExpr, info *types.Info, constructors map[*types.Func]struct{}) bool {
	constructor := operationResultCalledFunction(call, info)
	if constructor == nil {
		return false
	}
	_, ok := constructors[constructor.Origin()]
	return ok
}

func operationResultIsCommitCall(call *ast.CallExpr, info *types.Info, commit *types.Func) bool {
	called := operationResultCalledFunction(call, info)
	return called != nil && commit != nil && called.Origin() == commit.Origin()
}

func operationResultCalledFunction(call *ast.CallExpr, info *types.Info) *types.Func {
	if call == nil {
		return nil
	}
	function := operationResultUnparen(call.Fun)
	for {
		switch instantiated := function.(type) {
		case *ast.IndexExpr:
			function = operationResultUnparen(instantiated.X)
		case *ast.IndexListExpr:
			function = operationResultUnparen(instantiated.X)
		default:
			goto resolved
		}
	}

resolved:
	var object types.Object
	switch function := function.(type) {
	case *ast.Ident:
		object = info.Uses[function]
	case *ast.SelectorExpr:
		object = info.Uses[function.Sel]
	}
	called, _ := object.(*types.Func)
	return called
}

func operationResultHasChainParent(call *ast.CallExpr, parents map[ast.Node]ast.Node) bool {
	var node ast.Node = call
	for {
		parent := parents[node]
		if parenthesized, ok := parent.(*ast.ParenExpr); ok {
			node = parenthesized
			continue
		}
		selector, ok := parent.(*ast.SelectorExpr)
		if !ok || selector.X != node {
			return false
		}
		outerCall, ok := parents[selector].(*ast.CallExpr)
		return ok && operationResultUnparen(outerCall.Fun) == selector
	}
}

func operationResultUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok {
			return expression
		}
		expression = parenthesized.X
	}
}
