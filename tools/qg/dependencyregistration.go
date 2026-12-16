package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	dependencyRegistrationLibraryPrefix = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
	dependencyRegistrationSymbolName    = "RegisterDependencies"
	dependencyRegistrationProviderToken = "Provider"
)

var dependencyRegistrationObserverTokens = [...]string{
	"Observer",
	"Subscribe",
	"SubscribeDurable",
	"Notifier",
	"BusAdapter",
}

// DependencyRegistrationAnalyzer checks the legacy Go subset of QG-105.
var DependencyRegistrationAnalyzer = &analysis.Analyzer{
	Name:             "dependencyregistration",
	Doc:              "QG-105 legacy dependency-registration Go subset: in consumer production packages (generated files, _test.go files and github.com/Ekstrem/DigiTFactory.Go.Libraries framework packages are skipped), a local type or function named exactly RegisterDependencies is inspected for identifier names in its declaration, methods and bodies. It must reference at least one identifier containing Provider and at least one observer/registration identifier containing Observer, Subscribe, SubscribeDurable, Notifier or BusAdapter; otherwise QG-105 is reported at the symbol. Packages with no local RegisterDependencies symbol emit nothing. Go has no Autofac or RegisterType/IObserver registration API, so this is only a legacy composition/DI-registration identifier proxy, not full validation that provider and observer registration runs or is correct; the main Go path wires dependencies explicitly.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              dependencyRegistrationRun,
}

func dependencyRegistrationRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.Fset == nil || pass.Pkg.Scope() == nil {
		return nil, nil
	}
	if dependencyRegistrationIsFrameworkPackage(pass.Pkg.Path()) {
		return nil, nil
	}
	symbol := pass.Pkg.Scope().Lookup(dependencyRegistrationSymbolName)
	if symbol == nil || symbol.Pkg() != pass.Pkg {
		return nil, nil
	}
	switch symbol.(type) {
	case *types.Func, *types.TypeName:
	default:
		return nil, nil
	}

	production := dependencyRegistrationProductionFiles(pass)
	if !dependencyRegistrationInProduction(pass, production, symbol.Pos()) {
		return nil, nil
	}

	hasProvider := false
	hasObserver := false
	for _, node := range dependencyRegistrationSymbolNodes(pass, production, symbol) {
		if node == nil {
			continue
		}
		ast.Inspect(node, func(current ast.Node) bool {
			identifier, ok := current.(*ast.Ident)
			if !ok || identifier == nil {
				return true
			}
			if strings.Contains(identifier.Name, dependencyRegistrationProviderToken) {
				hasProvider = true
			}
			for _, token := range dependencyRegistrationObserverTokens {
				if strings.Contains(identifier.Name, token) {
					hasObserver = true
					break
				}
			}
			return true
		})
	}
	if hasProvider && hasObserver {
		return nil, nil
	}

	missing := make([]string, 0, 2)
	if !hasProvider {
		missing = append(missing, "Provider identifier")
	}
	if !hasObserver {
		missing = append(missing, "observer registration identifier (Observer, Subscribe, SubscribeDurable, Notifier or BusAdapter)")
	}
	pass.Reportf(
		symbol.Pos(),
		"QG-105 legacy dependency registration: RegisterDependencies must reference a Provider identifier and an observer registration identifier; missing %s",
		strings.Join(missing, " and "),
	)
	return nil, nil
}

func dependencyRegistrationProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func dependencyRegistrationInProduction(pass *analysis.Pass, production map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && production[tokenFile]
}

func dependencyRegistrationFileIsProduction(pass *analysis.Pass, production map[*token.File]bool, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && production[tokenFile]
}

func dependencyRegistrationIsFrameworkPackage(path string) bool {
	return path == dependencyRegistrationLibraryPrefix || strings.HasPrefix(path, dependencyRegistrationLibraryPrefix+"/")
}

func dependencyRegistrationSymbolNodes(
	pass *analysis.Pass,
	production map[*token.File]bool,
	symbol types.Object,
) []ast.Node {
	if pass == nil || symbol == nil {
		return nil
	}
	_, isFunction := symbol.(*types.Func)
	_, isType := symbol.(*types.TypeName)
	if !isFunction && !isType {
		return nil
	}

	var nodes []ast.Node
	for _, file := range pass.Files {
		if !dependencyRegistrationFileIsProduction(pass, production, file) {
			continue
		}
		for _, declaration := range file.Decls {
			switch declaration := declaration.(type) {
			case *ast.FuncDecl:
				if declaration == nil || declaration.Name == nil {
					continue
				}
				if isFunction &&
					declaration.Recv == nil &&
					declaration.Name.Name == dependencyRegistrationSymbolName {
					nodes = append(nodes, declaration)
				}
				if isType &&
					declaration.Recv != nil &&
					dependencyRegistrationReceiverTypeName(declaration.Recv) == dependencyRegistrationSymbolName {
					nodes = append(nodes, declaration)
				}
			case *ast.GenDecl:
				if !isType {
					continue
				}
				for _, specification := range declaration.Specs {
					typeSpecification, ok := specification.(*ast.TypeSpec)
					if !ok ||
						typeSpecification == nil ||
						typeSpecification.Name == nil ||
						typeSpecification.Name.Name != dependencyRegistrationSymbolName {
						continue
					}
					nodes = append(nodes, typeSpecification)
				}
			}
		}
	}
	return nodes
}

func dependencyRegistrationReceiverTypeName(receivers *ast.FieldList) string {
	if receivers == nil || len(receivers.List) == 0 || receivers.List[0] == nil {
		return ""
	}
	return dependencyRegistrationExpressionTypeName(receivers.List[0].Type)
}

func dependencyRegistrationExpressionTypeName(expression ast.Expr) string {
	switch expression := expression.(type) {
	case *ast.Ident:
		if expression == nil {
			return ""
		}
		return expression.Name
	case *ast.StarExpr:
		if expression == nil {
			return ""
		}
		return dependencyRegistrationExpressionTypeName(expression.X)
	case *ast.ParenExpr:
		if expression == nil {
			return ""
		}
		return dependencyRegistrationExpressionTypeName(expression.X)
	case *ast.IndexExpr:
		if expression == nil {
			return ""
		}
		return dependencyRegistrationExpressionTypeName(expression.X)
	case *ast.IndexListExpr:
		if expression == nil {
			return ""
		}
		return dependencyRegistrationExpressionTypeName(expression.X)
	default:
		return ""
	}
}
