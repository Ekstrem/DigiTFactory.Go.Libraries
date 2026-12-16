package qg

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	handlerScopeTacticalPatternsPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	handlerScopeEventsPackagePath           = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	handlerScopeResultPackagePath           = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

// HandlerScopeAnalyzer checks direct calls to exact SeedWorks framework
// construction functions from handler/transport packages.
var HandlerScopeAnalyzer = &analysis.Analyzer{
	Name:             "handlerscope",
	Doc:              "QG-203/QG-213 subset: handler/transport packages whose import path contains /httpapi, /api, /handlers, /commands or /application segments (excluding domain packages that declare an exact seedworks/tacticalpatterns.AnemicModel implementation, and /domain path segments) must not directly call exact tacticalpatterns.Commit, events.NewDomainEvent, events.NewDomainEventFromResult, events.NewDomainEventFromResultChecked, or result.NewAggregateResultSuccess/Exception/WithWarnings functions; direct calls only, not full QG-203/QG-213 validation",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              handlerScopeRun,
}

func handlerScopeRun(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if !handlerScopeIsHandlerPackage(pass) {
		return nil, nil
	}
	targets := handlerScopeTargets(pass)
	if len(targets) == 0 {
		return nil, nil
	}
	for _, file := range pass.Files {
		if !handlerScopeProductionFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || call == nil {
				return true
			}
			called := handlerScopeCalledFunction(call, pass.TypesInfo)
			if called == nil {
				return true
			}
			description, isTarget := targets[called.Origin()]
			if !isTarget {
				description, isTarget = targets[called]
			}
			if isTarget {
				pass.Reportf(call.Pos(), "QG-203/QG-213 subset: handler package must not directly call %s", description)
			}
			return true
		})
	}
	return nil, nil
}

func handlerScopeIsHandlerPackage(pass *analysis.Pass) bool {
	if pass == nil || pass.Pkg == nil {
		return false
	}
	importPath := pass.Pkg.Path()
	if importPath == "" {
		return false
	}
	isHandlerPath := false
	for _, segment := range strings.Split(importPath, "/") {
		switch segment {
		case "httpapi", "api", "handlers", "commands", "application":
			isHandlerPath = true
		case "domain":
			return false
		}
	}
	if !isHandlerPath {
		return false
	}
	return !domainDepsPackageIsDomain(pass)
}

func handlerScopeTargets(pass *analysis.Pass) map[*types.Func]string {
	targets := make(map[*types.Func]string)
	if pass == nil || pass.Pkg == nil {
		return targets
	}
	add := func(packagePath, prefix string, names ...string) {
		pkg := findImportedPackage(pass.Pkg, packagePath, make(map[string]bool))
		if pkg == nil || pkg.Scope() == nil {
			return
		}
		for _, name := range names {
			function, ok := pkg.Scope().Lookup(name).(*types.Func)
			if !ok || function == nil {
				continue
			}
			origin := function.Origin()
			if origin == nil {
				origin = function
			}
			targets[origin] = prefix + "." + name
		}
	}
	add(handlerScopeTacticalPatternsPackagePath, "tacticalpatterns", "Commit")
	add(
		handlerScopeEventsPackagePath,
		"events",
		"NewDomainEvent",
		"NewDomainEventFromResult",
		"NewDomainEventFromResultChecked",
	)
	add(
		handlerScopeResultPackagePath,
		"result",
		"NewAggregateResultSuccess",
		"NewAggregateResultException",
		"NewAggregateResultWithWarnings",
	)
	return targets
}

func handlerScopeCalledFunction(call *ast.CallExpr, info *types.Info) *types.Func {
	if call == nil || call.Fun == nil || info == nil {
		return nil
	}
	function := handlerScopeUnparen(call.Fun)
	for {
		switch node := function.(type) {
		case *ast.IndexExpr:
			if node == nil {
				return nil
			}
			function = handlerScopeUnparen(node.X)
		case *ast.IndexListExpr:
			if node == nil {
				return nil
			}
			function = handlerScopeUnparen(node.X)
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

func handlerScopeUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok || parenthesized == nil {
			return expression
		}
		expression = parenthesized.X
	}
}

func handlerScopeProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}
