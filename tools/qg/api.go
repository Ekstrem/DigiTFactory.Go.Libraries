package qg

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const apiChiPackagePath = "github.com/go-chi/chi/v5"

var apiForbiddenRouteMethods = map[string]struct{}{
	"Put":    {},
	"Patch":  {},
	"Delete": {},
}

var apiMethodArgumentRouteMethods = map[string]struct{}{
	"Handle":     {},
	"HandleFunc": {},
	"Method":     {},
}

var apiForbiddenHTTPMethods = map[string]struct{}{
	"PUT":    {},
	"PATCH":  {},
	"DELETE": {},
}

// APIAnalyzer checks the chi/v5 route-verb subset of QG-401.
var APIAnalyzer = &analysis.Analyzer{
	Name:             "api",
	Doc:              "QG-401 Go subset: flag chi/v5 Router calls to Put, Patch, Delete and Handle/HandleFunc/Method with a constant PUT/PATCH/DELETE method argument; other verbs are allowed, http.MethodPut client usage is untouched, and QG-410 controller naming and QG-402 prefixes are not mechanically ported",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              apiRun,
}

func apiRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil || pass.Pkg.Path() == apiChiPackagePath {
		return nil, nil
	}
	chiPackage := findImportedPackage(pass.Pkg, apiChiPackagePath, make(map[string]bool))
	if chiPackage == nil {
		return nil, nil
	}
	router := apiRouterInterface(chiPackage)
	if router == nil {
		return nil, nil
	}

	info := pass.TypesInfo
	for _, file := range pass.Files {
		if !apiProductionFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || call == nil {
				return true
			}
			methodName, httpMethod, forbidden := apiForbiddenCall(call, info, router)
			if !forbidden {
				return true
			}
			if httpMethod == "" {
				pass.Reportf(call.Pos(), "QG-401 forbidden route verb: chi Router.%s is not allowed", methodName)
			} else {
				pass.Reportf(call.Pos(), "QG-401 forbidden route verb: chi Router.%s with constant method %q is not allowed", methodName, httpMethod)
			}
			return true
		})
	}
	return nil, nil
}

func apiProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}

func apiRouterInterface(chiPackage *types.Package) *types.Interface {
	if chiPackage == nil {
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

func apiForbiddenCall(call *ast.CallExpr, info *types.Info, router *types.Interface) (string, string, bool) {
	if call == nil || info == nil || router == nil {
		return "", "", false
	}
	selector, ok := apiUnparen(call.Fun).(*ast.SelectorExpr)
	if !ok || selector == nil || selector.Sel == nil {
		return "", "", false
	}
	selection := info.Selections[selector]
	if selection == nil || selection.Kind() != types.MethodVal {
		return "", "", false
	}
	method, ok := selection.Obj().(*types.Func)
	if !ok || method == nil || method.Pkg() == nil || method.Pkg().Path() != apiChiPackagePath {
		return "", "", false
	}
	if !apiReceiverIsRouter(selection.Recv(), router) {
		return "", "", false
	}

	name := method.Name()
	if _, forbidden := apiForbiddenRouteMethods[name]; forbidden {
		return name, "", true
	}
	if _, checked := apiMethodArgumentRouteMethods[name]; !checked {
		return "", "", false
	}
	signature, ok := method.Type().(*types.Signature)
	if !ok || signature == nil {
		return "", "", false
	}
	index := apiMethodArgumentIndex(signature, name)
	if index < 0 || index >= len(call.Args) {
		return "", "", false
	}
	httpMethod, ok := apiConstantHTTPMethod(call.Args[index], info)
	if !ok {
		return "", "", false
	}
	if _, forbidden := apiForbiddenHTTPMethods[httpMethod]; !forbidden {
		return "", "", false
	}
	return name, httpMethod, true
}

func apiReceiverIsRouter(receiver types.Type, router *types.Interface) (ok bool) {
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

func apiMethodArgumentIndex(signature *types.Signature, methodName string) int {
	if signature == nil {
		return -1
	}
	parameters := signature.Params()
	if parameters == nil {
		return -1
	}
	for index := 0; index < parameters.Len(); index++ {
		parameter := parameters.At(index)
		if parameter != nil && strings.Contains(strings.ToLower(parameter.Name()), "method") {
			return index
		}
	}
	switch methodName {
	case "Method":
		return 0
	case "Handle", "HandleFunc":
		if parameters.Len() >= 3 {
			return 0
		}
	}
	return -1
}

func apiConstantHTTPMethod(expression ast.Expr, info *types.Info) (string, bool) {
	if expression == nil || info == nil {
		return "", false
	}
	typeAndValue, ok := info.Types[expression]
	if !ok || typeAndValue.Value == nil || typeAndValue.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(typeAndValue.Value), true
}

func apiUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok {
			return expression
		}
		expression = parenthesized.X
	}
}
