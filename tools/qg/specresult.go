// Package qg provides focused DigiTFactory Go quality-gate analyzers.
package qg

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	invariantsPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	resultPackagePath     = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	qualityGateURL        = "https://github.com/Ekstrem/edm-skills/blob/main/languages/go/quality-gates.md"
	domainResultRule      = "QG-018 semantic check (" + qualityGateURL + "; edm-go quality-gates QG-013; not full QG-018 runtime behavior): DomainResult must explicitly return exactly result.Exception or result.WithWarnings"
)

// Analyzer checks the static DomainResult subset of semantic QG-018.
var Analyzer = &analysis.Analyzer{
	Name: "specresult",
	Doc:  "semantic QG-018 subset (edm-go quality-gates QG-013): DomainResult must explicitly return exactly result.Exception or result.WithWarnings; this is not full QG-018 runtime validation",
	URL:  qualityGateURL,
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	resultPkg := findImportedPackage(pass.Pkg, resultPackagePath, make(map[string]bool))
	if resultPkg == nil {
		return nil, nil
	}

	specification := businessOperationSpecification(pass.Pkg, resultPkg)
	allowed := allowedDomainResults(resultPkg)
	if specification == nil || len(allowed) != 2 {
		return nil, nil
	}

	productionFiles, declarations := productionDomainResults(pass)
	checked := make(map[*types.Func]bool)

	for _, name := range pass.Pkg.Scope().Names() {
		typeName, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName.IsAlias() || !productionFiles[pass.Fset.File(typeName.Pos())] {
			continue
		}

		named, ok := typeName.Type().(*types.Named)
		if !ok {
			continue
		}
		if _, ok := named.Underlying().(*types.Interface); ok {
			continue
		}

		implementationType := types.Type(named)
		if !types.Implements(implementationType, specification) {
			implementationType = types.NewPointer(named)
			if !types.Implements(implementationType, specification) {
				continue
			}
		}

		object, _, _ := types.LookupFieldOrMethod(implementationType, true, pass.Pkg, "DomainResult")
		method, ok := object.(*types.Func)
		if !ok || checked[method] {
			continue
		}
		declaration := declarations[method]
		if declaration == nil {
			// A promoted method from a dependency is checked in its declaring package.
			continue
		}
		checked[method] = true

		pos, problem := validateDomainResult(declaration, pass.TypesInfo, allowed)
		if problem == "" {
			continue
		}
		if !pos.IsValid() {
			pos = declaration.Pos()
		}
		pass.Reportf(pos, "%s; %s", domainResultRule, problem)
	}

	return nil, nil
}

// productionDomainResults indexes only explicitly declared methods in production
// source. The file set also prevents generated and test-only types from being
// treated as production implementations.
func productionDomainResults(pass *analysis.Pass) (map[*token.File]bool, map[*types.Func]*ast.FuncDecl) {
	productionFiles := make(map[*token.File]bool, len(pass.Files))
	declarations := make(map[*types.Func]*ast.FuncDecl)

	for _, file := range pass.Files {
		tokenFile := pass.Fset.File(file.Pos())
		production := tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go") && !ast.IsGenerated(file)
		productionFiles[tokenFile] = production
		if !production {
			continue
		}

		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv == nil || function.Name == nil || function.Name.Name != "DomainResult" {
				continue
			}
			method, ok := pass.TypesInfo.Defs[function.Name].(*types.Func)
			if ok {
				declarations[method] = function
			}
		}
	}

	return productionFiles, declarations
}

func businessOperationSpecification(root, resultPkg *types.Package) *types.Interface {
	invariantsPkg := findImportedPackage(root, invariantsPackagePath, make(map[string]bool))
	if invariantsPkg != nil {
		if object := invariantsPkg.Scope().Lookup("BusinessOperationSpecification"); object != nil {
			if specification, ok := object.Type().Underlying().(*types.Interface); ok {
				return specification.Complete()
			}
		}
	}

	// An implementation need not import invariants directly. In that case, build
	// the same structural interface from the exact result package's named types.
	operationData, dataOK := resultPkg.Scope().Lookup("OperationData").(*types.TypeName)
	domainResult, resultOK := resultPkg.Scope().Lookup("DomainOperationResult").(*types.TypeName)
	if !dataOK || !resultOK {
		return nil
	}

	isSatisfiedBy := types.NewFunc(token.NoPos, nil, "IsSatisfiedBy", types.NewSignatureType(
		nil,
		nil,
		nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "data", types.NewPointer(operationData.Type()))),
		types.NewTuple(types.NewVar(token.NoPos, nil, "", types.Typ[types.Bool])),
		false,
	))
	reason := types.NewFunc(token.NoPos, nil, "Reason", types.NewSignatureType(
		nil,
		nil,
		nil,
		nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "", types.Typ[types.String])),
		false,
	))
	domainResultMethod := types.NewFunc(token.NoPos, nil, "DomainResult", types.NewSignatureType(
		nil,
		nil,
		nil,
		nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "", domainResult.Type())),
		false,
	))

	return types.NewInterfaceType([]*types.Func{isSatisfiedBy, reason, domainResultMethod}, nil).Complete()
}

func allowedDomainResults(resultPkg *types.Package) map[*types.Const]struct{} {
	domainResult, ok := resultPkg.Scope().Lookup("DomainOperationResult").(*types.TypeName)
	if !ok {
		return nil
	}

	allowed := make(map[*types.Const]struct{}, 2)
	for _, name := range []string{"Exception", "WithWarnings"} {
		constant, ok := resultPkg.Scope().Lookup(name).(*types.Const)
		if !ok || !types.Identical(constant.Type(), domainResult.Type()) {
			return nil
		}
		allowed[constant] = struct{}{}
	}
	return allowed
}

func findImportedPackage(pkg *types.Package, path string, seen map[string]bool) *types.Package {
	if pkg == nil || seen[pkg.Path()] {
		return nil
	}
	if pkg.Path() == path {
		return pkg
	}
	seen[pkg.Path()] = true
	for _, imported := range pkg.Imports() {
		if found := findImportedPackage(imported, path, seen); found != nil {
			return found
		}
	}
	return nil
}

func validateDomainResult(decl *ast.FuncDecl, info *types.Info, allowed map[*types.Const]struct{}) (token.Pos, string) {
	if decl == nil {
		return token.NoPos, "DomainResult declaration is unavailable"
	}

	declarationPos := token.NoPos
	if decl.Name != nil {
		declarationPos = decl.Name.Pos()
	} else if decl.Type != nil {
		declarationPos = decl.Type.Pos()
	}
	if decl.Body == nil {
		return declarationPos, "DomainResult body is unavailable, so its result is not provable"
	}

	var returns []*ast.ReturnStmt
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncLit:
			// Returns inside nested function literals do not return DomainResult.
			return false
		case *ast.ReturnStmt:
			returns = append(returns, node)
		}
		return true
	})

	if len(returns) != 1 {
		return declarationPos, fmt.Sprintf("found %d return statements; exactly one unconditional return is required, so conditional and multi-path results are not provable", len(returns))
	}

	returnStatement := returns[0]
	topLevel := false
	for _, statement := range decl.Body.List {
		if statement == returnStatement {
			topLevel = true
			break
		}
	}
	if !topLevel {
		return declarationPos, "the return is nested in conditional or other control flow; exactly one unconditional top-level return is required"
	}

	if len(returnStatement.Results) != 1 {
		return returnStatement.Pos(), fmt.Sprintf("return has %d values; exactly one explicit value is required, so bare and multiple-value returns are not provable", len(returnStatement.Results))
	}

	expression := returnStatement.Results[0]
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok {
			break
		}
		expression = parenthesized.X
	}

	selector, ok := expression.(*ast.SelectorExpr)
	if !ok || selector.Sel == nil {
		return expression.Pos(), "the returned expression is not a direct result.Exception or result.WithWarnings selector"
	}
	if info == nil {
		return expression.Pos(), "type information is unavailable, so the returned constant cannot be proven"
	}
	constant, ok := info.Uses[selector.Sel].(*types.Const)
	if !ok {
		return expression.Pos(), "the returned selector is not a constant; field and dynamic values are not provable"
	}
	if _, ok := allowed[constant]; !ok {
		if constant.Pkg() != nil && constant.Pkg().Path() == resultPackagePath {
			return expression.Pos(), fmt.Sprintf("result.%s is not one of the two explicitly allowed constants", constant.Name())
		}
		return expression.Pos(), "the returned constant does not resolve by go/types to the exact result.Exception or result.WithWarnings object"
	}

	return token.NoPos, ""
}
