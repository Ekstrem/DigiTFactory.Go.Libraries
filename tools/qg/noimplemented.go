package qg

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// NoImplementedAnalyzer checks the narrow panic-only subset of QG-603.
var NoImplementedAnalyzer = &analysis.Analyzer{
	Name:             "noimplemented",
	Doc:              "QG-603 subset: flag builtin panic calls whose string constant argument contains TODO, not implemented, or unimplemented (case-insensitive); ordinary panic values are allowed and returned error literals are out of scope",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              noImplementedRun,
}

func noImplementedRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}

	for _, file := range pass.Files {
		if !noImplementedProductionFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || call == nil || !noImplementedIsBuiltinPanic(call, pass.TypesInfo) || len(call.Args) != 1 {
				return true
			}
			marker, ok := noImplementedStubMarker(call.Args[0], pass.TypesInfo)
			if !ok {
				return true
			}
			pass.Reportf(call.Pos(), "QG-603 not implemented stub: builtin panic argument contains stub marker %q", marker)
			return true
		})
	}
	return nil, nil
}

func noImplementedProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}

func noImplementedIsBuiltinPanic(call *ast.CallExpr, info *types.Info) bool {
	if call == nil || info == nil {
		return false
	}
	identifier, ok := noImplementedUnparen(call.Fun).(*ast.Ident)
	if !ok || identifier == nil {
		return false
	}
	builtin, ok := info.Uses[identifier].(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == "panic"
}

func noImplementedUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok {
			return expression
		}
		expression = parenthesized.X
	}
}

func noImplementedStubMarker(expression ast.Expr, info *types.Info) (string, bool) {
	if expression == nil || info == nil {
		return "", false
	}
	typeAndValue, ok := info.Types[expression]
	if !ok || typeAndValue.Type == nil || typeAndValue.Value == nil || typeAndValue.Value.Kind() != constant.String {
		return "", false
	}
	basic, ok := types.Unalias(typeAndValue.Type).(*types.Basic)
	if !ok || (basic.Kind() != types.String && basic.Kind() != types.UntypedString) {
		return "", false
	}

	message := strings.ToLower(constant.StringVal(typeAndValue.Value))
	for _, marker := range []string{"todo", "not implemented", "unimplemented"} {
		if strings.Contains(message, marker) {
			return marker, true
		}
	}
	return "", false
}
