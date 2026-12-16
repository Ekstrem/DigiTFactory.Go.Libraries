package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const publishableEventsPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"

// PublishableAnalyzer checks the limited direct/local event-publication subset
// of QG-112. The checked conversion supplies the runtime guard; this is not full
// publication-flow validation.
var PublishableAnalyzer = &analysis.Analyzer{
	Name:             "publishable",
	Doc:              "QG-112 direct/local runtime guard for event publication; this limited direct/local proof is not full publication-flow validation",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              runPublishable,
}

type publishableViolation int

const (
	publishableViolationNone publishableViolation = iota
	publishableViolationException
	publishableViolationUnknown
	publishableViolationAggregateResult
	publishableViolationUnchecked
)

type publishableContext struct {
	info                            *types.Info
	packageScope                    *types.Scope
	producer                        *types.Interface
	newDomainEvent                  *types.Func
	newDomainEventFromResult        *types.Func
	newDomainEventFromResultChecked *types.Func
	domainEvent                     types.Type
	aggregateResult                 types.Type
	exception                       *types.Const
	unknown                         *types.Const
	resultStatusField               int
	initializers                    map[*types.Var]ast.Expr
}

func runPublishable(pass *analysis.Pass) (any, error) {
	eventsPkg := findImportedPackage(pass.Pkg, publishableEventsPackagePath, make(map[string]bool))
	resultPkg := findImportedPackage(pass.Pkg, resultPackagePath, make(map[string]bool))
	if eventsPkg == nil || resultPkg == nil {
		return nil, nil
	}

	producerName, ok := eventsPkg.Scope().Lookup("EventBusProducer").(*types.TypeName)
	if !ok {
		return nil, nil
	}
	producer, ok := producerName.Type().Underlying().(*types.Interface)
	if !ok {
		return nil, nil
	}
	producer = producer.Complete()
	if !publishableProducerMethods(producer) {
		return nil, nil
	}

	domainEventName, ok := eventsPkg.Scope().Lookup("DomainEvent").(*types.TypeName)
	if !ok {
		return nil, nil
	}
	aggregateResultName, ok := resultPkg.Scope().Lookup("AggregateResult").(*types.TypeName)
	if !ok {
		return nil, nil
	}

	context := &publishableContext{
		info:                            pass.TypesInfo,
		packageScope:                    pass.Pkg.Scope(),
		producer:                        producer,
		newDomainEvent:                  publishablePackageFunction(eventsPkg, "NewDomainEvent"),
		newDomainEventFromResult:        publishablePackageFunction(eventsPkg, "NewDomainEventFromResult"),
		newDomainEventFromResultChecked: publishablePackageFunction(eventsPkg, "NewDomainEventFromResultChecked"),
		domainEvent:                     domainEventName.Type(),
		aggregateResult:                 aggregateResultName.Type(),
		exception:                       publishablePackageConstant(resultPkg, "Exception"),
		unknown:                         publishablePackageConstant(resultPkg, "Unknown"),
		resultStatusField:               -1,
		initializers:                    make(map[*types.Var]ast.Expr),
	}
	context.resultStatusField = publishableResultStatusField(context.domainEvent)

	for _, file := range pass.Files {
		if !publishableProductionFile(pass, file) {
			continue
		}
		context.publishableIndexInitializers(file)
	}

	for _, file := range pass.Files {
		if !publishableProductionFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			violation, event := context.publishablePublishViolation(call)
			if violation != publishableViolationNone {
				pass.Reportf(event.Pos(), "%s", publishableViolationMessage(violation))
			}
			return true
		})
	}

	return nil, nil
}

func publishableProductionFile(pass *analysis.Pass, file *ast.File) bool {
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go") && !ast.IsGenerated(file)
}

func publishableProducerMethods(producer *types.Interface) bool {
	publish := false
	publishAsync := false
	for index := 0; index < producer.NumMethods(); index++ {
		switch producer.Method(index).Name() {
		case "Publish":
			publish = true
		case "PublishAsync":
			publishAsync = true
		}
	}
	return publish && publishAsync
}

func publishablePackageFunction(pkg *types.Package, name string) *types.Func {
	function, _ := pkg.Scope().Lookup(name).(*types.Func)
	return function
}

func publishablePackageConstant(pkg *types.Package, name string) *types.Const {
	constant, _ := pkg.Scope().Lookup(name).(*types.Const)
	return constant
}

func publishableResultStatusField(domainEvent types.Type) int {
	structure, ok := types.Unalias(domainEvent).Underlying().(*types.Struct)
	if !ok {
		return -1
	}
	for index := 0; index < structure.NumFields(); index++ {
		if structure.Field(index).Name() == "ResultStatus" {
			return index
		}
	}
	return -1
}

func (context *publishableContext) publishableIndexInitializers(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.ValueSpec:
			context.publishableRecordInitializers(node.Names, node.Values)
		case *ast.AssignStmt:
			if node.Tok == token.DEFINE {
				names := make([]*ast.Ident, 0, len(node.Lhs))
				for _, expression := range node.Lhs {
					identifier, ok := expression.(*ast.Ident)
					if !ok {
						return true
					}
					names = append(names, identifier)
				}
				context.publishableRecordInitializers(names, node.Rhs)
			}
		}
		return true
	})
}

func (context *publishableContext) publishableRecordInitializers(names []*ast.Ident, values []ast.Expr) {
	if len(values) == 0 || (len(values) != 1 && len(values) != len(names)) {
		return
	}
	for index, name := range names {
		variable, ok := context.info.Defs[name].(*types.Var)
		if !ok || variable.Parent() == context.packageScope {
			continue
		}
		value := values[0]
		if len(values) == len(names) {
			value = values[index]
		}
		context.initializers[variable] = value
	}
}

func (context *publishableContext) publishablePublishViolation(call *ast.CallExpr) (publishableViolation, ast.Expr) {
	if len(call.Args) != 2 {
		return publishableViolationNone, nil
	}
	selector, ok := publishableUnparen(call.Fun).(*ast.SelectorExpr)
	if !ok || selector.Sel == nil || (selector.Sel.Name != "Publish" && selector.Sel.Name != "PublishAsync") {
		return publishableViolationNone, nil
	}
	selection, ok := context.info.Selections[selector]
	if !ok || selection.Kind() != types.MethodVal {
		return publishableViolationNone, nil
	}
	if _, ok := selection.Obj().(*types.Func); !ok {
		return publishableViolationNone, nil
	}
	receiverType := context.info.TypeOf(selector.X)
	if receiverType == nil || (!types.Implements(receiverType, context.producer) &&
		!types.Implements(types.NewPointer(receiverType), context.producer)) {
		return publishableViolationNone, nil
	}

	event := call.Args[1]
	return context.publishableEventViolation(event, make(map[*types.Var]bool)), event
}

func (context *publishableContext) publishableEventViolation(expression ast.Expr, seen map[*types.Var]bool) publishableViolation {
	expression = publishableUnparen(expression)
	switch expression := expression.(type) {
	case *ast.Ident:
		variable, initializer, ok := context.publishableLocalInitializer(expression)
		if !ok || seen[variable] {
			return publishableViolationNone
		}
		seen[variable] = true
		defer delete(seen, variable)
		return context.publishableEventViolation(initializer, seen)

	case *ast.CallExpr:
		function := context.publishableCalledFunction(expression)
		// This accepted case must remain before AggregateResult usage analysis:
		// the checked conversion rejects Exception and unknown states at runtime.
		if context.newDomainEventFromResultChecked != nil && function == context.newDomainEventFromResultChecked {
			return publishableViolationNone
		}
		if context.newDomainEventFromResult != nil && function == context.newDomainEventFromResult {
			return publishableViolationUnchecked
		}
		if context.newDomainEvent == nil || function != context.newDomainEvent {
			return publishableViolationNone
		}
		if len(expression.Args) > 5 {
			if violation := context.publishableDirectStatusViolation(expression.Args[5]); violation != publishableViolationNone {
				return violation
			}
		}
		for _, argument := range expression.Args {
			if context.publishableUsesAggregateResult(argument, make(map[*types.Var]bool)) {
				return publishableViolationAggregateResult
			}
		}

	case *ast.UnaryExpr:
		if expression.Op != token.AND {
			return publishableViolationNone
		}
		composite, ok := publishableUnparen(expression.X).(*ast.CompositeLit)
		if !ok || !publishableExactType(context.info.TypeOf(composite), context.domainEvent) {
			return publishableViolationNone
		}
		if status := context.publishableCompositeStatus(composite); status != nil {
			if violation := context.publishableDirectStatusViolation(status); violation != publishableViolationNone {
				return violation
			}
		}
		for _, element := range composite.Elts {
			if keyValue, ok := element.(*ast.KeyValueExpr); ok {
				element = keyValue.Value
			}
			if context.publishableUsesAggregateResult(element, make(map[*types.Var]bool)) {
				return publishableViolationAggregateResult
			}
		}
	}

	return publishableViolationNone
}

func (context *publishableContext) publishableLocalInitializer(identifier *ast.Ident) (*types.Var, ast.Expr, bool) {
	variable, ok := context.info.Uses[identifier].(*types.Var)
	if !ok {
		return nil, nil, false
	}
	initializer, ok := context.initializers[variable]
	return variable, initializer, ok
}

func (context *publishableContext) publishableCalledFunction(call *ast.CallExpr) *types.Func {
	var object types.Object
	switch function := publishableUnparen(call.Fun).(type) {
	case *ast.Ident:
		object = context.info.Uses[function]
	case *ast.SelectorExpr:
		if function.Sel != nil {
			object = context.info.Uses[function.Sel]
		}
	}
	called, _ := object.(*types.Func)
	return called
}

func (context *publishableContext) publishableDirectStatusViolation(expression ast.Expr) publishableViolation {
	return context.publishableDirectStatusViolationFrom(expression, make(map[*types.Var]bool))
}

func (context *publishableContext) publishableDirectStatusViolationFrom(expression ast.Expr, seen map[*types.Var]bool) publishableViolation {
	expression = publishableUnparen(expression)
	if identifier, ok := expression.(*ast.Ident); ok {
		if variable, initializer, ok := context.publishableLocalInitializer(identifier); ok && !seen[variable] {
			seen[variable] = true
			defer delete(seen, variable)
			return context.publishableDirectStatusViolationFrom(initializer, seen)
		}
	}

	var object types.Object
	switch expression := expression.(type) {
	case *ast.Ident:
		object = context.info.Uses[expression]
	case *ast.SelectorExpr:
		if expression.Sel != nil {
			object = context.info.Uses[expression.Sel]
		}
	}
	if context.exception != nil && object == context.exception {
		return publishableViolationException
	}
	if context.unknown != nil && object == context.unknown {
		return publishableViolationUnknown
	}
	return publishableViolationNone
}

func (context *publishableContext) publishableCompositeStatus(composite *ast.CompositeLit) ast.Expr {
	for index, element := range composite.Elts {
		if keyValue, ok := element.(*ast.KeyValueExpr); ok {
			if key, ok := keyValue.Key.(*ast.Ident); ok && key.Name == "ResultStatus" {
				return keyValue.Value
			}
			continue
		}
		if index == context.resultStatusField {
			return element
		}
	}
	return nil
}

func (context *publishableContext) publishableUsesAggregateResult(expression ast.Expr, seen map[*types.Var]bool) bool {
	if expression == nil {
		return false
	}
	expression = publishableUnparen(expression)
	if publishableExactOrPointerType(context.info.TypeOf(expression), context.aggregateResult) {
		return true
	}

	switch expression := expression.(type) {
	case *ast.Ident:
		variable, initializer, ok := context.publishableLocalInitializer(expression)
		if !ok || seen[variable] {
			return false
		}
		seen[variable] = true
		defer delete(seen, variable)
		return context.publishableUsesAggregateResult(initializer, seen)
	case *ast.SelectorExpr:
		return context.publishableUsesAggregateResult(expression.X, seen)
	case *ast.UnaryExpr:
		return context.publishableUsesAggregateResult(expression.X, seen)
	}
	return false
}

func publishableExactOrPointerType(candidate, wanted types.Type) bool {
	if candidate == nil || wanted == nil {
		return false
	}
	candidate = types.Unalias(candidate)
	if pointer, ok := candidate.(*types.Pointer); ok {
		candidate = types.Unalias(pointer.Elem())
	}
	return publishableExactType(candidate, wanted)
}

func publishableExactType(candidate, wanted types.Type) bool {
	return candidate != nil && wanted != nil && types.Identical(types.Unalias(candidate), types.Unalias(wanted))
}

func publishableUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok {
			return expression
		}
		expression = parenthesized.X
	}
}

func publishableViolationMessage(violation publishableViolation) string {
	switch violation {
	case publishableViolationException:
		return "QG-112 direct/local runtime guard: manual event uses result.Exception"
	case publishableViolationUnknown:
		return "QG-112 direct/local runtime guard: manual event uses result.Unknown"
	case publishableViolationAggregateResult:
		return "QG-112 direct/local runtime guard: manual event uses result.AggregateResult without a checked conversion"
	case publishableViolationUnchecked:
		return "QG-112 direct/local runtime guard: events.NewDomainEventFromResult is unchecked"
	default:
		return ""
	}
}
