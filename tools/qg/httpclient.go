package qg

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	httpClientPackagePath   = "net/http"
	httpClientTypeName      = "Client"
	httpClientLibraryPrefix = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
	httpClientRule          = "QG-609 subset"
)

// HTTPClientAnalyzer checks the direct-construction subset of QG-609.
var HTTPClientAnalyzer = &analysis.Analyzer{
	Name:             "httpclient",
	Doc:              "QG-609 Go subset: detect creation of the exact stdlib net/http.Client via composite literals (value or pointer, including through import and type aliases) and builtin new(http.Client). Fields, parameters, type references, and pointer-type conversions are not creations. Consumer production files only: generated files, _test.go files, DigiTFactory framework packages, packages whose import path has an exact cmd segment, and packages named main are skipped because the Go composition root may own a shared HTTP client. Direct constructions in services should be replaced by one injected or shared net/http.Client. This is not full QG-609 validation.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              httpClientRun,
}

func httpClientRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	path := pass.Pkg.Path()
	if httpClientIsFrameworkPackage(path) || httpClientIsCompositionRoot(pass, path) {
		return nil, nil
	}

	info := pass.TypesInfo
	for _, file := range pass.Files {
		if !httpClientProductionFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.CompositeLit:
				if node != nil && httpClientIsClientCompositeLiteral(info.TypeOf(node)) {
					pass.Reportf(
						node.Pos(),
						"%s: direct composite-literal construction of net/http.Client is not allowed; use one injected or shared client",
						httpClientRule,
					)
				}
			case *ast.CallExpr:
				if node != nil && httpClientIsNewClientCall(node, info) {
					pass.Reportf(
						node.Pos(),
						"%s: direct new(http.Client) construction is not allowed; use one injected or shared client",
						httpClientRule,
					)
				}
			}
			return true
		})
	}
	return nil, nil
}

func httpClientIsFrameworkPackage(path string) bool {
	return path == httpClientLibraryPrefix || strings.HasPrefix(path, httpClientLibraryPrefix+"/")
}

func httpClientIsCompositionRoot(pass *analysis.Pass, path string) bool {
	if pass != nil && pass.Pkg != nil && pass.Pkg.Name() == "main" {
		return true
	}
	if path == "" {
		return false
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "cmd" {
			return true
		}
	}
	return false
}

func httpClientProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}

func httpClientIsClientCompositeLiteral(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if pointer, ok := t.(*types.Pointer); ok {
		t = types.Unalias(pointer.Elem())
	}
	return httpClientIsExactClientType(t)
}

func httpClientIsExactClientType(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	named, ok := t.(*types.Named)
	if !ok || named == nil || named.Obj() == nil {
		return false
	}
	object := named.Obj()
	return object.Pkg() != nil &&
		object.Pkg().Path() == httpClientPackagePath &&
		object.Name() == httpClientTypeName
}

func httpClientIsNewClientCall(call *ast.CallExpr, info *types.Info) bool {
	if call == nil || call.Fun == nil || info == nil || len(call.Args) != 1 {
		return false
	}
	identifier, ok := httpClientUnparen(call.Fun).(*ast.Ident)
	if !ok || identifier == nil {
		return false
	}
	builtin, ok := info.Uses[identifier].(*types.Builtin)
	if !ok || builtin == nil || builtin.Name() != "new" {
		return false
	}
	argument := httpClientUnparen(call.Args[0])
	if argument == nil {
		return false
	}
	return httpClientIsExactClientType(info.TypeOf(argument))
}

func httpClientUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok || parenthesized == nil {
			return expression
		}
		expression = parenthesized.X
	}
}
