package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const contractsDepsLibraryPrefix = "github.com/Ekstrem/DigiTFactory.Go.Libraries"

// ContractsDepsAnalyzer checks the limited Go location and direct-import
// subsets of QG-501/QG-502. The .NET InternalContracts project is represented
// by Go readmodel/contracts package paths.
var ContractsDepsAnalyzer = &analysis.Analyzer{
	Name: "contractsdeps",
	Doc: "QG-501/QG-502 Go adaptation (limited location and direct-import subsets, not full QG-501/QG-502 validation): the .NET InternalContracts project is represented by Go readmodel/contracts package paths. " +
		"QG-501 location subset: in consumer production packages, local non-alias named non-interface types ending ReadModel that declare a field or method named Version are read-model contracts; their package import path must contain an exact readmodel or contracts segment and must not contain a storage or persistence segment, otherwise the type is reported (types without a Version field or method are skipped as a nested-object exception). " +
		"QG-502 direct dependency subset: production packages whose import path has an exact readmodel, contracts or internalcontracts segment must not directly import packages with api, httpapi, application, commands, queries, storage, persistence, infrastructure or domainservices segments, or commandrepository/queryrepository, pgx or database/sql packages (including DigiTFactory commandrepository/queryrepository); direct imports only, no transitive imports. " +
		"seedworks domain/result/serialization and google uuid are allowed. Type aliases, interfaces, generated files, _test.go files and DigiTFactory framework packages are skipped.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              contractsDepsRun,
}

func contractsDepsRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if contractsDepsIsFrameworkPackage(pass.Pkg.Path()) {
		return nil, nil
	}
	contractsDepsCheckReadModels(pass)
	contractsDepsCheckImports(pass)
	return nil, nil
}

func contractsDepsIsFrameworkPackage(importPath string) bool {
	return importPath == contractsDepsLibraryPrefix ||
		strings.HasPrefix(importPath, contractsDepsLibraryPrefix+"/")
}

func contractsDepsCheckReadModels(pass *analysis.Pass) {
	if pass == nil || pass.Pkg == nil || pass.Fset == nil || pass.Pkg.Scope() == nil {
		return
	}
	productionFiles := contractsDepsProductionFiles(pass)
	for _, name := range pass.Pkg.Scope().Names() {
		typeName, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		if !strings.HasSuffix(typeName.Name(), "ReadModel") {
			continue
		}
		if typeName.Pkg() != pass.Pkg {
			continue
		}
		if !contractsDepsPositionInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		if _, isInterface := named.Underlying().(*types.Interface); isInterface {
			continue
		}
		if !contractsDepsHasVersion(named) {
			continue
		}
		if contractsDepsReadModelPlacementAllowed(pass.Pkg.Path()) {
			continue
		}
		pass.Reportf(
			typeName.Pos(),
			"QG-501 Go subset: read-model contract %s must be declared in a package whose import path has an exact readmodel or contracts segment and no storage or persistence segment",
			typeName.Name(),
		)
	}
}

func contractsDepsHasVersion(named *types.Named) bool {
	if named == nil {
		return false
	}
	for index := 0; index < named.NumMethods(); index++ {
		method := named.Method(index)
		if method != nil && method.Name() == "Version" {
			return true
		}
	}
	structType, ok := named.Underlying().(*types.Struct)
	if !ok || structType == nil {
		return false
	}
	for index := 0; index < structType.NumFields(); index++ {
		field := structType.Field(index)
		if field != nil && field.Name() == "Version" {
			return true
		}
	}
	return false
}

func contractsDepsReadModelPlacementAllowed(importPath string) bool {
	if importPath == "" {
		return false
	}
	hasContractSegment := false
	for _, segment := range strings.Split(importPath, "/") {
		switch segment {
		case "storage", "persistence":
			return false
		case "readmodel", "contracts":
			hasContractSegment = true
		}
	}
	return hasContractSegment
}

func contractsDepsCheckImports(pass *analysis.Pass) {
	if pass == nil || pass.Pkg == nil || pass.Fset == nil {
		return
	}
	if !contractsDepsPackageInImportScope(pass.Pkg.Path()) {
		return
	}
	for _, file := range pass.Files {
		if !contractsDepsProductionFile(pass, file) {
			continue
		}
		for _, spec := range file.Imports {
			if spec == nil || spec.Path == nil || spec.Path.Value == "" {
				continue
			}
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil || importPath == "" {
				continue
			}
			if !contractsDepsForbiddenImport(importPath) {
				continue
			}
			pass.Reportf(
				spec.Path.Pos(),
				"QG-502 Go subset: read-model/contracts package must not directly import %q (direct imports only; .NET InternalContracts project maps to readmodel/contracts package paths)",
				importPath,
			)
		}
	}
}

func contractsDepsPackageInImportScope(importPath string) bool {
	if importPath == "" {
		return false
	}
	for _, segment := range strings.Split(importPath, "/") {
		switch segment {
		case "readmodel", "contracts", "internalcontracts":
			return true
		}
	}
	return false
}

func contractsDepsForbiddenImport(importPath string) bool {
	if importPath == "" {
		return false
	}
	lowerPath := strings.ToLower(importPath)
	if lowerPath == "database/sql" || strings.HasPrefix(lowerPath, "database/sql/") {
		return true
	}
	for _, segment := range strings.Split(importPath, "/") {
		switch segment {
		case "api", "httpapi", "application", "commands", "queries",
			"storage", "persistence", "infrastructure", "domainservices",
			"commandrepository", "queryrepository":
			return true
		}
		lowerSegment := strings.ToLower(segment)
		if lowerSegment == "pgx" || strings.HasPrefix(lowerSegment, "pgx") {
			return true
		}
	}
	return false
}

func contractsDepsProductionFiles(pass *analysis.Pass) map[*token.File]bool {
	production := make(map[*token.File]bool)
	if pass == nil || pass.Fset == nil {
		return production
	}
	for _, file := range pass.Files {
		if file == nil {
			continue
		}
		tokenFile := pass.Fset.File(file.Pos())
		if tokenFile == nil {
			continue
		}
		production[tokenFile] = !ast.IsGenerated(file) && !strings.HasSuffix(tokenFile.Name(), "_test.go")
	}
	return production
}

func contractsDepsPositionInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}

func contractsDepsProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}
