package qg

import (
	"go/ast"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const queryReadLibraryPrefix = "github.com/Ekstrem/DigiTFactory.Go.Libraries"

// QueryReadAnalyzer checks the direct-import subset of QG-204/QG-212 for query
// application packages, limited to packages whose import path contains a
// case-sensitive query or queries segment.
var QueryReadAnalyzer = &analysis.Analyzer{
	Name:             "queryread",
	Doc:              "QG-204/QG-212 subset (package-path scope: only packages whose case-sensitive import path contains a /query or /queries segment are checked): query application packages must not directly import commandrepository, queryrepository, eventbus, seedworks/events, or persistence/storage implementation packages; seedworks/repository read contracts are allowed; only direct import declarations are checked, not full QG-204/QG-212 validation",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              queryReadRun,
}

func queryReadRun(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.Pkg == nil || pass.Fset == nil {
		return nil, nil
	}
	if !queryReadIsQueryPackagePath(pass.Pkg.Path()) {
		return nil, nil
	}
	for _, file := range pass.Files {
		if !queryReadProductionFile(pass, file) {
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
			if !queryReadForbiddenImport(importPath) {
				continue
			}
			pass.Reportf(spec.Path.Pos(), "QG-204/QG-212 subset: query application package must not import %q", importPath)
		}
	}
	return nil, nil
}

func queryReadIsQueryPackagePath(importPath string) bool {
	if importPath == "" {
		return false
	}
	for _, segment := range strings.Split(importPath, "/") {
		if segment == "query" || segment == "queries" {
			return true
		}
	}
	return false
}

func queryReadForbiddenImport(importPath string) bool {
	if importPath == "" {
		return false
	}
	lower := strings.ToLower(importPath)
	prefix := strings.ToLower(queryReadLibraryPrefix) + "/"
	if strings.HasPrefix(lower, prefix) {
		relative := strings.TrimPrefix(lower, prefix)
		for _, forbidden := range [...]string{"commandrepository", "queryrepository", "eventbus", "seedworks/events"} {
			if relative == forbidden || strings.HasPrefix(relative, forbidden+"/") {
				return true
			}
		}
	}
	for _, segment := range strings.Split(lower, "/") {
		switch segment {
		case "commandrepository", "queryrepository", "eventbus", "persistence", "storage":
			return true
		}
	}
	return false
}

func queryReadProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}
