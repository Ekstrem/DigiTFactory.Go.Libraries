package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	domainDepsTacticalPatternsPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	domainDepsLibraryPrefix               = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
)

// DomainDepsAnalyzer checks the direct-import subset of QG-001/QG-107 for
// packages that declare a concrete implementation of the exact SeedWorks
// AnemicModel interface.
var DomainDepsAnalyzer = &analysis.Analyzer{
	Name:             "domaindeps",
	Doc:              "QG-001/QG-107 subset: consumer packages declaring a concrete value- or pointer-receiver implementation of exact seedworks/tacticalpatterns.AnemicModel are domain packages; direct imports of database/sql, io, os, net*, pgx, mongo, redis, kafka, gocql, grpc, DigiTFactory commandrepository/queryrepository/eventbus/seedworks/repository and service paths with application/commands/queries/httpapi/api/persistence/storage/domainservices/infrastructure/adapter segments are rejected. Only direct import declarations are checked, not transitive imports; accepted SeedWorks packages include definition/events/result/invariants/tacticalpatterns/characteristics/serialization and stdlib is generally allowed. The DigiTFactory library itself is skipped because it owns the infrastructure ports. This is not full QG-001/QG-107 validation",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              domainDepsRun,
}

func domainDepsRun(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if pass.Pkg.Path() == domainDepsLibraryPrefix || strings.HasPrefix(pass.Pkg.Path(), domainDepsLibraryPrefix+"/") {
		// The framework owns repository/event-bus abstractions and must not be
		// diagnosed as a consumer domain layer for importing its own ports.
		return nil, nil
	}
	if !domainDepsPackageIsDomain(pass) {
		return nil, nil
	}

	for _, file := range pass.Files {
		if !domainDepsProductionFile(pass, file) {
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
			if !domainDepsForbiddenImport(importPath) {
				continue
			}
			pass.Reportf(spec.Path.Pos(), "QG-001/QG-107 subset: domain package must not import %q", importPath)
		}
	}

	return nil, nil
}

func domainDepsPackageIsDomain(pass *analysis.Pass) bool {
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return false
	}
	anemicModel := domainDepsAnemicModel(pass)
	if anemicModel == nil {
		return false
	}
	productionFiles := domainDepsProductionFiles(pass)
	for _, name := range pass.Pkg.Scope().Names() {
		typeName, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		if !domainDepsTypeInProduction(pass, productionFiles, typeName) {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil || named.Obj() == nil {
			continue
		}
		if _, ok := named.Underlying().(*types.Interface); ok {
			continue
		}
		if types.Implements(named, anemicModel) || types.Implements(types.NewPointer(named), anemicModel) {
			return true
		}
	}
	return false
}

func domainDepsAnemicModel(pass *analysis.Pass) *types.Interface {
	if pass == nil || pass.Pkg == nil {
		return nil
	}
	tacticalPatterns := findImportedPackage(pass.Pkg, domainDepsTacticalPatternsPackagePath, make(map[string]bool))
	if tacticalPatterns == nil || tacticalPatterns.Scope() == nil {
		return nil
	}
	typeName, ok := tacticalPatterns.Scope().Lookup("AnemicModel").(*types.TypeName)
	if !ok || typeName == nil {
		return nil
	}
	anemicModel, ok := types.Unalias(typeName.Type()).Underlying().(*types.Interface)
	if !ok || anemicModel == nil {
		return nil
	}
	return anemicModel.Complete()
}

func domainDepsProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func domainDepsTypeInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, typeName *types.TypeName) bool {
	if pass == nil || pass.Fset == nil || typeName == nil || !typeName.Pos().IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(typeName.Pos())
	if tokenFile == nil {
		return false
	}
	return productionFiles[tokenFile]
}

func domainDepsProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}

func domainDepsForbiddenImport(importPath string) bool {
	if importPath == "" {
		return false
	}
	lower := strings.ToLower(importPath)
	for _, root := range [...]string{"database/sql", "io", "os", "net"} {
		if lower == root || strings.HasPrefix(lower, root+"/") {
			return true
		}
	}
	for _, segment := range strings.Split(lower, "/") {
		switch segment {
		case "application", "commands", "queries", "httpapi", "api", "persistence", "storage", "domainservices", "infrastructure", "adapter":
			return true
		}
		if strings.HasPrefix(segment, "pgx") ||
			strings.Contains(segment, "mongo") ||
			strings.Contains(segment, "redis") ||
			strings.Contains(segment, "kafka") ||
			strings.Contains(segment, "gocql") ||
			strings.Contains(segment, "grpc") {
			return true
		}
	}
	prefix := strings.ToLower(domainDepsLibraryPrefix) + "/"
	if !strings.HasPrefix(lower, prefix) {
		return false
	}
	relative := strings.TrimPrefix(lower, prefix)
	for _, forbidden := range [...]string{"commandrepository", "queryrepository", "eventbus", "seedworks/repository"} {
		if relative == forbidden || strings.HasPrefix(relative, forbidden+"/") {
			return true
		}
	}
	return false
}
