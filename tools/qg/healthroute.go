package qg

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	healthRouteChiPackagePath = "github.com/go-chi/chi/v5"
	healthRouteLibraryPrefix  = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
)

var healthRouteRouteMethods = map[string]struct{}{
	"Get":        {},
	"Post":       {},
	"Put":        {},
	"Patch":      {},
	"Delete":     {},
	"Head":       {},
	"Options":    {},
	"Connect":    {},
	"Trace":      {},
	"Handle":     {},
	"HandleFunc": {},
	"Method":     {},
	"MethodFunc": {},
	"Route":      {},
	"Mount":      {},
}

// HealthRouteAnalyzer checks the health-route presence subset of QG-614.
var HealthRouteAnalyzer = &analysis.Analyzer{
	Name: "healthroute",
	Doc: "QG-614 Go subset (health-route surface presence only, not actual health-check behavior; ASP.NET AddHealthChecks has no Go equivalent): consumer production packages whose import path has an exact api, httpapi or controllers segment and that register routes through the exact github.com/go-chi/chi/v5 Router interface (Get, Post, Put, Patch, Delete, Head, Options, Connect, Trace, Handle, HandleFunc, Method, MethodFunc, Route, Mount) must register at least one constant path equal to /hc or containing health (case-insensitive, e.g. /health, /healthz). " +
		"Path arguments are determined from the method signature; nonconstant/dynamic paths are skipped rather than guessed. Packages with no chi routes or only dynamic paths are skipped, and the first route registration is reported when no health path is present. Type aliases/interfaces, generated files, _test.go files and DigiTFactory framework packages are skipped. Health-check behavior and integration tests remain mandatory.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              healthRouteRun,
}

func healthRouteRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if healthRouteIsFrameworkPackage(pass.Pkg.Path()) || !healthRoutePackageInScope(pass.Pkg.Path()) {
		return nil, nil
	}
	chiPackage := findImportedPackage(pass.Pkg, healthRouteChiPackagePath, make(map[string]bool))
	if chiPackage == nil {
		return nil, nil
	}
	router := healthRouteRouterInterface(chiPackage)
	if router == nil {
		return nil, nil
	}

	info := pass.TypesInfo
	firstRegistration := token.NoPos
	constantRouteCount := 0
	hasHealthRoute := false
	for _, file := range pass.Files {
		if !healthRouteProductionFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || call == nil {
				return true
			}
			pathIndex, ok := healthRouteCallPathIndex(call, info, router)
			if !ok {
				return true
			}
			if !firstRegistration.IsValid() || call.Pos() < firstRegistration {
				firstRegistration = call.Pos()
			}
			if pathIndex < 0 || pathIndex >= len(call.Args) {
				return true
			}
			path, ok := healthRouteConstantString(call.Args[pathIndex], info)
			if !ok {
				return true
			}
			constantRouteCount++
			if healthRouteIsHealthPath(path) {
				hasHealthRoute = true
			}
			return true
		})
	}
	if !firstRegistration.IsValid() || constantRouteCount == 0 || hasHealthRoute {
		return nil, nil
	}
	pass.Reportf(
		firstRegistration,
		"QG-614 Go subset: chi Router routes register no explicit health route path (constant /hc or a path containing health, case-insensitive); health-route presence is required and health behavior remains an integration-test obligation",
	)
	return nil, nil
}

func healthRouteIsFrameworkPackage(importPath string) bool {
	return importPath == healthRouteLibraryPrefix ||
		strings.HasPrefix(importPath, healthRouteLibraryPrefix+"/")
}

func healthRoutePackageInScope(importPath string) bool {
	if importPath == "" {
		return false
	}
	for _, segment := range strings.Split(importPath, "/") {
		switch segment {
		case "api", "httpapi", "controllers":
			return true
		}
	}
	return false
}

func healthRouteRouterInterface(chiPackage *types.Package) *types.Interface {
	if chiPackage == nil || chiPackage.Scope() == nil {
		return nil
	}
	typeName, ok := chiPackage.Scope().Lookup("Router").(*types.TypeName)
	if !ok || typeName == nil {
		return nil
	}
	iface, ok := types.Unalias(typeName.Type()).Underlying().(*types.Interface)
	if !ok || iface == nil {
		return nil
	}
	return iface.Complete()
}

func healthRouteCallPathIndex(call *ast.CallExpr, info *types.Info, router *types.Interface) (int, bool) {
	if call == nil || info == nil || router == nil {
		return -1, false
	}
	selector, ok := healthRouteUnparen(call.Fun).(*ast.SelectorExpr)
	if !ok || selector == nil || selector.Sel == nil {
		return -1, false
	}
	selection := info.Selections[selector]
	if selection == nil || selection.Kind() != types.MethodVal {
		return -1, false
	}
	method, ok := selection.Obj().(*types.Func)
	if !ok || method == nil || method.Pkg() == nil || method.Pkg().Path() != healthRouteChiPackagePath {
		return -1, false
	}
	if _, ok := healthRouteRouteMethods[method.Name()]; !ok {
		return -1, false
	}
	if !healthRouteReceiverIsRouter(selection.Recv(), router) {
		return -1, false
	}
	signature, ok := method.Type().(*types.Signature)
	if !ok || signature == nil {
		return -1, false
	}
	index := healthRoutePathArgumentIndex(signature, method.Name())
	if index < 0 || index >= len(call.Args) {
		return -1, false
	}
	return index, true
}

func healthRouteReceiverIsRouter(receiver types.Type, router *types.Interface) (ok bool) {
	if receiver == nil || router == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return types.Implements(receiver, router)
}

func healthRoutePathArgumentIndex(signature *types.Signature, methodName string) int {
	if signature == nil || signature.Params() == nil {
		return -1
	}
	parameters := signature.Params()
	for _, wanted := range [...]string{"pattern", "path", "route"} {
		for index := 0; index < parameters.Len(); index++ {
			parameter := parameters.At(index)
			if parameter == nil {
				continue
			}
			if strings.Contains(strings.ToLower(parameter.Name()), wanted) {
				return index
			}
		}
	}
	switch methodName {
	case "Handle", "HandleFunc", "Method", "MethodFunc":
		if parameters.Len() >= 3 {
			return 1
		}
		if parameters.Len() >= 1 {
			return 0
		}
	case "Route", "Mount":
		if parameters.Len() >= 1 {
			return 0
		}
	default:
		if parameters.Len() >= 1 {
			return 0
		}
	}
	return -1
}

func healthRouteConstantString(expression ast.Expr, info *types.Info) (string, bool) {
	if expression == nil || info == nil {
		return "", false
	}
	typeAndValue, ok := info.Types[expression]
	if !ok || typeAndValue.Value == nil || typeAndValue.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(typeAndValue.Value), true
}

func healthRouteIsHealthPath(path string) bool {
	if path == "/hc" {
		return true
	}
	return strings.Contains(strings.ToLower(path), "health")
}

func healthRouteUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok {
			return expression
		}
		expression = parenthesized.X
	}
}

func healthRouteProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}
