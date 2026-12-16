package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	controllerLibraryPrefix = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
	controllerRule          = "QG-410 Go naming subset"
)

// ControllersAnalyzer checks the Go naming-zone subset of QG-410.
var ControllersAnalyzer = &analysis.Analyzer{
	Name:             "controllers",
	Doc:              "QG-410 Go naming subset (naming-zone adapter, not full QG-410 semantics): in consumer packages whose import path has an exact api, httpapi or controllers segment, concrete local types whose names end Controller are reported unless the name is exactly CommandController, exactly QueryController, or starts with Internal. Handler types are ignored. Go has no ASP.NET controller attributes, so route prefixes and HTTP verbs are not inferred or checked in this subset. Type aliases, interfaces, generated files, _test.go files and DigiTFactory framework packages are excluded.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              controllersRun,
}

func controllersRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if pass.Pkg.Scope() == nil || controllersIsFrameworkPackage(pass.Pkg.Path()) {
		return nil, nil
	}
	if !controllersPackageInScope(pass.Pkg.Path()) {
		return nil, nil
	}

	productionFiles := controllersProductionFiles(pass)
	for _, name := range pass.Pkg.Scope().Names() {
		typeName, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		if !strings.HasSuffix(typeName.Name(), "Controller") {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		if _, isInterface := named.Underlying().(*types.Interface); isInterface {
			continue
		}
		if !controllersInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}
		if controllersAllowedName(typeName.Name()) {
			continue
		}
		pass.Reportf(
			typeName.Pos(),
			"%s: controller type %s is not allowed; use exact CommandController, exact QueryController, or an Internal* name",
			controllerRule,
			typeName.Name(),
		)
	}
	return nil, nil
}

func controllersIsFrameworkPackage(path string) bool {
	return path == controllerLibraryPrefix || strings.HasPrefix(path, controllerLibraryPrefix+"/")
}

func controllersPackageInScope(path string) bool {
	if path == "" {
		return false
	}
	for _, segment := range strings.Split(path, "/") {
		switch segment {
		case "api", "httpapi", "controllers":
			return true
		}
	}
	return false
}

func controllersAllowedName(name string) bool {
	return name == "CommandController" ||
		name == "QueryController" ||
		strings.HasPrefix(name, "Internal")
}

func controllersProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func controllersInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}
