package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const retryPolicyLibraryPrefix = "github.com/Ekstrem/DigiTFactory.Go.Libraries"

var retryPolicyScopedPathSegments = map[string]struct{}{
	"api":         {},
	"httpapi":     {},
	"handlers":    {},
	"application": {},
	"commands":    {},
	"queries":     {},
}

// RetryPolicyAnalyzer checks the Go subset of QG-613.
var RetryPolicyAnalyzer = &analysis.Analyzer{
	Name: "retrypolicy",
	Doc: "QG-613 Go subset (not full .NET Polly validation): consumer production packages whose import path contains an " +
		"exact segment api, httpapi, handlers, application, commands or queries must not contain for/for-range loops " +
		"with direct calls to exact stdlib time.Sleep or time.After; calls are resolved through go/types so import " +
		"aliases are handled and lookalike packages are ignored, time.Sleep or time.After outside loops is not flagged, " +
		"generated files, _test.go files and DigiTFactory framework packages are skipped, and one diagnostic is " +
		"reported per loop at the first matching call site. The .NET QG-613 Polly policy requirement has no automatic " +
		"Go equivalent here: infrastructure packages are the expected home for retry and backoff policies, so this " +
		"rule does not reject every retry and only checks blocking time.Sleep/time.After retries in scoped packages.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              retryPolicyRun,
}

func retryPolicyRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	importPath := pass.Pkg.Path()
	if retryPolicyIsFrameworkPackage(importPath) || !retryPolicyPackageInScope(importPath) {
		return nil, nil
	}
	for _, file := range pass.Files {
		if !retryPolicyProductionFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch loop := node.(type) {
			case *ast.ForStmt:
				if loop != nil {
					retryPolicyCheckLoop(pass, loop)
				}
			case *ast.RangeStmt:
				if loop != nil {
					retryPolicyCheckLoop(pass, loop)
				}
			}
			return true
		})
	}
	return nil, nil
}

func retryPolicyIsFrameworkPackage(importPath string) bool {
	return importPath == retryPolicyLibraryPrefix ||
		strings.HasPrefix(importPath, retryPolicyLibraryPrefix+"/")
}

func retryPolicyPackageInScope(importPath string) bool {
	if importPath == "" {
		return false
	}
	for _, segment := range strings.Split(importPath, "/") {
		if _, ok := retryPolicyScopedPathSegments[segment]; ok {
			return true
		}
	}
	return false
}

func retryPolicyProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}

func retryPolicyCheckLoop(pass *analysis.Pass, loop ast.Node) {
	if pass == nil || loop == nil {
		return
	}
	position := token.NoPos
	callName := ""
	ast.Inspect(loop, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		if node != loop {
			switch node.(type) {
			case *ast.ForStmt, *ast.RangeStmt:
				return false
			}
		}
		call, ok := node.(*ast.CallExpr)
		if !ok || call == nil {
			return true
		}
		name, isTarget := retryPolicyTimeCall(call, pass.TypesInfo)
		if !isTarget {
			return true
		}
		if !position.IsValid() {
			position = call.Pos()
			callName = name
		}
		return true
	})
	if !position.IsValid() {
		return
	}
	pass.Reportf(
		position,
		"QG-613 retry policy Go subset: direct call to %s inside a for/for-range loop; retry and backoff policies belong in infrastructure rather than handler/application loops",
		callName,
	)
}

func retryPolicyTimeCall(call *ast.CallExpr, info *types.Info) (string, bool) {
	if call == nil || call.Fun == nil || info == nil {
		return "", false
	}
	function := retryPolicyUnparen(call.Fun)
	for {
		switch node := function.(type) {
		case *ast.IndexExpr:
			if node == nil {
				return "", false
			}
			function = retryPolicyUnparen(node.X)
		case *ast.IndexListExpr:
			if node == nil {
				return "", false
			}
			function = retryPolicyUnparen(node.X)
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
	called, ok := object.(*types.Func)
	if !ok || called == nil || called.Pkg() == nil || called.Pkg().Path() != "time" {
		return "", false
	}
	switch called.Name() {
	case "Sleep":
		return "time.Sleep", true
	case "After":
		return "time.After", true
	}
	return "", false
}

func retryPolicyUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok || parenthesized == nil {
			return expression
		}
		expression = parenthesized.X
	}
}
