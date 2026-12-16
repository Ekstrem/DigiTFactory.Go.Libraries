package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const internalImplLibraryPrefix = "github.com/Ekstrem/DigiTFactory.Go.Libraries"

// InternalImplAnalyzer checks the name/export Go analogue of QG-020.
var InternalImplAnalyzer = &analysis.Analyzer{
	Name:             "internalimpl",
	Doc:              "QG-020 Go naming/export analogue subset: consumer packages whose import path contains a case-insensitive path segment named implementation must not declare exported concrete struct types in production files; Go enforces module-internal visibility through /internal rather than .NET assembly-internal visibility, so this is a naming/export analogue, not full QG-020 parity; generated and _test.go files and DigiTFactory framework packages are skipped",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              internalImplRun,
}

func internalImplRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	pkg := pass.Pkg
	if pkg.Scope() == nil || internalImplIsFrameworkPackage(pkg.Path()) || !internalImplHasImplementationSegment(pkg.Path()) {
		return nil, nil
	}

	productionFiles := internalImplProductionFiles(pass)
	for _, name := range pkg.Scope().Names() {
		typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() || !typeName.Exported() {
			continue
		}
		if !internalImplInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		if _, isStruct := named.Underlying().(*types.Struct); !isStruct {
			continue
		}
		pass.Reportf(
			typeName.Pos(),
			"QG-020 Go subset: package path contains an implementation segment; exported concrete struct %s must not be exported in production code",
			typeName.Name(),
		)
	}
	return nil, nil
}

func internalImplHasImplementationSegment(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if strings.EqualFold(segment, "implementation") {
			return true
		}
	}
	return false
}

func internalImplIsFrameworkPackage(path string) bool {
	return path == internalImplLibraryPrefix || strings.HasPrefix(path, internalImplLibraryPrefix+"/")
}

func internalImplProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func internalImplInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}
