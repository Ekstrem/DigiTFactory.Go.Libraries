package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	customInfraFrameworkRoot       = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
	customInfraEventsPackagePath   = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	customInfraPostgresPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres"
)

var customInfraDuplicateNames = map[string]struct{}{
	"EventBus":                            {},
	"EventBusProducer":                    {},
	"EventBusConsumer":                    {},
	"DurableEventBus":                     {},
	"EventStoreRepository":                {},
	"ExpectedVersionEventStoreRepository": {},
	"EventHistoryRepository":              {},
	"ReadRepository":                      {},
	"ReadModelStore":                      {},
	"AnemicModelRepository":               {},
	"CommandRepository":                   {},
	"QueryRepository":                     {},
}

// CustomInfraAnalyzer checks the name-duplication and concrete implementation
// subsets of QG-106 and QG-301.
var CustomInfraAnalyzer = &analysis.Analyzer{
	Name:             "custominfra",
	Doc:              "QG-106/QG-301 subset: consumer-local non-alias declarations duplicating exact framework infrastructure names and concrete non-generic event-bus or event-store implementations; aliases to exact framework types are accepted, generated/test and framework packages are skipped, and generic repository implementations are not checked",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              customInfraRun,
}

type customInfraTarget struct {
	name  string
	iface *types.Interface
}

func customInfraRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if customInfraFrameworkPackage(pass.Pkg.Path()) {
		return nil, nil
	}

	targets := customInfraTargets(pass.Pkg)
	info := pass.TypesInfo
	for _, file := range pass.Files {
		if !customInfraProductionFile(pass, file) {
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

				if _, duplicate := customInfraDuplicateNames[typeName.Name()]; duplicate {
					pass.Reportf(typeSpec.Name.Pos(), "QG-106 custom infrastructure: local declaration duplicates framework infrastructure name %s", typeName.Name())
					continue
				}

				implemented := customInfraImplementedTargets(typeName, targets)
				if len(implemented) == 0 {
					continue
				}
				pass.Reportf(typeSpec.Name.Pos(), "QG-301 custom infrastructure: local concrete type %s implements framework %s", typeName.Name(), strings.Join(implemented, ", "))
			}
		}
	}
	return nil, nil
}

func customInfraFrameworkPackage(path string) bool {
	return path == customInfraFrameworkRoot || strings.HasPrefix(path, customInfraFrameworkRoot+"/")
}

func customInfraProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil || ast.IsGenerated(file) {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}

func customInfraTargets(pkg *types.Package) []customInfraTarget {
	if pkg == nil {
		return nil
	}

	var targets []customInfraTarget
	if eventsPackage := findImportedPackage(pkg, customInfraEventsPackagePath, make(map[string]bool)); eventsPackage != nil {
		for _, name := range []string{"EventBus", "DurableEventBus"} {
			if iface := customInfraExactInterface(eventsPackage, name); iface != nil {
				targets = append(targets, customInfraTarget{name: "events." + name, iface: iface})
			}
		}
	}
	if postgresPackage := findImportedPackage(pkg, customInfraPostgresPackagePath, make(map[string]bool)); postgresPackage != nil {
		if iface := customInfraExactInterface(postgresPackage, "EventStoreRepository"); iface != nil {
			targets = append(targets, customInfraTarget{name: "commandrepository/postgres.EventStoreRepository", iface: iface})
		}
	}
	return targets
}

func customInfraExactInterface(pkg *types.Package, name string) *types.Interface {
	if pkg == nil {
		return nil
	}
	typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
	if !ok || typeName == nil || typeName.IsAlias() {
		return nil
	}
	named, ok := typeName.Type().(*types.Named)
	if !ok || named == nil || named.TypeParams().Len() != 0 {
		return nil
	}
	iface, ok := named.Underlying().(*types.Interface)
	if !ok || iface == nil {
		return nil
	}
	return iface.Complete()
}

func customInfraImplementedTargets(typeName *types.TypeName, targets []customInfraTarget) []string {
	if typeName == nil || len(targets) == 0 {
		return nil
	}
	named, ok := typeName.Type().(*types.Named)
	if !ok || named == nil || named.TypeParams().Len() != 0 {
		return nil
	}
	if _, isInterface := named.Underlying().(*types.Interface); isInterface {
		return nil
	}

	pointer := types.NewPointer(named)
	var implemented []string
	for _, target := range targets {
		if target.iface == nil {
			continue
		}
		if customInfraImplements(named, target.iface) || customInfraImplements(pointer, target.iface) {
			implemented = append(implemented, target.name)
		}
	}
	return implemented
}

func customInfraImplements(typ types.Type, iface *types.Interface) (ok bool) {
	if typ == nil || iface == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return types.Implements(typ, iface)
}
