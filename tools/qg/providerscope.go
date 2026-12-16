package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	providerScopeLibraryPrefix             = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
	providerScopeHandlerSuffix             = "Handler"
	providerScopeProviderSuffix            = "Provider"
	providerScopeAggregateProviderSuffix   = "AggregateProvider"
	providerScopeApplicationSegment        = "application"
	providerScopeCommandsSegment           = "commands"
	providerScopeQueriesSegment            = "queries"
	providerScopeProviderFieldOrParamLabel = "direct struct field or package-level New<TypeName> factory parameter"
)

// ProviderScopeAnalyzer checks the legacy provider-scope subset of QG-210/QG-211.
var ProviderScopeAnalyzer = &analysis.Analyzer{
	Name:             "providerscope",
	Doc:              "QG-210/QG-211 legacy provider-scope Go subset: in consumer production packages (generated files, _test.go files and github.com/Ekstrem/DigiTFactory.Go.Libraries framework packages are skipped), local concrete struct types whose name ends Handler are checked only when declared in production files. Command-handler packages are identified structurally by an exact application or commands import-path segment, except packages with a queries segment (so application/queries query handlers are not command handlers); packages with only a handlers segment are treated as outside command scope to avoid treating query or transport handlers as command handlers. QG-210 requires every Handler in command-handler packages to have a direct struct field or a package-level New<TypeName> factory parameter whose type name ends Provider, and reports at the Handler type when neither exists; this is a legacy injection proxy, not ICommandHandler detection, and Go has no [CommandHandlerNoAggregate] attribute, so the attribute exemption is not expressible and a handler that intentionally needs no aggregate should use a different type name or service. QG-211 reports at Handler types outside command-handler packages that have a direct struct field or New<TypeName> factory parameter whose type name ends AggregateProvider; only the AggregateProvider suffix is checked to avoid false positives from unrelated Provider types such as logger providers, so the original broader Provider suffix is intentionally not applied. Go has no attributes or interfaces equivalent to ICommandHandler/IAggregateProvider, so this is a structural legacy adapter and not full .NET QG-210/QG-211 validation.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              providerScopeRun,
}

func providerScopeRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil || pass.Pkg.Scope() == nil {
		return nil, nil
	}
	if providerScopeIsFrameworkPackage(pass.Pkg.Path()) {
		return nil, nil
	}

	production := providerScopeProductionFiles(pass)
	commandPackage := providerScopeIsCommandPackage(pass.Pkg.Path())
	for _, name := range pass.Pkg.Scope().Names() {
		if !strings.HasSuffix(name, providerScopeHandlerSuffix) {
			continue
		}
		typeName, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() || typeName.Pkg() != pass.Pkg {
			continue
		}
		if !providerScopeInProduction(pass, production, typeName.Pos()) {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil || named.TypeParams().Len() != 0 {
			continue
		}
		structure, ok := named.Underlying().(*types.Struct)
		if !ok || structure == nil {
			continue
		}

		hasProvider, hasAggregateProvider := providerScopeHandlerProviderFlags(pass, production, name, structure)
		if commandPackage {
			if !hasProvider {
				pass.Reportf(
					typeName.Pos(),
					"QG-210 legacy command-handler provider scope: Handler type %s has no direct field or package-level New%s factory parameter whose type name ends Provider; Go has no [CommandHandlerNoAggregate] attribute, so a handler that intentionally needs no aggregate must use a different type name or service",
					name,
					name,
				)
			}
			continue
		}
		if hasAggregateProvider {
			pass.Reportf(
				typeName.Pos(),
				"QG-211 legacy provider scope: Handler type %s injects AggregateProvider via a %s outside a command-handler package; AggregateProvider is restricted to command handlers",
				name,
				providerScopeProviderFieldOrParamLabel,
			)
		}
	}
	return nil, nil
}

func providerScopeProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func providerScopeInProduction(pass *analysis.Pass, production map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && production[tokenFile]
}

func providerScopeFileIsProduction(pass *analysis.Pass, production map[*token.File]bool, file *ast.File) bool {
	if pass == nil || pass.Fset == nil || file == nil {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && production[tokenFile]
}

func providerScopeIsFrameworkPackage(path string) bool {
	return path == providerScopeLibraryPrefix || strings.HasPrefix(path, providerScopeLibraryPrefix+"/")
}

func providerScopeIsCommandPackage(path string) bool {
	hasApplication := false
	hasCommands := false
	for _, segment := range strings.Split(path, "/") {
		switch segment {
		case providerScopeApplicationSegment:
			hasApplication = true
		case providerScopeCommandsSegment:
			hasCommands = true
		case providerScopeQueriesSegment:
			return false
		}
	}
	return hasApplication || hasCommands
}

func providerScopeHandlerProviderFlags(
	pass *analysis.Pass,
	production map[*token.File]bool,
	handlerName string,
	structure *types.Struct,
) (hasProvider, hasAggregateProvider bool) {
	if pass == nil || structure == nil {
		return false, false
	}
	for index := 0; index < structure.NumFields(); index++ {
		field := structure.Field(index)
		if field == nil {
			continue
		}
		providerScopeRecordProviderTypeName(
			providerScopeNamedTypeName(field.Type()),
			&hasProvider,
			&hasAggregateProvider,
		)
	}

	factoryName := "New" + handlerName
	for _, file := range pass.Files {
		if !providerScopeFileIsProduction(pass, production, file) {
			continue
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function == nil || function.Name == nil || function.Recv != nil {
				continue
			}
			if function.Name.Name != factoryName {
				continue
			}
			functionObject, ok := pass.TypesInfo.Defs[function.Name].(*types.Func)
			if !ok || functionObject == nil {
				continue
			}
			signature, ok := functionObject.Type().(*types.Signature)
			if !ok || signature == nil || signature.Recv() != nil || signature.Params() == nil {
				continue
			}
			for index := 0; index < signature.Params().Len(); index++ {
				parameter := signature.Params().At(index)
				if parameter == nil {
					continue
				}
				providerScopeRecordProviderTypeName(
					providerScopeNamedTypeName(parameter.Type()),
					&hasProvider,
					&hasAggregateProvider,
				)
			}
		}
	}
	return hasProvider, hasAggregateProvider
}

func providerScopeRecordProviderTypeName(typeName string, hasProvider, hasAggregateProvider *bool) {
	if typeName == "" || !strings.HasSuffix(typeName, providerScopeProviderSuffix) {
		return
	}
	if hasProvider != nil {
		*hasProvider = true
	}
	if hasAggregateProvider != nil && strings.HasSuffix(typeName, providerScopeAggregateProviderSuffix) {
		*hasAggregateProvider = true
	}
}

func providerScopeNamedTypeName(typ types.Type) string {
	if typ == nil {
		return ""
	}
	for {
		typ = types.Unalias(typ)
		switch current := typ.(type) {
		case *types.Pointer:
			if current == nil {
				return ""
			}
			typ = current.Elem()
		case *types.Named:
			if current == nil || current.Obj() == nil {
				return ""
			}
			return current.Obj().Name()
		default:
			return ""
		}
	}
}
