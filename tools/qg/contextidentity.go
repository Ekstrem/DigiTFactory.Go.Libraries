package qg

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	contextIdentityDefinitionPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
	contextIdentityCoreLibraryModulePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
)

const contextIdentityMismatchFormat = "QG-619 context identity mismatch (" + qualityGateURL + "): BoundedContextDescription.ContextName %q does not match expected context %q from %s"

// ContextIdentityAnalyzer implements a deliberately limited Go analog of .NET
// QG-619. The .NET analyzer checks that I{Context} : IBoundedContext matches
// BC-{Context}/src/{Context}.* by using reflection (assembly name) and project
// directory layout. Go has no IBoundedContext marker interface, so this
// analyzer instead checks explicit, exact DigiTFactory
// definition.BoundedContextDescription values:
//
//   - direct calls to definition.NewBoundedContextDescription;
//   - direct definition.BoundedContextDescription composite literals.
//
// The expected context is the first dot-separated segment of the last
// slash-separated segment of pass.Module.Path when module metadata is
// available (for example module github.com/Ekstrem/Chat.Go -> Chat and module
// Chat.Messages -> Chat). In GOPATH mode, where pass.Module is nil, the
// expected context is the package path segment immediately before /internal
// (for example example.com/Chat.Other/internal/messages -> Chat); packages
// without module metadata and without such an /internal segment are skipped.
// This path fallback is a Go analyzer-fixture adaptation, not the .NET
// assembly/project structure rule.
//
// Context comparison uses strings.EqualFold because Go module paths are
// case-sensitive and may use different casing; the expected and actual names
// are intended to be the same identifier regardless of case.
//
// Only production files are checked: _test.go and generated (Code generated ...
// DO NOT EDIT.) files are excluded. Packages in the core library module
// (github.com/Ekstrem/DigiTFactory.Go.Libraries/...) are excluded so the
// library's own definitions and framework code are not treated as a consumer.
//
// Limitations: only direct calls/composite literals are inspected, constant
// string expressions are resolved through go/types, and nonconstant names are
// skipped rather than guessed. Multiple descriptors are checked independently;
// QG-618's single-context-per-microservice concept is not analyzed across
// packages. Indirect values (variables, returns from helpers, struct fields)
// and runtime behavior are not proven.
var ContextIdentityAnalyzer = &analysis.Analyzer{
	Name:             "contextidentity",
	Doc:              "QG-619 Go static subset: direct definition.BoundedContextDescription calls and composite literals must match the context derived from the module path base or GOPATH /internal package path; Go has no IBoundedContext marker interface, so this is not full .NET QG-619 reflection/project structure validation",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              contextIdentityRun,
}

func contextIdentityRun(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}

	packagePath := pass.Pkg.Path()
	if contextIdentityCoreLibraryPackage(packagePath) {
		return nil, nil
	}

	modulePath := ""
	if pass.Module != nil {
		modulePath = pass.Module.Path
	}
	expectedContext, fromModule, ok := contextIdentityExpectedContext(modulePath, packagePath)
	if !ok {
		return nil, nil
	}

	definitionPackage := findImportedPackage(pass.Pkg, contextIdentityDefinitionPackagePath, make(map[string]bool))
	if definitionPackage == nil {
		return nil, nil
	}
	descriptionName, ok := definitionPackage.Scope().Lookup("BoundedContextDescription").(*types.TypeName)
	if !ok {
		return nil, nil
	}
	constructor, ok := definitionPackage.Scope().Lookup("NewBoundedContextDescription").(*types.Func)
	if !ok {
		return nil, nil
	}
	contextNameField, ok := contextIdentityContextNameField(descriptionName.Type())
	if !ok {
		return nil, nil
	}

	for _, file := range pass.Files {
		if !contextIdentityProductionFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.CallExpr:
				if !contextIdentityIsConstructorCall(node, pass.TypesInfo, constructor) {
					return true
				}
				if len(node.Args) == 0 {
					return true
				}
				contextIdentityCheck(pass, node.Pos(), node.Args[0], expectedContext, fromModule, modulePath, packagePath)
			case *ast.CompositeLit:
				if !contextIdentityIsDescriptionType(pass.TypesInfo.TypeOf(node), descriptionName.Type()) {
					return true
				}
				value, present := contextIdentityCompositeContextValue(node, contextNameField)
				if !present {
					// An omitted ContextName has the constant zero value "", which
					// cannot match a derived context.
					contextIdentityReport(pass, node.Pos(), "", expectedContext, fromModule, modulePath, packagePath)
					return true
				}
				contextIdentityCheck(pass, node.Pos(), value, expectedContext, fromModule, modulePath, packagePath)
			}
			return true
		})
	}

	return nil, nil
}

// contextIdentityExpectedContext derives the expected context and reports
// whether it came from module metadata. The boolean result is false when
// neither module metadata nor an /internal package-path segment is available.
func contextIdentityExpectedContext(modulePath, packagePath string) (string, bool, bool) {
	if modulePath != "" {
		base := path.Base(modulePath)
		if base != "." && base != "/" {
			if expected, ok := contextIdentityFirstDotSegment(base); ok {
				return expected, true, true
			}
		}
	}

	segments := strings.Split(packagePath, "/")
	for index := 1; index < len(segments); index++ {
		if segments[index] != "internal" {
			continue
		}
		if expected, ok := contextIdentityFirstDotSegment(segments[index-1]); ok {
			return expected, false, true
		}
		return "", false, false
	}
	return "", false, false
}

func contextIdentityFirstDotSegment(segment string) (string, bool) {
	if segment == "" || segment == "." || segment == ".." {
		return "", false
	}
	if dot := strings.IndexByte(segment, '.'); dot >= 0 {
		segment = segment[:dot]
	}
	if segment == "" {
		return "", false
	}
	return segment, true
}

func contextIdentityCoreLibraryPackage(packagePath string) bool {
	return packagePath == contextIdentityCoreLibraryModulePath ||
		strings.HasPrefix(packagePath, contextIdentityCoreLibraryModulePath+"/")
}

func contextIdentityProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}

func contextIdentityContextNameField(descriptionType types.Type) (int, bool) {
	structure, ok := types.Unalias(descriptionType).Underlying().(*types.Struct)
	if !ok {
		return 0, false
	}
	for index := 0; index < structure.NumFields(); index++ {
		field := structure.Field(index)
		if field.Name() != "ContextName" {
			continue
		}
		basic, ok := types.Unalias(field.Type()).(*types.Basic)
		if !ok || basic.Kind() != types.String {
			return 0, false
		}
		return index, true
	}
	return 0, false
}

func contextIdentityIsDescriptionType(candidate, descriptionType types.Type) bool {
	return candidate != nil && descriptionType != nil &&
		types.Identical(types.Unalias(candidate), types.Unalias(descriptionType))
}

func contextIdentityCompositeContextValue(literal *ast.CompositeLit, fieldIndex int) (ast.Expr, bool) {
	for index, element := range literal.Elts {
		if keyValue, ok := element.(*ast.KeyValueExpr); ok {
			if key, ok := keyValue.Key.(*ast.Ident); ok && key.Name == "ContextName" {
				return keyValue.Value, true
			}
			continue
		}
		if index == fieldIndex {
			return element, true
		}
	}
	return nil, false
}

func contextIdentityIsConstructorCall(call *ast.CallExpr, info *types.Info, constructor *types.Func) bool {
	if call == nil || constructor == nil {
		return false
	}
	called := contextIdentityCalledFunction(call, info)
	return called != nil && called.Origin() == constructor.Origin()
}

func contextIdentityCalledFunction(call *ast.CallExpr, info *types.Info) *types.Func {
	if call == nil || info == nil {
		return nil
	}
	function := contextIdentityUnparen(call.Fun)
	for {
		switch instantiated := function.(type) {
		case *ast.IndexExpr:
			function = contextIdentityUnparen(instantiated.X)
		case *ast.IndexListExpr:
			function = contextIdentityUnparen(instantiated.X)
		default:
			goto resolved
		}
	}

resolved:
	var object types.Object
	switch function := function.(type) {
	case *ast.Ident:
		object = info.Uses[function]
	case *ast.SelectorExpr:
		if function.Sel != nil {
			object = info.Uses[function.Sel]
		}
	}
	called, _ := object.(*types.Func)
	return called
}

func contextIdentityUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok {
			return expression
		}
		expression = parenthesized.X
	}
}

func contextIdentityCheck(
	pass *analysis.Pass,
	pos token.Pos,
	expression ast.Expr,
	expectedContext string,
	fromModule bool,
	modulePath string,
	packagePath string,
) {
	actual, ok := contextIdentityConstantString(expression, pass.TypesInfo)
	if !ok {
		return
	}
	if strings.EqualFold(actual, expectedContext) {
		return
	}
	contextIdentityReport(pass, pos, actual, expectedContext, fromModule, modulePath, packagePath)
}

func contextIdentityConstantString(expression ast.Expr, info *types.Info) (string, bool) {
	if expression == nil || info == nil {
		return "", false
	}
	tv, ok := info.Types[expression]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

func contextIdentityReport(
	pass *analysis.Pass,
	pos token.Pos,
	actualContext string,
	expectedContext string,
	fromModule bool,
	modulePath string,
	packagePath string,
) {
	source := fmt.Sprintf("module path %q", modulePath)
	if !fromModule {
		source = fmt.Sprintf("GOPATH package path %q", packagePath)
	}
	pass.Report(analysis.Diagnostic{
		Pos:      pos,
		Category: "QG-619",
		Message:  fmt.Sprintf(contextIdentityMismatchFormat, actualContext, expectedContext, source),
		URL:      qualityGateURL,
	})
}
