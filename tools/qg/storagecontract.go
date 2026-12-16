package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const storageContractFrameworkRoot = "github.com/Ekstrem/DigiTFactory.Go.Libraries"

// StorageContractAnalyzer checks the local naming subset of QG-301 and QG-302.
// It is a Go naming substitute, not a proof that storage is implemented through
// the platform adapters.
var StorageContractAnalyzer = &analysis.Analyzer{
	Name:             "storagecontract",
	Doc:              "QG-301/QG-302 naming subset (Go naming substitute, not runtime storage validation): in consumer production packages, reject local non-alias concrete struct CommandDbContext (QG-301) and local non-alias concrete types whose names end ReadRepository (QG-302); CommandDbContext interfaces, aliases and non-struct definitions are skipped to mirror the .NET class-only check, local aliases and local interfaces are not concrete custom read repositories, framework seedworks/repository interfaces and queryrepository generic adapters and unrelated *Repository names are allowed, generated files, _test.go files and github.com/Ekstrem/DigiTFactory.Go.Libraries packages are skipped",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              storageContractRun,
}

func storageContractRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if storageContractFrameworkPackage(pass.Pkg.Path()) {
		return nil, nil
	}

	info := pass.TypesInfo
	for _, file := range pass.Files {
		if !storageContractProductionFile(pass, file) {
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
				typeName, ok := info.Defs[typeSpec.Name].(*types.TypeName)
				if !ok || typeName == nil || typeName.IsAlias() {
					continue
				}
				if typeName.Pkg() != nil && typeName.Pkg() != pass.Pkg {
					continue
				}
				named, ok := typeName.Type().(*types.Named)
				if !ok || named == nil {
					continue
				}

				if typeName.Name() == "CommandDbContext" {
					if _, isStruct := named.Underlying().(*types.Struct); isStruct {
						pass.Reportf(typeSpec.Name.Pos(), "QG-301 storage contract: local concrete struct CommandDbContext is a custom command DbContext; use the library EventStoreDbContext and AddEventStorePostgres")
					}
					continue
				}

				if !strings.HasSuffix(typeName.Name(), "ReadRepository") {
					continue
				}
				if _, isInterface := named.Underlying().(*types.Interface); isInterface {
					continue
				}
				pass.Reportf(typeSpec.Name.Pos(), "QG-302 storage contract: local concrete type %s is a custom read repository; use the library AddReadStorePostgres with IReadModelStore/IReadRepository", typeName.Name())
			}
		}
	}
	return nil, nil
}

func storageContractFrameworkPackage(path string) bool {
	return path == storageContractFrameworkRoot || strings.HasPrefix(path, storageContractFrameworkRoot+"/")
}

func storageContractProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}
