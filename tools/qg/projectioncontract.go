package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const projectionContractFrameworkRoot = "github.com/Ekstrem/DigiTFactory.Go.Libraries"

const projectionContractEventsPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"

// ProjectionContractAnalyzer checks the static naming subset of QG-304, QG-305
// and QG-306. The checks are presence-only and do not prove idempotency or a
// real read-store write.
var ProjectionContractAnalyzer = &analysis.Analyzer{
	Name:             "projectioncontract",
	Doc:              "QG-304/QG-305/QG-306 static naming subset: local non-alias concrete production types whose names end EventHandler must implement exact seedworks/events.DomainEventHandler with a value or pointer receiver (QG-304), contain a >=, >, <= or < comparison whose operand contains identifier/selector/method name Version in a production method body (QG-305), and call a resolved method or function named Upsert or UpsertAsync in a production method (QG-306); QG-304, QG-305 and QG-306 are checked independently, including when the interface is missing; QG-305/QG-306 are presence-only, not idempotency correctness, version ordering, or real read-store writes; interfaces, aliases, local lookalike event packages, generated files, _test.go files and framework packages are skipped",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              projectionContractRun,
}

type projectionContractTarget struct {
	typeName *types.TypeName
	typePos  token.Pos
	methods  []*ast.FuncDecl
}

func projectionContractRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if projectionContractFrameworkPackage(pass.Pkg.Path()) {
		return nil, nil
	}

	targets, byType := projectionContractTargets(pass)
	if len(targets) == 0 {
		return nil, nil
	}
	projectionContractCollectMethods(pass, byType)

	domainEventHandler := projectionContractDomainEventHandler(pass.Pkg)
	info := pass.TypesInfo
	for _, target := range targets {
		if target == nil || target.typeName == nil {
			continue
		}
		name := target.typeName.Name()
		if !projectionContractImplementsDomainEventHandler(target.typeName, domainEventHandler) {
			pass.Reportf(target.typePos, "QG-304 projection contract: local type %s must implement exact seedworks/events.DomainEventHandler with a value or pointer receiver", name)
		}
		if !projectionContractMethodsHaveVersionComparison(target.methods) {
			pass.Reportf(target.typePos, "QG-305 projection contract: local type %s must contain a Version comparison (>=, >, <=, <) in a production method body; presence-only, not idempotency correctness", name)
		}
		if !projectionContractMethodsHaveUpsertCall(target.methods, info) {
			pass.Reportf(target.typePos, "QG-306 projection contract: local type %s must call Upsert or UpsertAsync in a production method; presence-only, not read-store correctness", name)
		}
	}
	return nil, nil
}

func projectionContractTargets(pass *analysis.Pass) ([]*projectionContractTarget, map[*types.TypeName]*projectionContractTarget) {
	var targets []*projectionContractTarget
	byType := make(map[*types.TypeName]*projectionContractTarget)
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil {
		return targets, byType
	}
	info := pass.TypesInfo
	for _, file := range pass.Files {
		if !projectionContractProductionFile(pass, file) {
			continue
		}
		for _, declaration := range file.Decls {
			generic, ok := declaration.(*ast.GenDecl)
			if !ok || generic == nil || generic.Tok != token.TYPE {
				continue
			}
			for _, specification := range generic.Specs {
				typeSpec, ok := specification.(*ast.TypeSpec)
				if !ok || typeSpec == nil || typeSpec.Name == nil {
					continue
				}
				typeName, ok := info.Defs[typeSpec.Name].(*types.TypeName)
				if !ok || typeName == nil || typeName.IsAlias() {
					continue
				}
				if typeName.Pkg() != nil && typeName.Pkg() != pass.Pkg {
					continue
				}
				if !strings.HasSuffix(typeName.Name(), "EventHandler") {
					continue
				}
				named, ok := typeName.Type().(*types.Named)
				if !ok || named == nil {
					continue
				}
				if _, isInterface := named.Underlying().(*types.Interface); isInterface {
					continue
				}
				target := &projectionContractTarget{
					typeName: typeName,
					typePos:  typeSpec.Name.Pos(),
				}
				targets = append(targets, target)
				byType[typeName] = target
			}
		}
	}
	return targets, byType
}

func projectionContractCollectMethods(pass *analysis.Pass, byType map[*types.TypeName]*projectionContractTarget) {
	if pass == nil || pass.TypesInfo == nil || len(byType) == 0 {
		return
	}
	info := pass.TypesInfo
	for _, file := range pass.Files {
		if !projectionContractProductionFile(pass, file) {
			continue
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function == nil || function.Recv == nil || function.Name == nil {
				continue
			}
			method, ok := info.Defs[function.Name].(*types.Func)
			if !ok || method == nil {
				continue
			}
			signature, ok := method.Type().(*types.Signature)
			if !ok || signature == nil || signature.Recv() == nil {
				continue
			}
			receiverTypeName := projectionContractReceiverTypeName(signature.Recv().Type())
			if receiverTypeName == nil {
				continue
			}
			target, ok := byType[receiverTypeName]
			if !ok || target == nil {
				continue
			}
			target.methods = append(target.methods, function)
		}
	}
}

func projectionContractReceiverTypeName(candidate types.Type) *types.TypeName {
	if candidate == nil {
		return nil
	}
	candidate = types.Unalias(candidate)
	if pointer, ok := candidate.(*types.Pointer); ok && pointer != nil {
		candidate = types.Unalias(pointer.Elem())
	}
	named, ok := candidate.(*types.Named)
	if !ok || named == nil || named.Obj() == nil {
		return nil
	}
	return named.Obj()
}

func projectionContractDomainEventHandler(pkg *types.Package) *types.Interface {
	if pkg == nil {
		return nil
	}
	eventsPackage := findImportedPackage(pkg, projectionContractEventsPackagePath, make(map[string]bool))
	if eventsPackage == nil || eventsPackage.Scope() == nil {
		return nil
	}
	typeName, ok := eventsPackage.Scope().Lookup("DomainEventHandler").(*types.TypeName)
	if !ok || typeName == nil || typeName.IsAlias() {
		return nil
	}
	named, ok := typeName.Type().(*types.Named)
	if !ok || named == nil || named.TypeParams().Len() != 0 {
		return nil
	}
	iface, ok := named.Underlying().(*types.Interface)
	if !ok || iface == nil {
		return nil
	}
	return iface.Complete()
}

func projectionContractImplementsDomainEventHandler(typeName *types.TypeName, domainEventHandler *types.Interface) (implemented bool) {
	if typeName == nil || typeName.IsAlias() || domainEventHandler == nil {
		return false
	}
	named, ok := typeName.Type().(*types.Named)
	if !ok || named == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			implemented = false
		}
	}()
	if types.Implements(named, domainEventHandler) {
		return true
	}
	return types.Implements(types.NewPointer(named), domainEventHandler)
}

func projectionContractMethodsHaveVersionComparison(methods []*ast.FuncDecl) bool {
	for _, method := range methods {
		if method == nil || method.Body == nil {
			continue
		}
		found := false
		ast.Inspect(method.Body, func(node ast.Node) bool {
			if found {
				return false
			}
			binary, ok := node.(*ast.BinaryExpr)
			if !ok || binary == nil {
				return true
			}
			switch binary.Op {
			case token.GEQ, token.GTR, token.LEQ, token.LSS:
			default:
				return true
			}
			if projectionContractExpressionHasVersion(binary.X) || projectionContractExpressionHasVersion(binary.Y) {
				found = true
				return false
			}
			return true
		})
		if found {
			return true
		}
	}
	return false
}

func projectionContractExpressionHasVersion(expression ast.Expr) bool {
	if expression == nil {
		return false
	}
	found := false
	ast.Inspect(expression, func(node ast.Node) bool {
		if found {
			return false
		}
		switch node := node.(type) {
		case *ast.Ident:
			if node != nil && node.Name == "Version" {
				found = true
				return false
			}
		case *ast.SelectorExpr:
			if node != nil && node.Sel != nil && node.Sel.Name == "Version" {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func projectionContractMethodsHaveUpsertCall(methods []*ast.FuncDecl, info *types.Info) bool {
	for _, method := range methods {
		if method == nil || method.Body == nil {
			continue
		}
		found := false
		ast.Inspect(method.Body, func(node ast.Node) bool {
			if found {
				return false
			}
			call, ok := node.(*ast.CallExpr)
			if !ok || call == nil {
				return true
			}
			called := projectionContractCalledFunction(call, info)
			if called == nil {
				return true
			}
			switch called.Name() {
			case "Upsert", "UpsertAsync":
				found = true
				return false
			}
			return true
		})
		if found {
			return true
		}
	}
	return false
}

func projectionContractCalledFunction(call *ast.CallExpr, info *types.Info) *types.Func {
	if call == nil || info == nil || call.Fun == nil {
		return nil
	}
	function := projectionContractUnparen(call.Fun)
	for {
		switch node := function.(type) {
		case *ast.IndexExpr:
			if node == nil {
				return nil
			}
			function = projectionContractUnparen(node.X)
		case *ast.IndexListExpr:
			if node == nil {
				return nil
			}
			function = projectionContractUnparen(node.X)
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

func projectionContractUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok || parenthesized == nil {
			return expression
		}
		expression = parenthesized.X
	}
}

func projectionContractFrameworkPackage(path string) bool {
	return path == projectionContractFrameworkRoot || strings.HasPrefix(path, projectionContractFrameworkRoot+"/")
}

func projectionContractProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}
