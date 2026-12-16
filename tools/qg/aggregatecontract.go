package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	aggregateContractTacticalPatternsPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	aggregateContractResultPackagePath           = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	aggregateContractLibraryPrefix               = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
)

// AggregateContractAnalyzer checks the Go naming/factory/method-return
// adaptation of QG-005 and QG-007.
var AggregateContractAnalyzer = &analysis.Analyzer{
	Name:             "aggregatecontract",
	Doc:              "QG-005/QG-007 Go-adapted subset: in consumer packages that declare a local concrete type implementing the exact seedworks/tacticalpatterns.AnemicModel interface (value or pointer), concrete local struct types named Aggregate or ending Aggregate must keep fields private, have an exported package-level factory New+TypeName returning T or *T, and expose only exported methods returning exactly *result.AggregateResult or result.AggregateResult from the exact seedworks/result package except GetValueObjects; package-level functions and non-exported methods are not methods for this rule; Go has no IAggregate interface and no static constructor, so this is a naming/factory/method-return adaptation, not full parity with .NET QG-005/QG-007; generated and _test.go files and DigiTFactory framework packages are skipped",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              aggregateContractRun,
}

func aggregateContractRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	pkg := pass.Pkg
	if pkg.Scope() == nil || aggregateContractIsFrameworkPackage(pkg.Path()) {
		return nil, nil
	}

	anemicModel := aggregateContractAnemicModel(pkg)
	if anemicModel == nil {
		return nil, nil
	}
	productionFiles := aggregateContractProductionFiles(pass)
	if !aggregateContractHasDomainModel(pkg, pass, productionFiles, anemicModel) {
		return nil, nil
	}
	resultType := aggregateContractResultType(pkg)

	for _, name := range pkg.Scope().Names() {
		typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		if !aggregateContractInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}
		if !aggregateContractTargetName(typeName.Name()) {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		structure, ok := named.Underlying().(*types.Struct)
		if !ok || structure == nil {
			continue
		}
		aggregateContractCheckAggregate(pass, productionFiles, typeName, named, structure, resultType)
	}
	return nil, nil
}

func aggregateContractCheckAggregate(pass *analysis.Pass, productionFiles map[*token.File]bool, typeName *types.TypeName, named *types.Named, structure *types.Struct, resultType types.Type) {
	if typeName == nil || named == nil || structure == nil {
		return
	}

	for index := 0; index < structure.NumFields(); index++ {
		field := structure.Field(index)
		if field == nil || !field.Exported() {
			continue
		}
		position := field.Pos()
		if !position.IsValid() {
			position = typeName.Pos()
		}
		pass.Reportf(
			position,
			"QG-005 Go subset: aggregate type %s exposes exported field %s; construction must stay private behind the aggregate factory",
			typeName.Name(),
			field.Name(),
		)
	}

	factoryName := "New" + typeName.Name()
	if !aggregateContractHasFactory(pass, productionFiles, named, factoryName) {
		pass.Reportf(
			typeName.Pos(),
			"QG-005 Go subset: aggregate type %s requires an exported package-level factory %s returning %s or *%s",
			typeName.Name(),
			factoryName,
			typeName.Name(),
			typeName.Name(),
		)
	}

	for index := 0; index < named.NumMethods(); index++ {
		method := named.Method(index)
		if method == nil || !method.Exported() || method.Name() == "GetValueObjects" {
			continue
		}
		if !aggregateContractInProduction(pass, productionFiles, method.Pos()) {
			continue
		}
		signature, ok := method.Type().(*types.Signature)
		if ok && signature != nil && aggregateContractHasAllowedResult(signature.Results(), resultType) {
			continue
		}
		position := method.Pos()
		if !position.IsValid() {
			position = typeName.Pos()
		}
		pass.Reportf(
			position,
			"QG-007 Go subset: aggregate type %s has exported method %s that must return exactly *result.AggregateResult or result.AggregateResult from the exact seedworks/result package",
			typeName.Name(),
			method.Name(),
		)
	}
}

func aggregateContractHasAllowedResult(results *types.Tuple, exact types.Type) bool {
	if results == nil || results.Len() != 1 || exact == nil {
		return false
	}
	resultType := results.At(0).Type()
	if resultType == nil {
		return false
	}
	exact = types.Unalias(exact)
	if types.Identical(types.Unalias(resultType), exact) {
		return true
	}
	pointer, ok := types.Unalias(resultType).(*types.Pointer)
	return ok && pointer != nil && types.Identical(types.Unalias(pointer.Elem()), exact)
}

func aggregateContractHasFactory(pass *analysis.Pass, productionFiles map[*token.File]bool, target *types.Named, name string) bool {
	if pass == nil || pass.Pkg == nil || target == nil || name == "" {
		return false
	}
	function, ok := pass.Pkg.Scope().Lookup(name).(*types.Func)
	if !ok || function == nil || function.Pkg() != pass.Pkg || !function.Exported() {
		return false
	}
	if !aggregateContractInProduction(pass, productionFiles, function.Pos()) {
		return false
	}
	signature, ok := function.Type().(*types.Signature)
	if !ok || signature == nil || signature.Recv() != nil {
		return false
	}
	results := signature.Results()
	if results == nil || results.Len() != 1 || results.At(0).Type() == nil {
		return false
	}
	return aggregateContractIsTargetResult(results.At(0).Type(), target)
}

func aggregateContractIsTargetResult(result types.Type, target *types.Named) bool {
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

func aggregateContractHasDomainModel(pkg *types.Package, pass *analysis.Pass, productionFiles map[*token.File]bool, anemicModel *types.Interface) bool {
	if pkg == nil || pkg.Scope() == nil || anemicModel == nil {
		return false
	}
	for _, name := range pkg.Scope().Names() {
		typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		if !aggregateContractInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		if _, isInterface := named.Underlying().(*types.Interface); isInterface {
			continue
		}
		if aggregateContractImplements(named, anemicModel) || aggregateContractImplements(types.NewPointer(named), anemicModel) {
			return true
		}
	}
	return false
}

func aggregateContractAnemicModel(pkg *types.Package) *types.Interface {
	if pkg == nil {
		return nil
	}
	tacticalPatterns := findImportedPackage(pkg, aggregateContractTacticalPatternsPackagePath, make(map[string]bool))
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

func aggregateContractResultType(pkg *types.Package) types.Type {
	if pkg == nil {
		return nil
	}
	resultPackage := findImportedPackage(pkg, aggregateContractResultPackagePath, make(map[string]bool))
	if resultPackage == nil || resultPackage.Scope() == nil {
		return nil
	}
	typeName, ok := resultPackage.Scope().Lookup("AggregateResult").(*types.TypeName)
	if !ok || typeName == nil {
		return nil
	}
	return types.Unalias(typeName.Type())
}

func aggregateContractTargetName(name string) bool {
	return name == "Aggregate" || strings.HasSuffix(name, "Aggregate")
}

func aggregateContractIsFrameworkPackage(path string) bool {
	return path == aggregateContractLibraryPrefix || strings.HasPrefix(path, aggregateContractLibraryPrefix+"/")
}

func aggregateContractProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func aggregateContractInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}

func aggregateContractImplements(typ types.Type, iface *types.Interface) (ok bool) {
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
