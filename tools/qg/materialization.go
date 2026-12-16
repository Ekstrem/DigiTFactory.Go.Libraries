package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	materializationIterPackagePath   = "iter"
	materializationIterTypeName      = "Seq"
	materializationSlicesPackagePath = "slices"
	materializationCollectName       = "Collect"
	materializationLibraryPrefix     = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
	materializationRule              = "QG-616 Go subset"
)

// MaterializationAnalyzer checks the local slices.Collect materialization subset
// of QG-616 for Go 1.23 iterators.
var MaterializationAnalyzer = &analysis.Analyzer{
	Name:             "materialization",
	Doc:              "QG-616 Go-adapted subset for Go 1.23 iterators: in consumer production packages, when a declared function or method has a parameter of exact stdlib iter.Seq[T] (resolved by go/types, including import and type aliases) and a local x := slices.Collect(param) or var x = slices.Collect(param) passes that exact parameter to exact stdlib slices.Collect (including import and type aliases), report when x has a proven len(x), x[i] or range x materialized-use and is not used as an intentionally mutable copy. Mutation exclusions are append assignment to x, element assignment, slices.Sort/Reverse and clear, plus any other reassignment/redeclaration of x tracked conservatively. Aliases of x, fields, direct returns such as return slices.Collect(param), aliases of the collect function and non-parameter arguments are not tracked. Generated files, _test.go files and DigiTFactory framework packages are excluded. This is a conservative simple-local subset, not full QG-616 validation.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              materializationRun,
}

func materializationRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if pass.Pkg.Scope() == nil || materializationIsFrameworkPackage(pass.Pkg.Path()) {
		return nil, nil
	}

	productionFiles := materializationProductionFiles(pass)
	for _, file := range pass.Files {
		if file == nil || !materializationInProduction(pass, productionFiles, file.Pos()) {
			continue
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function == nil || function.Body == nil {
				continue
			}
			materializationAnalyzeFunction(pass, function)
		}
	}
	return nil, nil
}

func materializationIsFrameworkPackage(path string) bool {
	return path == materializationLibraryPrefix || strings.HasPrefix(path, materializationLibraryPrefix+"/")
}

func materializationProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func materializationInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}

type materializationCandidate struct {
	variable *types.Var
	call     *ast.CallExpr
	param    *types.Var
}

func materializationAnalyzeFunction(pass *analysis.Pass, function *ast.FuncDecl) {
	if pass == nil || pass.TypesInfo == nil || function == nil || function.Body == nil || function.Type == nil {
		return
	}
	info := pass.TypesInfo
	seqParameters := materializationSeqParameters(info, function)
	if len(seqParameters) == 0 {
		return
	}

	var candidates []materializationCandidate
	ast.Inspect(function.Body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.AssignStmt:
			if node == nil || node.Tok != token.DEFINE || len(node.Lhs) != 1 || len(node.Rhs) != 1 {
				return true
			}
			identifier, ok := materializationUnparen(node.Lhs[0]).(*ast.Ident)
			if !ok || identifier == nil || identifier.Name == "_" {
				return true
			}
			variable, ok := info.Defs[identifier].(*types.Var)
			if !ok || variable == nil {
				return true
			}
			if call, parameter, found := materializationCollectCall(node.Rhs[0], info, seqParameters); found {
				candidates = append(candidates, materializationCandidate{
					variable: variable,
					call:     call,
					param:    parameter,
				})
			}
		case *ast.DeclStmt:
			if node == nil {
				return true
			}
			declaration, ok := node.Decl.(*ast.GenDecl)
			if !ok || declaration == nil || declaration.Tok != token.VAR {
				return true
			}
			for _, specification := range declaration.Specs {
				valueSpec, ok := specification.(*ast.ValueSpec)
				if !ok || valueSpec == nil || len(valueSpec.Names) != 1 || len(valueSpec.Values) != 1 {
					continue
				}
				identifier := valueSpec.Names[0]
				if identifier == nil || identifier.Name == "_" {
					continue
				}
				variable, ok := info.Defs[identifier].(*types.Var)
				if !ok || variable == nil {
					continue
				}
				if call, parameter, found := materializationCollectCall(valueSpec.Values[0], info, seqParameters); found {
					candidates = append(candidates, materializationCandidate{
						variable: variable,
						call:     call,
						param:    parameter,
					})
				}
			}
		}
		return true
	})

	for _, candidate := range candidates {
		if candidate.variable == nil || candidate.call == nil || candidate.param == nil {
			continue
		}
		if materializationHasReportableUse(function.Body, info, candidate.variable) {
			pass.Reportf(
				candidate.call.Pos(),
				"%s: slices.Collect materializes iter.Seq parameter %s into local %s that is only used via len/index/range; consume the iterator directly unless a mutable copy is required",
				materializationRule,
				candidate.param.Name(),
				candidate.variable.Name(),
			)
		}
	}
}

func materializationSeqParameters(info *types.Info, function *ast.FuncDecl) map[*types.Var]bool {
	parameters := make(map[*types.Var]bool)
	if info == nil || function == nil || function.Type == nil || function.Type.Params == nil {
		return parameters
	}
	for _, field := range function.Type.Params.List {
		if field == nil {
			continue
		}
		for _, name := range field.Names {
			if name == nil || name.Name == "_" {
				continue
			}
			parameter, ok := info.Defs[name].(*types.Var)
			if !ok || parameter == nil {
				continue
			}
			if materializationIsSeqType(parameter.Type()) {
				parameters[parameter] = true
			}
		}
	}
	return parameters
}

func materializationIsSeqType(t types.Type) bool {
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
		object.Pkg().Path() == materializationIterPackagePath &&
		object.Name() == materializationIterTypeName
}

func materializationCollectCall(
	expression ast.Expr,
	info *types.Info,
	parameters map[*types.Var]bool,
) (*ast.CallExpr, *types.Var, bool) {
	if expression == nil || info == nil || len(parameters) == 0 {
		return nil, nil, false
	}
	call, ok := materializationUnparen(expression).(*ast.CallExpr)
	if !ok || call == nil || len(call.Args) != 1 {
		return nil, nil, false
	}
	if !materializationIsSlicesCollect(materializationCalledFunction(call, info)) {
		return nil, nil, false
	}
	identifier, ok := materializationUnparen(call.Args[0]).(*ast.Ident)
	if !ok || identifier == nil {
		return nil, nil, false
	}
	argument, ok := info.Uses[identifier].(*types.Var)
	if !ok || argument == nil || !parameters[argument] {
		return nil, nil, false
	}
	return call, argument, true
}

func materializationHasReportableUse(body *ast.BlockStmt, info *types.Info, variable *types.Var) bool {
	if body == nil || info == nil || variable == nil {
		return false
	}
	materialized := false
	mutated := false
	ast.Inspect(body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.RangeStmt:
			if node != nil && materializationExpressionReferences(node.X, info, variable) {
				materialized = true
			}
		case *ast.IndexExpr:
			if node != nil && materializationExpressionReferences(node.X, info, variable) {
				materialized = true
			}
		case *ast.CallExpr:
			if node == nil {
				return true
			}
			if materializationIsBuiltinCall(node, info, "len") && len(node.Args) == 1 &&
				materializationExpressionReferences(node.Args[0], info, variable) {
				materialized = true
			}
			if materializationIsBuiltinCall(node, info, "clear") && len(node.Args) == 1 &&
				materializationExpressionReferences(node.Args[0], info, variable) {
				mutated = true
			}
			if materializationIsSlicesMutator(node, info, variable) {
				mutated = true
			}
		case *ast.AssignStmt:
			if node == nil {
				return true
			}
			for _, left := range node.Lhs {
				if materializationExpressionReferences(left, info, variable) {
					if node.Tok == token.DEFINE {
						if identifier, ok := materializationUnparen(left).(*ast.Ident); ok && identifier != nil {
							if info.Defs[identifier] == variable {
								continue
							}
						}
					}
					mutated = true
				}
				if materializationLValueIndexesVariable(left, info, variable) {
					mutated = true
				}
			}
		case *ast.IncDecStmt:
			if node == nil {
				return true
			}
			if materializationExpressionReferences(node.X, info, variable) ||
				materializationLValueIndexesVariable(node.X, info, variable) {
				mutated = true
			}
		}
		return true
	})
	return materialized && !mutated
}

func materializationExpressionReferences(expression ast.Expr, info *types.Info, variable *types.Var) bool {
	if expression == nil || info == nil || variable == nil {
		return false
	}
	identifier, ok := materializationUnparen(expression).(*ast.Ident)
	if !ok || identifier == nil {
		return false
	}
	object, ok := info.Uses[identifier].(*types.Var)
	return ok && object == variable
}

func materializationLValueIndexesVariable(expression ast.Expr, info *types.Info, variable *types.Var) bool {
	if expression == nil || info == nil || variable == nil {
		return false
	}
	expression = materializationUnparen(expression)
	switch expression := expression.(type) {
	case *ast.IndexExpr:
		if expression == nil {
			return false
		}
		if materializationExpressionReferences(expression.X, info, variable) {
			return true
		}
		return materializationLValueIndexesVariable(expression.X, info, variable)
	case *ast.IndexListExpr:
		if expression == nil {
			return false
		}
		return materializationLValueIndexesVariable(expression.X, info, variable)
	case *ast.SelectorExpr:
		if expression == nil {
			return false
		}
		return materializationLValueIndexesVariable(expression.X, info, variable)
	default:
		return false
	}
}

func materializationIsBuiltinCall(call *ast.CallExpr, info *types.Info, name string) bool {
	if call == nil || call.Fun == nil || info == nil {
		return false
	}
	identifier, ok := materializationUnparen(call.Fun).(*ast.Ident)
	if !ok || identifier == nil {
		return false
	}
	builtin, ok := info.Uses[identifier].(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == name
}

func materializationIsSlicesMutator(call *ast.CallExpr, info *types.Info, variable *types.Var) bool {
	if call == nil || info == nil || variable == nil || len(call.Args) == 0 {
		return false
	}
	function := materializationCalledFunction(call, info)
	if function == nil || function.Pkg() == nil || function.Pkg().Path() != materializationSlicesPackagePath {
		return false
	}
	switch function.Name() {
	case "Sort", "SortFunc", "SortStableFunc", "Reverse":
	default:
		return false
	}
	return materializationExpressionReferences(call.Args[0], info, variable)
}

func materializationIsSlicesCollect(function *types.Func) bool {
	if function == nil || function.Pkg() == nil {
		return false
	}
	if function.Pkg().Path() != materializationSlicesPackagePath || function.Name() != materializationCollectName {
		return false
	}
	origin := function.Origin()
	if origin == nil {
		origin = function
	}
	if origin.Pkg() == nil || origin.Pkg().Path() != materializationSlicesPackagePath {
		return false
	}
	signature, ok := origin.Type().(*types.Signature)
	return ok && signature != nil && signature.Recv() == nil
}

func materializationCalledFunction(call *ast.CallExpr, info *types.Info) *types.Func {
	if call == nil || call.Fun == nil || info == nil {
		return nil
	}
	function := materializationUnparen(call.Fun)
	for {
		switch node := function.(type) {
		case *ast.IndexExpr:
			if node == nil {
				return nil
			}
			function = materializationUnparen(node.X)
		case *ast.IndexListExpr:
			if node == nil {
				return nil
			}
			function = materializationUnparen(node.X)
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

func materializationUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok || parenthesized == nil {
			return expression
		}
		expression = parenthesized.X
	}
}
