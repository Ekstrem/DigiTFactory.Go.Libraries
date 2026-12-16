package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	anemicFactoryUUIDPackagePath = "github.com/google/uuid"
	anemicFactoryLibraryPrefix   = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
)

// AnemicFactoryAnalyzer checks the Go factory-name/input adaptation of QG-012.
var AnemicFactoryAnalyzer = &analysis.Analyzer{
	Name:             "anemicfactory",
	Doc:              "QG-012 Go-adapted subset: consumer packages declaring a concrete local struct named exactly AnemicModel or DefaultAnemicModel require an exported package-level factory (AnemicModel: NewAnemicModel, NewDefaultAnemicModel, or NewEmptyAnemicModel; DefaultAnemicModel: NewDefaultAnemicModel or NewEmptyAnemicModel) whose first parameter is exactly github.com/google/uuid.UUID and whose result is the type or a pointer to it, optionally followed by error; Go has no static Create method on types, so this is a factory naming/input adaptation, not full parity with .NET QG-012; generated and _test.go files and DigiTFactory framework packages are skipped",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              anemicFactoryRun,
}

func anemicFactoryRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	pkg := pass.Pkg
	if pkg.Scope() == nil || anemicFactoryIsFrameworkPackage(pkg.Path()) {
		return nil, nil
	}

	productionFiles := anemicFactoryProductionFiles(pass)
	uuidType := anemicFactoryUUIDType(pkg)
	errorType := anemicFactoryErrorType()

	for _, name := range pkg.Scope().Names() {
		typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		if !anemicFactoryInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}

		var factoryNames []string
		switch typeName.Name() {
		case "AnemicModel":
			factoryNames = []string{"NewAnemicModel", "NewDefaultAnemicModel", "NewEmptyAnemicModel"}
		case "DefaultAnemicModel":
			factoryNames = []string{"NewDefaultAnemicModel", "NewEmptyAnemicModel"}
		default:
			continue
		}

		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		if _, isStruct := named.Underlying().(*types.Struct); !isStruct {
			continue
		}
		if anemicFactoryHasValidFactory(pass, productionFiles, named, factoryNames, uuidType, errorType) {
			continue
		}
		pass.Reportf(
			typeName.Pos(),
			"QG-012 Go subset: local struct %s requires an exported package-level factory (%s) accepting exactly uuid.UUID as its first parameter and returning %s or *%s, optionally followed by error",
			typeName.Name(),
			strings.Join(factoryNames, ", "),
			typeName.Name(),
			typeName.Name(),
		)
	}
	return nil, nil
}

func anemicFactoryHasValidFactory(pass *analysis.Pass, productionFiles map[*token.File]bool, target *types.Named, names []string, uuidType, errorType types.Type) bool {
	if pass == nil || pass.Pkg == nil || target == nil || uuidType == nil {
		return false
	}
	for _, name := range names {
		function, ok := pass.Pkg.Scope().Lookup(name).(*types.Func)
		if !ok || function == nil || function.Pkg() != pass.Pkg || !function.Exported() {
			continue
		}
		if !anemicFactoryInProduction(pass, productionFiles, function.Pos()) {
			continue
		}
		signature, ok := function.Type().(*types.Signature)
		if !ok || signature == nil || signature.Recv() != nil {
			continue
		}
		if anemicFactorySignatureValid(signature, target, uuidType, errorType) {
			return true
		}
	}
	return false
}

func anemicFactorySignatureValid(signature *types.Signature, target *types.Named, uuidType, errorType types.Type) bool {
	if signature == nil || target == nil || uuidType == nil {
		return false
	}
	parameters := signature.Params()
	if parameters == nil || parameters.Len() < 1 || parameters.At(0).Type() == nil {
		return false
	}
	if !types.Identical(types.Unalias(parameters.At(0).Type()), types.Unalias(uuidType)) {
		return false
	}
	results := signature.Results()
	if results == nil || results.Len() < 1 || results.Len() > 2 || results.At(0).Type() == nil {
		return false
	}
	if !anemicFactoryIsTargetResult(results.At(0).Type(), target) {
		return false
	}
	if results.Len() == 2 {
		if errorType == nil || results.At(1).Type() == nil {
			return false
		}
		if !types.Identical(types.Unalias(results.At(1).Type()), types.Unalias(errorType)) {
			return false
		}
	}
	return true
}

func anemicFactoryIsTargetResult(result types.Type, target *types.Named) bool {
	if result == nil || target == nil {
		return false
	}
	result = types.Unalias(result)
	if types.Identical(result, target) {
		return true
	}
	if pointer, ok := result.(*types.Pointer); ok && pointer != nil {
		result = types.Unalias(pointer.Elem())
		if types.Identical(result, target) {
			return true
		}
	}
	named, ok := result.(*types.Named)
	if !ok || named == nil || target.TypeParams().Len() == 0 || named.Origin() != target {
		return false
	}
	typeArguments := named.TypeArgs()
	if typeArguments == nil || typeArguments.Len() != target.TypeParams().Len() {
		return false
	}
	for index := 0; index < typeArguments.Len(); index++ {
		if _, ok := types.Unalias(typeArguments.At(index)).(*types.TypeParam); !ok {
			return false
		}
	}
	return true
}

func anemicFactoryUUIDType(pkg *types.Package) types.Type {
	if pkg == nil {
		return nil
	}
	uuidPackage := findImportedPackage(pkg, anemicFactoryUUIDPackagePath, make(map[string]bool))
	if uuidPackage == nil || uuidPackage.Scope() == nil {
		return nil
	}
	typeName, ok := uuidPackage.Scope().Lookup("UUID").(*types.TypeName)
	if !ok || typeName == nil {
		return nil
	}
	return types.Unalias(typeName.Type())
}

func anemicFactoryErrorType() types.Type {
	object := types.Universe.Lookup("error")
	if object == nil {
		return nil
	}
	return object.Type()
}

func anemicFactoryIsFrameworkPackage(path string) bool {
	return path == anemicFactoryLibraryPrefix || strings.HasPrefix(path, anemicFactoryLibraryPrefix+"/")
}

func anemicFactoryProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func anemicFactoryInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}
