package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const noAbstractAggregateLibraryPrefix = "github.com/Ekstrem/DigiTFactory.Go.Libraries"

var noAbstractAggregateBannedNames = map[string]struct{}{
	"AbstractAggregateFactory":     {},
	"DynamicAggregateRoot":         {},
	"DynamicAnemicModel":           {},
	"DynamicValueObject":           {},
	"DynamicBoundedContextScope":   {},
	"DynamicCollectionValueObject": {},
	"MetadataBusinessOperation":    {},
	"ModelMerger":                  {},
}

// NoAbstractAggregateAnalyzer checks the Go name/generic subset of QG-004/QG-602.
var NoAbstractAggregateAnalyzer = &analysis.Analyzer{
	Name:             "noabstractaggregate",
	Doc:              "QG-004/QG-602 Go name/generic subset: in consumer packages, local type declarations that are structs, interfaces, or aliases and whose exact names are AbstractAggregateFactory, DynamicAggregateRoot, DynamicAnemicModel, DynamicValueObject, DynamicBoundedContextScope, DynamicCollectionValueObject, MetadataBusinessOperation, or ModelMerger are reported, as is any local type named Aggregate with more than zero type parameters (generic wrapper); this is a Go name/generic substitute for the .NET metadata-driven base-type ban, usage of metadata-driven framework types is not inferred, and framework packages such as tacticalpatterns.Aggregate are not flagged; generated and _test.go files and DigiTFactory framework packages are skipped",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              noAbstractAggregateRun,
}

func noAbstractAggregateRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	pkg := pass.Pkg
	if pkg.Scope() == nil || noAbstractAggregateIsFrameworkPackage(pkg.Path()) {
		return nil, nil
	}

	productionFiles := noAbstractAggregateProductionFiles(pass)
	for _, file := range pass.Files {
		if file == nil {
			continue
		}
		tokenFile := pass.Fset.File(file.Pos())
		if tokenFile == nil || !productionFiles[tokenFile] {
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
				name := typeSpec.Name.Name
				if name == "Aggregate" {
					if count := noAbstractAggregateTypeParameterCount(typeSpec); count > 0 {
						pass.Reportf(
							typeSpec.Name.Pos(),
							"QG-004/QG-602 Go name subset: local generic type Aggregate has %d type parameters; generic Aggregate wrappers are not allowed",
							count,
						)
						continue
					}
				}
				if _, banned := noAbstractAggregateBannedNames[name]; !banned {
					continue
				}
				if !noAbstractAggregateReportableDeclaration(pass, typeSpec) {
					continue
				}
				pass.Reportf(
					typeSpec.Name.Pos(),
					"QG-004/QG-602 Go name subset: local declaration %s uses a banned metadata-driven framework type name",
					name,
				)
			}
		}
	}
	return nil, nil
}

func noAbstractAggregateTypeParameterCount(typeSpec *ast.TypeSpec) int {
	if typeSpec == nil || typeSpec.TypeParams == nil {
		return 0
	}
	count := 0
	for _, field := range typeSpec.TypeParams.List {
		if field == nil {
			continue
		}
		count += len(field.Names)
	}
	return count
}

func noAbstractAggregateReportableDeclaration(pass *analysis.Pass, typeSpec *ast.TypeSpec) bool {
	if typeSpec == nil || typeSpec.Name == nil {
		return false
	}
	if typeSpec.Assign.IsValid() {
		return true
	}
	switch typeSpec.Type.(type) {
	case *ast.StructType, *ast.InterfaceType:
		return true
	}
	if pass == nil || pass.TypesInfo == nil {
		return false
	}
	typeName, ok := pass.TypesInfo.Defs[typeSpec.Name].(*types.TypeName)
	if !ok || typeName == nil {
		return false
	}
	if typeName.IsAlias() {
		return true
	}
	switch types.Unalias(typeName.Type()).Underlying().(type) {
	case *types.Struct, *types.Interface:
		return true
	}
	return false
}

func noAbstractAggregateIsFrameworkPackage(path string) bool {
	return path == noAbstractAggregateLibraryPrefix || strings.HasPrefix(path, noAbstractAggregateLibraryPrefix+"/")
}

func noAbstractAggregateProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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
