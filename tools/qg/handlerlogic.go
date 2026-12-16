package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	handlerLogicTacticalPatternsPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	handlerLogicLibraryPrefix               = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
)

// HandlerLogicAnalyzer checks the limited Go subset of QG-202 and QG-203.
var HandlerLogicAnalyzer = &analysis.Analyzer{
	Name:             "handlerlogic",
	Doc:              "QG-202/QG-203 limited Go subset: in consumer production packages, local concrete struct types whose names end Handler are targets; aliases and interfaces are ignored. QG-202 subset: declared methods of the target that directly call exact seedworks/tacticalpatterns.NewAggregate are reported; handlers must coordinate through a command service, AggregateExecutor or provider-equivalent instead of constructing an aggregate. Only direct calls in handler methods are checked, not indirect helper/factory use; existing handlerscope checks for direct Commit/result/event constructors are not duplicated. QG-203 subset: identifiers resolved by go/types in the target's field types, method signatures and method bodies whose object name ends exactly Validator or Assertion (case-sensitive) are reported at the identifier; this is a limited name-based heuristic that misses lowercase validators and validation hidden behind generic helpers, and domain validation belongs in specifications. generated files, _test.go files and DigiTFactory framework packages are excluded, unresolved types without a resolved object are skipped, and this is not full QG-202/QG-203 validation.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              handlerLogicRun,
}

func handlerLogicRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	pkg := pass.Pkg
	if pkg.Scope() == nil || handlerLogicIsFrameworkPackage(pkg.Path()) {
		return nil, nil
	}

	productionFiles := handlerLogicProductionFiles(pass)
	targets := handlerLogicTargets(pass, productionFiles)
	if len(targets) == 0 {
		return nil, nil
	}
	newAggregate := handlerLogicNewAggregate(pkg)

	for _, file := range pass.Files {
		if file == nil || !handlerLogicFileIsProduction(pass, productionFiles, file) {
			continue
		}
		for _, declaration := range file.Decls {
			switch declaration := declaration.(type) {
			case *ast.GenDecl:
				if declaration == nil || declaration.Tok != token.TYPE {
					continue
				}
				for _, specification := range declaration.Specs {
					typeSpecification, ok := specification.(*ast.TypeSpec)
					if !ok || typeSpecification == nil || typeSpecification.Name == nil {
						continue
					}
					typeName, ok := pass.TypesInfo.Defs[typeSpecification.Name].(*types.TypeName)
					if !ok || typeName == nil || !targets[typeName] {
						continue
					}
					structType := handlerLogicStructType(typeSpecification.Type)
					if structType == nil || structType.Fields == nil {
						continue
					}
					for _, field := range structType.Fields.List {
						if field == nil || field.Type == nil {
							continue
						}
						handlerLogicCheckIdentifierReferences(pass, typeName, field.Type, "field type")
					}
				}
			case *ast.FuncDecl:
				if declaration == nil || declaration.Recv == nil || len(declaration.Recv.List) == 0 || declaration.Name == nil {
					continue
				}
				method, ok := pass.TypesInfo.Defs[declaration.Name].(*types.Func)
				if !ok || method == nil {
					continue
				}
				target := handlerLogicMethodTarget(method, targets)
				if target == nil {
					continue
				}
				if newAggregate != nil && declaration.Body != nil {
					handlerLogicCheckAggregateCalls(pass, target, declaration.Body, newAggregate)
				}
				if declaration.Type != nil {
					handlerLogicCheckIdentifierReferences(pass, target, declaration.Type, "method signature")
				}
				if declaration.Body != nil {
					handlerLogicCheckIdentifierReferences(pass, target, declaration.Body, "method body")
				}
			}
		}
	}
	return nil, nil
}

func handlerLogicIsFrameworkPackage(path string) bool {
	return path == handlerLogicLibraryPrefix || strings.HasPrefix(path, handlerLogicLibraryPrefix+"/")
}

func handlerLogicProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func handlerLogicInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}

func handlerLogicFileIsProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && productionFiles[tokenFile]
}

func handlerLogicTargets(pass *analysis.Pass, productionFiles map[*token.File]bool) map[*types.TypeName]bool {
	targets := make(map[*types.TypeName]bool)
	if pass == nil || pass.Pkg == nil || pass.Pkg.Scope() == nil {
		return targets
	}
	for _, name := range pass.Pkg.Scope().Names() {
		typeName, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() || !strings.HasSuffix(typeName.Name(), "Handler") {
			continue
		}
		if !handlerLogicInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		if _, ok := named.Underlying().(*types.Struct); !ok {
			continue
		}
		targets[typeName] = true
	}
	return targets
}

func handlerLogicStructType(expression ast.Expr) *ast.StructType {
	for {
		switch node := expression.(type) {
		case *ast.ParenExpr:
			if node == nil {
				return nil
			}
			expression = node.X
		case *ast.StructType:
			if node == nil {
				return nil
			}
			return node
		default:
			return nil
		}
	}
}

func handlerLogicMethodTarget(method *types.Func, targets map[*types.TypeName]bool) *types.TypeName {
	if method == nil || len(targets) == 0 {
		return nil
	}
	signature, ok := method.Type().(*types.Signature)
	if !ok || signature == nil || signature.Recv() == nil {
		return nil
	}
	receiverType := types.Unalias(signature.Recv().Type())
	if pointer, ok := receiverType.(*types.Pointer); ok && pointer != nil {
		receiverType = types.Unalias(pointer.Elem())
	}
	named, ok := receiverType.(*types.Named)
	if !ok || named == nil || named.Obj() == nil {
		return nil
	}
	typeName := named.Obj()
	if typeName == nil || !targets[typeName] {
		return nil
	}
	return typeName
}

func handlerLogicNewAggregate(pkg *types.Package) *types.Func {
	if pkg == nil {
		return nil
	}
	tacticalPatterns := findImportedPackage(pkg, handlerLogicTacticalPatternsPackagePath, make(map[string]bool))
	if tacticalPatterns == nil || tacticalPatterns.Scope() == nil {
		return nil
	}
	function, ok := tacticalPatterns.Scope().Lookup("NewAggregate").(*types.Func)
	if !ok || function == nil {
		return nil
	}
	if origin := function.Origin(); origin != nil {
		return origin
	}
	return function
}

func handlerLogicCheckAggregateCalls(pass *analysis.Pass, target *types.TypeName, body *ast.BlockStmt, newAggregate *types.Func) {
	if pass == nil || target == nil || body == nil || newAggregate == nil {
		return
	}
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || call == nil {
			return true
		}
		called := handlerLogicCalledFunction(call, pass.TypesInfo)
		if !handlerLogicSameFunction(called, newAggregate) {
			return true
		}
		pass.Reportf(
			call.Pos(),
			"QG-202 subset: Handler %s directly calls exact tacticalpatterns.NewAggregate; handlers must coordinate through a command service, AggregateExecutor or provider-equivalent instead of constructing an aggregate",
			target.Name(),
		)
		return true
	})
}

func handlerLogicCalledFunction(call *ast.CallExpr, info *types.Info) *types.Func {
	if call == nil || call.Fun == nil || info == nil {
		return nil
	}
	function := handlerLogicUnparen(call.Fun)
	for {
		switch node := function.(type) {
		case *ast.IndexExpr:
			if node == nil {
				return nil
			}
			function = handlerLogicUnparen(node.X)
		case *ast.IndexListExpr:
			if node == nil {
				return nil
			}
			function = handlerLogicUnparen(node.X)
		default:
			goto resolved
		}
	}

resolved:
	var object types.Object
	switch function := function.(type) {
	case *ast.Ident:
		if function != nil {
			object = info.Uses[function]
		}
	case *ast.SelectorExpr:
		if function != nil && function.Sel != nil {
			object = info.Uses[function.Sel]
		}
	}
	called, _ := object.(*types.Func)
	return called
}

func handlerLogicSameFunction(called, target *types.Func) bool {
	if called == nil || target == nil {
		return false
	}
	if called == target {
		return true
	}
	calledOrigin := called.Origin()
	targetOrigin := target.Origin()
	return calledOrigin != nil && targetOrigin != nil && calledOrigin == targetOrigin
}

func handlerLogicUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok || parenthesized == nil {
			return expression
		}
		expression = parenthesized.X
	}
}

func handlerLogicCheckIdentifierReferences(pass *analysis.Pass, target *types.TypeName, node ast.Node, context string) {
	if pass == nil || target == nil || node == nil || pass.TypesInfo == nil {
		return
	}
	ast.Inspect(node, func(current ast.Node) bool {
		identifier, ok := current.(*ast.Ident)
		if !ok || identifier == nil {
			return true
		}
		object := pass.TypesInfo.Uses[identifier]
		if object == nil {
			return true
		}
		name := object.Name()
		if !strings.HasSuffix(name, "Validator") && !strings.HasSuffix(name, "Assertion") {
			return true
		}
		pass.Reportf(
			identifier.Pos(),
			"QG-203 subset: Handler %s references identifier %q ending in Validator or Assertion in %s; handler responsibility is coordination and domain validation belongs in specifications",
			target.Name(),
			name,
			context,
		)
		return true
	})
}
