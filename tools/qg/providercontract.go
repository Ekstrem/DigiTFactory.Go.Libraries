package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	providerContractLibraryPrefix       = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
	providerContractAggregateProvider   = "AggregateProvider"
	providerContractNotifier            = "Notifier"
	providerContractBusAdapter          = "BusAdapter"
	providerContractRetrievalNameSuffix = "Handler"
)

var providerContractRetrievalMethodNames = map[string]struct{}{
	"GetAggregate":           {},
	"GetAggregateAsync":      {},
	"GetAggregateByID":       {},
	"GetAggregateByIDAsync":  {},
	"GetAggregateByVersion":  {},
}

var providerContractPersistenceIdentifiers = map[string]struct{}{
	"SaveEvent":         {},
	"SaveEventAsync":    {},
	"SaveEventExpected": {},
	"Upsert":            {},
	"UpsertAsync":       {},
}

var providerContractPublicationKeywords = [...]string{
	"Bus",
	"Publish",
	"OnResult",
	"Observer",
	"Subscribe",
	"Notify",
}

var providerContractLibraryDependencyTokens = [...]string{
	"EventStoreRepository",
	"AnemicModelRepository",
	"EventBus",
}

var providerContractScopedPathSegments = map[string]struct{}{
	"application": {},
	"commands":    {},
	"handlers":    {},
	"api":         {},
}

// ProviderContractAnalyzer checks the structural legacy subset of
// QG-101/QG-102/QG-103/QG-104/QG-109/QG-110.
var ProviderContractAnalyzer = &analysis.Analyzer{
	Name:             "providercontract",
	Doc:              "QG-101/QG-102/QG-103/QG-104/QG-109/QG-110 legacy provider-contract Go subset: optional local concrete struct types AggregateProvider, Notifier and BusAdapter in consumer production packages are checked only when declared, generated files, _test.go files and DigiTFactory framework packages are skipped. QG-101 requires AggregateProvider methods and package-level factories returning *AggregateProvider to reference Notifier; QG-102 requires the same scope to reference an identifier containing both Default and AnemicModel (case-sensitive); QG-109 requires AggregateProvider fields and factory parameters to include a DigiTFactory library dependency named EventStoreRepository, AnemicModelRepository or EventBus and forbids CommandDbContext, *CommandRepository and *ReadRepository; QG-103 requires Notifier to wrap an Aggregate field or parameter and reference Bus, Publish, OnResult, Observer, Subscribe or Notify in its methods, and Go has no IObservable or aggregate marker, so QG-103 is only a structural legacy subset; QG-104 forbids SaveEvent, SaveEventAsync, SaveEventExpected, Upsert and UpsertAsync in BusAdapter methods and requires Publish or PublishAsync, intentionally flagging a legacy BusAdapter that persists, while the main Go path uses DurableEventBus subscribers rather than BusAdapter; QG-110 flags direct GetAggregate, GetAggregateAsync, GetAggregateByID, GetAggregateByIDAsync and GetAggregateByVersion method calls in production packages with an exact application/commands/handlers/api path segment or with local type names ending Handler, because Go's synchronous AggregateExecutor.Execute replaces provider-with-completion retrieval and direct provider retrieval in handler/application packages is outside the main path. These are optional legacy architecture names and the main Go path uses AggregateExecutor; this is not full .NET QG-101/102/103/104/109/110 validation and does not prove runtime behavior.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              providerContractRun,
}

type providerContractTarget struct {
	typeName *types.TypeName
	named    *types.Named
}

func providerContractRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	pkg := pass.Pkg
	if pkg.Scope() == nil || providerContractIsFrameworkPackage(pkg.Path()) {
		return nil, nil
	}

	productionFiles := providerContractProductionFiles(pass)
	targets := make(map[string]*providerContractTarget)
	for _, name := range [...]string{providerContractAggregateProvider, providerContractNotifier, providerContractBusAdapter} {
		if target := providerContractLocalTarget(pass, productionFiles, name); target != nil {
			targets[name] = target
		}
	}

	if target := targets[providerContractAggregateProvider]; target != nil {
		methods, factories := providerContractTargetDeclarations(pass, productionFiles, target)
		providerContractCheckAggregateProvider(pass, target, methods, factories)
	}
	if target := targets[providerContractNotifier]; target != nil {
		methods, factories := providerContractTargetDeclarations(pass, productionFiles, target)
		providerContractCheckNotifier(pass, target, methods, factories)
	}
	if target := targets[providerContractBusAdapter]; target != nil {
		methods, _ := providerContractTargetDeclarations(pass, productionFiles, target)
		providerContractCheckBusAdapter(pass, target, methods)
	}

	providerContractCheckRetrievalCalls(pass, productionFiles)
	return nil, nil
}

func providerContractIsFrameworkPackage(path string) bool {
	return path == providerContractLibraryPrefix || strings.HasPrefix(path, providerContractLibraryPrefix+"/")
}

func providerContractProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func providerContractInProduction(pass *analysis.Pass, production map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && production[tokenFile]
}

func providerContractFileIsProduction(pass *analysis.Pass, production map[*token.File]bool, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && production[tokenFile]
}

func providerContractLocalTarget(pass *analysis.Pass, production map[*token.File]bool, name string) *providerContractTarget {
	if pass == nil || pass.Pkg == nil || pass.Pkg.Scope() == nil {
		return nil
	}
	typeName, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName)
	if !ok || typeName == nil || typeName.IsAlias() || typeName.Pkg() != pass.Pkg {
		return nil
	}
	if !providerContractInProduction(pass, production, typeName.Pos()) {
		return nil
	}
	named, ok := types.Unalias(typeName.Type()).(*types.Named)
	if !ok || named == nil || named.TypeParams().Len() != 0 {
		return nil
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return nil
	}
	return &providerContractTarget{typeName: typeName, named: named}
}

func providerContractTargetDeclarations(pass *analysis.Pass, production map[*token.File]bool, target *providerContractTarget) (methods, factories []*ast.FuncDecl) {
	if pass == nil || pass.TypesInfo == nil || target == nil || target.named == nil {
		return nil, nil
	}
	for _, file := range pass.Files {
		if !providerContractFileIsProduction(pass, production, file) {
			continue
		}
		for _, declaration := range file.Decls {
			declaration, ok := declaration.(*ast.FuncDecl)
			if !ok || declaration == nil || declaration.Name == nil {
				continue
			}
			function, ok := pass.TypesInfo.Defs[declaration.Name].(*types.Func)
			if !ok || function == nil {
				continue
			}
			signature, ok := function.Type().(*types.Signature)
			if !ok || signature == nil {
				continue
			}
			if signature.Recv() != nil {
				if providerContractNamedType(signature.Recv().Type()) == target.named {
					methods = append(methods, declaration)
				}
				continue
			}
			if providerContractResultIsPointerTo(signature, target.named) {
				factories = append(factories, declaration)
			}
		}
	}
	return methods, factories
}

func providerContractNamedType(typ types.Type) *types.Named {
	if typ == nil {
		return nil
	}
	typ = types.Unalias(typ)
	for {
		pointer, ok := typ.(*types.Pointer)
		if !ok || pointer == nil {
			break
		}
		typ = types.Unalias(pointer.Elem())
	}
	named, _ := typ.(*types.Named)
	return named
}

func providerContractResultIsPointerTo(signature *types.Signature, target *types.Named) bool {
	if signature == nil || target == nil || signature.Results() == nil || signature.Results().Len() != 1 {
		return false
	}
	result := types.Unalias(signature.Results().At(0).Type())
	pointer, ok := result.(*types.Pointer)
	if !ok || pointer == nil {
		return false
	}
	named, ok := types.Unalias(pointer.Elem()).(*types.Named)
	return ok && named != nil && named.Obj() == target.Obj()
}

func providerContractWalkIdentifiers(node ast.Node, visit func(string)) {
	if node == nil || visit == nil {
		return
	}
	ast.Inspect(node, func(node ast.Node) bool {
		identifier, ok := node.(*ast.Ident)
		if !ok || identifier == nil {
			return true
		}
		visit(identifier.Name)
		return true
	})
}

func providerContractSignature(pass *analysis.Pass, declaration *ast.FuncDecl) *types.Signature {
	if pass == nil || pass.TypesInfo == nil || declaration == nil || declaration.Name == nil {
		return nil
	}
	function, ok := pass.TypesInfo.Defs[declaration.Name].(*types.Func)
	if !ok || function == nil {
		return nil
	}
	signature, _ := function.Type().(*types.Signature)
	return signature
}

func providerContractCheckAggregateProvider(pass *analysis.Pass, target *providerContractTarget, methods, factories []*ast.FuncDecl) {
	if pass == nil || target == nil || target.typeName == nil || target.named == nil {
		return
	}
	hasNotifier := false
	hasDefaultAnemicModel := false
	for _, declaration := range append(append([]*ast.FuncDecl(nil), methods...), factories...) {
		providerContractWalkIdentifiers(declaration, func(name string) {
			if strings.Contains(name, providerContractNotifier) {
				hasNotifier = true
			}
			if strings.Contains(name, "Default") && strings.Contains(name, "AnemicModel") {
				hasDefaultAnemicModel = true
			}
		})
	}
	position := target.typeName.Pos()
	if !hasNotifier {
		pass.Reportf(
			position,
			"QG-101 legacy provider contract: AggregateProvider must reference Notifier in its methods or factories",
		)
	}
	if !hasDefaultAnemicModel {
		pass.Reportf(
			position,
			"QG-102 legacy provider contract: AggregateProvider must reference an identifier containing Default and AnemicModel in its methods or factories",
		)
	}
	providerContractCheckAggregateProviderDependencies(pass, target, factories)
}

func providerContractCheckAggregateProviderDependencies(pass *analysis.Pass, target *providerContractTarget, factories []*ast.FuncDecl) {
	if pass == nil || target == nil || target.named == nil {
		return
	}
	hasLibraryDependency := false
	forbiddenSeen := make(map[string]bool)
	var forbidden []string

	inspectType := func(typ types.Type) {
		for _, named := range providerContractNamedDependencies(typ) {
			object := named.Obj()
			if object == nil {
				continue
			}
			name := object.Name()
			if object.Pkg() != nil && providerContractIsLibraryPackage(object.Pkg().Path()) {
				for _, token := range providerContractLibraryDependencyTokens {
					if strings.Contains(name, token) {
						hasLibraryDependency = true
					}
				}
			}
			if name == "CommandDbContext" ||
				strings.HasSuffix(name, "CommandRepository") ||
				strings.HasSuffix(name, "ReadRepository") {
				if !forbiddenSeen[name] {
					forbiddenSeen[name] = true
					forbidden = append(forbidden, name)
				}
			}
		}
	}

	if structure, ok := target.named.Underlying().(*types.Struct); ok && structure != nil {
		for index := 0; index < structure.NumFields(); index++ {
			field := structure.Field(index)
			if field != nil {
				inspectType(field.Type())
			}
		}
	}
	for _, declaration := range factories {
		signature := providerContractSignature(pass, declaration)
		if signature == nil || signature.Params() == nil {
			continue
		}
		for index := 0; index < signature.Params().Len(); index++ {
			parameter := signature.Params().At(index)
			if parameter != nil {
				inspectType(parameter.Type())
			}
		}
	}

	if hasLibraryDependency && len(forbidden) == 0 {
		return
	}
	var reasons []string
	if !hasLibraryDependency {
		reasons = append(reasons, "has no DigiTFactory EventStoreRepository, AnemicModelRepository or EventBus dependency")
	}
	if len(forbidden) > 0 {
		reasons = append(reasons, "uses forbidden dependency type(s) "+strings.Join(forbidden, ", "))
	}
	pass.Reportf(
		target.typeName.Pos(),
		"QG-109 legacy provider dependency contract: AggregateProvider %s",
		strings.Join(reasons, "; "),
	)
}

func providerContractNamedDependencies(typ types.Type) []*types.Named {
	var namedTypes []*types.Named
	var walk func(types.Type)
	walk = func(typ types.Type) {
		if typ == nil {
			return
		}
		typ = types.Unalias(typ)
		switch typ := typ.(type) {
		case *types.Pointer:
			if typ != nil {
				walk(typ.Elem())
			}
		case *types.Slice:
			if typ != nil {
				walk(typ.Elem())
			}
		case *types.Array:
			if typ != nil {
				walk(typ.Elem())
			}
		case *types.Map:
			if typ != nil {
				walk(typ.Key())
				walk(typ.Elem())
			}
		case *types.Chan:
			if typ != nil {
				walk(typ.Elem())
			}
		case *types.Named:
			if typ != nil {
				namedTypes = append(namedTypes, typ)
			}
		}
	}
	walk(typ)
	return namedTypes
}

func providerContractIsLibraryPackage(path string) bool {
	return path == providerContractLibraryPrefix || strings.HasPrefix(path, providerContractLibraryPrefix+"/")
}

func providerContractCheckNotifier(pass *analysis.Pass, target *providerContractTarget, methods, factories []*ast.FuncDecl) {
	if pass == nil || target == nil || target.typeName == nil || target.named == nil {
		return
	}
	hasAggregate := false

	inspectType := func(typ types.Type) {
		for _, named := range providerContractNamedDependencies(typ) {
			if named.Obj() != nil && strings.HasSuffix(named.Obj().Name(), "Aggregate") {
				hasAggregate = true
			}
		}
	}
	if structure, ok := target.named.Underlying().(*types.Struct); ok && structure != nil {
		for index := 0; index < structure.NumFields(); index++ {
			field := structure.Field(index)
			if field != nil {
				inspectType(field.Type())
			}
		}
	}
	inspectParameters := func(declarations []*ast.FuncDecl) {
		for _, declaration := range declarations {
			signature := providerContractSignature(pass, declaration)
			if signature == nil || signature.Params() == nil {
				continue
			}
			for index := 0; index < signature.Params().Len(); index++ {
				parameter := signature.Params().At(index)
				if parameter != nil {
					inspectType(parameter.Type())
				}
			}
		}
	}
	inspectParameters(methods)
	inspectParameters(factories)

	hasPublicationProxy := false
	for _, declaration := range methods {
		providerContractWalkIdentifiers(declaration, func(name string) {
			for _, keyword := range providerContractPublicationKeywords {
				if strings.Contains(name, keyword) {
					hasPublicationProxy = true
				}
			}
		})
	}
	if hasAggregate && hasPublicationProxy {
		return
	}
	var missing []string
	if !hasAggregate {
		missing = append(missing, "must wrap a type whose name ends Aggregate as a field or parameter")
	}
	if !hasPublicationProxy {
		missing = append(missing, "must reference Bus, Publish, OnResult, Observer, Subscribe or Notify in its methods")
	}
	pass.Reportf(
		target.typeName.Pos(),
		"QG-103 legacy notifier contract: Notifier %s",
		strings.Join(missing, " and "),
	)
}

func providerContractCheckBusAdapter(pass *analysis.Pass, target *providerContractTarget, methods []*ast.FuncDecl) {
	if pass == nil || target == nil || target.typeName == nil {
		return
	}
	persistenceIdentifier := ""
	hasPublish := false
	for _, declaration := range methods {
		providerContractWalkIdentifiers(declaration, func(name string) {
			if persistenceIdentifier == "" {
				if _, ok := providerContractPersistenceIdentifiers[name]; ok {
					persistenceIdentifier = name
				}
			}
			if name == "Publish" || name == "PublishAsync" {
				hasPublish = true
			}
		})
	}
	if persistenceIdentifier != "" {
		pass.Reportf(
			target.typeName.Pos(),
			"QG-104 legacy bus adapter: BusAdapter must only publish; method identifier %q persists events",
			persistenceIdentifier,
		)
	}
	if !hasPublish {
		pass.Reportf(
			target.typeName.Pos(),
			"QG-104 legacy bus adapter: BusAdapter must publish via Publish or PublishAsync",
		)
	}
}

func providerContractCheckRetrievalCalls(pass *analysis.Pass, production map[*token.File]bool) {
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return
	}
	if !providerContractRetrievalPackage(pass, production) {
		return
	}
	for _, file := range pass.Files {
		if !providerContractFileIsProduction(pass, production, file) {
			continue
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function == nil || function.Body == nil {
				continue
			}
			ast.Inspect(function.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok || call == nil {
					return true
				}
				name, isTarget := providerContractRetrievalCall(call, pass.TypesInfo)
				if !isTarget {
					return true
				}
				pass.Reportf(
					call.Pos(),
					"QG-110 legacy provider retrieval: direct call to %s is outside the synchronous AggregateExecutor main path",
					name,
				)
				return true
			})
		}
	}
}

func providerContractRetrievalPackage(pass *analysis.Pass, production map[*token.File]bool) bool {
	if pass == nil || pass.Pkg == nil {
		return false
	}
	for _, segment := range strings.Split(pass.Pkg.Path(), "/") {
		if _, ok := providerContractScopedPathSegments[segment]; ok {
			return true
		}
	}
	scope := pass.Pkg.Scope()
	if scope == nil {
		return false
	}
	for _, name := range scope.Names() {
		if !strings.HasSuffix(name, providerContractRetrievalNameSuffix) {
			continue
		}
		typeName, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.Pkg() != pass.Pkg {
			continue
		}
		if providerContractInProduction(pass, production, typeName.Pos()) {
			return true
		}
	}
	return false
}

func providerContractRetrievalCall(call *ast.CallExpr, info *types.Info) (string, bool) {
	if call == nil || call.Fun == nil || info == nil {
		return "", false
	}
	function := providerContractUnparen(call.Fun)
	for {
		switch node := function.(type) {
		case *ast.IndexExpr:
			if node == nil {
				return "", false
			}
			function = providerContractUnparen(node.X)
		case *ast.IndexListExpr:
			if node == nil {
				return "", false
			}
			function = providerContractUnparen(node.X)
		default:
			goto resolved
		}
	}

resolved:
	selector, ok := function.(*ast.SelectorExpr)
	if !ok || selector == nil || selector.Sel == nil {
		return "", false
	}
	selection := info.Selections[selector]
	if selection == nil || (selection.Kind() != types.MethodVal && selection.Kind() != types.MethodExpr) {
		return "", false
	}
	method, ok := selection.Obj().(*types.Func)
	if !ok || method == nil {
		return "", false
	}
	name := method.Name()
	if _, ok := providerContractRetrievalMethodNames[name]; !ok {
		return "", false
	}
	return name, true
}

func providerContractUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok || parenthesized == nil {
			return expression
		}
		expression = parenthesized.X
	}
}
