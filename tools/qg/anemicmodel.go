package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	anemicModelTacticalPatternsPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	anemicModelLibraryPrefix               = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
	anemicModelRule                        = "QG-010/QG-006/QG-011 subset"
	anemicModelMutationRule                = "QG-008/QG-011 subset"
)

// AnemicModelAnalyzer checks the limited QG-010/QG-006/QG-011 and
// QG-008/QG-011 subset for consumer packages that use the exact SeedWorks
// AnemicModel interface.
var AnemicModelAnalyzer = &analysis.Analyzer{
	Name:             "anemicmodel",
	Doc:              "QG-010/QG-006/QG-011 and QG-008/QG-011 limited subset: in consumer packages outside the DigiTFactory library, concrete local structs named with suffix AnemicModel (including AnemicModel itself) must implement the exact seedworks/tacticalpatterns.AnemicModel interface (go/types identity) with a value or pointer receiver, and local implementations must not expose exported fields (including exported embedded field names) or exported Set* methods; the QG-008/QG-011 direct receiver mutation subset rejects pointer-receiver methods of local implementations that assign to or otherwise directly mutate receiver fields (field assignment/compound assignment, increment/decrement, field indexing, *receiver assignment, delete and clear); local copies such as candidate := *receiver are accepted and value-receiver field writes are ignored because they do not mutate the original; generated and _test.go files are excluded. This is not full QG-010/QG-006/QG-011 or QG-008/QG-011 validation: QG-013/QG-014/QG-015 marker and value-object rules have no direct Go analog because ValueObject=any with no marker, and mutation through pointer aliases, method calls, or interprocedural flows is not exhaustively proven",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              anemicModelRun,
}

func anemicModelRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if pass.Pkg.Scope() == nil || anemicModelIsFrameworkPackage(pass.Pkg.Path()) {
		return nil, nil
	}

	anemicModel := anemicModelInterface(pass)
	if anemicModel == nil {
		return nil, nil
	}
	productionFiles := anemicModelProductionFiles(pass)

	for _, name := range pass.Pkg.Scope().Names() {
		typeName, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		if !anemicModelInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}

		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		if _, isInterface := named.Underlying().(*types.Interface); isInterface {
			continue
		}
		structure, isStruct := named.Underlying().(*types.Struct)

		implements := types.Implements(named, anemicModel) ||
			types.Implements(types.NewPointer(named), anemicModel)
		if isStruct && strings.HasSuffix(typeName.Name(), "AnemicModel") && !implements {
			pass.Reportf(
				typeName.Pos(),
				"%s: type %s is named with suffix AnemicModel but does not implement exact %s.AnemicModel with a value or pointer receiver",
				anemicModelRule,
				typeName.Name(),
				anemicModelTacticalPatternsPackagePath,
			)
			continue
		}
		if !implements {
			continue
		}

		if structure != nil {
			for index := 0; index < structure.NumFields(); index++ {
				field := structure.Field(index)
				if field == nil || !field.Exported() {
					continue
				}
				position := field.Pos()
				if !position.IsValid() {
					position = typeName.Pos()
				}
				pass.Reportf(
					position,
					"%s: type %s implements exact AnemicModel but exposes exported field %s; anemic model state must stay immutable",
					anemicModelRule,
					typeName.Name(),
					field.Name(),
				)
			}
		}

		for index := 0; index < named.NumMethods(); index++ {
			method := named.Method(index)
			if method == nil || !method.Exported() || !strings.HasPrefix(method.Name(), "Set") {
				continue
			}
			if !anemicModelInProduction(pass, productionFiles, method.Pos()) {
				continue
			}
			position := method.Pos()
			if !position.IsValid() {
				position = typeName.Pos()
			}
			pass.Reportf(
				position,
				"%s: type %s implements exact AnemicModel but declares exported Set* method %s; anemic model state must stay immutable",
				anemicModelRule,
				typeName.Name(),
				method.Name(),
			)
		}
	}
	anemicModelCheckDirectReceiverMutations(pass, productionFiles, anemicModel)
	return nil, nil
}

func anemicModelCheckDirectReceiverMutations(
	pass *analysis.Pass,
	productionFiles map[*token.File]bool,
	anemicModel *types.Interface,
) {
	if pass == nil || pass.TypesInfo == nil || anemicModel == nil {
		return
	}
	info := pass.TypesInfo
	reported := make(map[token.Pos]bool)
	for _, file := range pass.Files {
		if file == nil || !anemicModelInProduction(pass, productionFiles, file.Pos()) {
			continue
		}
		for _, declaration := range file.Decls {
			method, ok := declaration.(*ast.FuncDecl)
			if !ok || method == nil || method.Name == nil || method.Recv == nil || method.Body == nil {
				continue
			}
			receiver := anemicModelReceiverVariable(method, info)
			if receiver == nil {
				continue
			}
			named := anemicModelPointerReceiverType(receiver)
			if named == nil || named.Obj() == nil || named.Obj().Pkg() != pass.Pkg {
				continue
			}
			if !anemicModelInProduction(pass, productionFiles, named.Obj().Pos()) {
				continue
			}
			if _, isStruct := named.Underlying().(*types.Struct); !isStruct {
				continue
			}
			implements := types.Implements(named, anemicModel) ||
				types.Implements(types.NewPointer(named), anemicModel)
			if !implements {
				continue
			}
			anemicModelInspectReceiverMutations(pass, method, receiver, named.Obj().Name(), reported)
		}
	}
}

func anemicModelReceiverVariable(method *ast.FuncDecl, info *types.Info) *types.Var {
	if method == nil || method.Recv == nil || info == nil {
		return nil
	}
	for _, field := range method.Recv.List {
		if field == nil {
			continue
		}
		for _, name := range field.Names {
			if name == nil || name.Name == "_" {
				continue
			}
			if variable, ok := info.Defs[name].(*types.Var); ok && variable != nil {
				return variable
			}
		}
	}
	return nil
}

func anemicModelPointerReceiverType(receiver *types.Var) *types.Named {
	if receiver == nil {
		return nil
	}
	pointer, ok := types.Unalias(receiver.Type()).(*types.Pointer)
	if !ok || pointer == nil {
		return nil
	}
	named, ok := types.Unalias(pointer.Elem()).(*types.Named)
	if !ok || named == nil {
		return nil
	}
	return named
}

func anemicModelInspectReceiverMutations(
	pass *analysis.Pass,
	method *ast.FuncDecl,
	receiver *types.Var,
	typeName string,
	reported map[token.Pos]bool,
) {
	if pass == nil || method == nil || method.Body == nil || receiver == nil {
		return
	}
	info := pass.TypesInfo
	report := func(position token.Pos) {
		if !position.IsValid() || reported[position] {
			return
		}
		reported[position] = true
		pass.Reportf(
			position,
			"%s: type %s pointer receiver method %s directly mutates AnemicModel receiver state; anemic model state must stay immutable",
			anemicModelMutationRule,
			typeName,
			method.Name.Name,
		)
	}
	ast.Inspect(method.Body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.AssignStmt:
			if node == nil {
				return true
			}
			for _, target := range node.Lhs {
				if anemicModelTargetMutatesReceiverState(target, info, receiver) {
					report(target.Pos())
				}
			}
		case *ast.IncDecStmt:
			if node != nil && anemicModelTargetMutatesReceiverState(node.X, info, receiver) {
				report(node.X.Pos())
			}
		case *ast.CallExpr:
			if node != nil && anemicModelBuiltinMutationCall(node, info, receiver) {
				report(node.Pos())
			}
		}
		return true
	})
}

func anemicModelTargetMutatesReceiverState(expression ast.Expr, info *types.Info, receiver *types.Var) bool {
	if expression == nil || info == nil || receiver == nil {
		return false
	}
	expression = anemicModelUnparen(expression)
	for {
		switch wrapped := expression.(type) {
		case *ast.IndexExpr:
			if wrapped == nil {
				return false
			}
			expression = anemicModelUnparen(wrapped.X)
		case *ast.IndexListExpr:
			if wrapped == nil {
				return false
			}
			expression = anemicModelUnparen(wrapped.X)
		case *ast.SliceExpr:
			if wrapped == nil {
				return false
			}
			expression = anemicModelUnparen(wrapped.X)
		default:
			goto target
		}
	}

target:
	switch expression := expression.(type) {
	case *ast.SelectorExpr:
		if expression == nil {
			return false
		}
		selection := info.Selections[expression]
		if selection == nil || selection.Kind() != types.FieldVal {
			return false
		}
		return anemicModelExprRootedInReceiver(expression.X, info, receiver)
	case *ast.StarExpr:
		if expression == nil {
			return false
		}
		return anemicModelExprRootedInReceiver(expression.X, info, receiver)
	}
	return false
}

func anemicModelExprRootedInReceiver(expression ast.Expr, info *types.Info, receiver *types.Var) bool {
	if expression == nil || info == nil || receiver == nil {
		return false
	}
	expression = anemicModelUnparen(expression)
	switch expression := expression.(type) {
	case *ast.Ident:
		if expression == nil || expression.Name == "_" {
			return false
		}
		return info.Uses[expression] == receiver
	case *ast.SelectorExpr:
		if expression == nil {
			return false
		}
		selection := info.Selections[expression]
		if selection == nil || selection.Kind() != types.FieldVal {
			return false
		}
		return anemicModelExprRootedInReceiver(expression.X, info, receiver)
	case *ast.IndexExpr:
		if expression == nil {
			return false
		}
		return anemicModelExprRootedInReceiver(expression.X, info, receiver)
	case *ast.IndexListExpr:
		if expression == nil {
			return false
		}
		return anemicModelExprRootedInReceiver(expression.X, info, receiver)
	case *ast.SliceExpr:
		if expression == nil {
			return false
		}
		return anemicModelExprRootedInReceiver(expression.X, info, receiver)
	case *ast.StarExpr:
		if expression == nil {
			return false
		}
		return anemicModelExprRootedInReceiver(expression.X, info, receiver)
	}
	return false
}

func anemicModelBuiltinMutationCall(call *ast.CallExpr, info *types.Info, receiver *types.Var) bool {
	if call == nil || info == nil || receiver == nil || call.Fun == nil || len(call.Args) == 0 {
		return false
	}
	identifier, ok := anemicModelUnparen(call.Fun).(*ast.Ident)
	if !ok || identifier == nil {
		return false
	}
	builtin, ok := info.Uses[identifier].(*types.Builtin)
	if !ok || builtin == nil {
		return false
	}
	switch builtin.Name() {
	case "delete", "clear":
		return anemicModelTargetMutatesReceiverState(call.Args[0], info, receiver)
	default:
		return false
	}
}

func anemicModelUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok || parenthesized == nil || parenthesized.X == nil {
			return expression
		}
		expression = parenthesized.X
	}
}

func anemicModelIsFrameworkPackage(path string) bool {
	return path == anemicModelLibraryPrefix || strings.HasPrefix(path, anemicModelLibraryPrefix+"/")
}

func anemicModelInterface(pass *analysis.Pass) *types.Interface {
	if pass == nil || pass.Pkg == nil {
		return nil
	}
	tacticalPatterns := findImportedPackage(pass.Pkg, anemicModelTacticalPatternsPackagePath, make(map[string]bool))
	if tacticalPatterns == nil || tacticalPatterns.Scope() == nil {
		return nil
	}
	typeName, ok := tacticalPatterns.Scope().Lookup("AnemicModel").(*types.TypeName)
	if !ok || typeName == nil {
		return nil
	}
	anemicModel, ok := types.Unalias(typeName.Type()).Underlying().(*types.Interface)
	if !ok || anemicModel == nil {
		return nil
	}
	return anemicModel.Complete()
}

func anemicModelProductionFiles(pass *analysis.Pass) map[*token.File]bool {
	productionFiles := make(map[*token.File]bool)
	if pass == nil || pass.Fset == nil {
		return productionFiles
	}
	for _, file := range pass.Files {
		if file == nil {
			continue
		}
		tokenFile := pass.Fset.File(file.Pos())
		if tokenFile == nil {
			continue
		}
		productionFiles[tokenFile] = !ast.IsGenerated(file) && !strings.HasSuffix(tokenFile.Name(), "_test.go")
	}
	return productionFiles
}

func anemicModelInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}
