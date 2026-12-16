package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	specInterfaceInvariantsPackagePath       = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	specInterfaceTacticalPatternsPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	specInterfaceResultPackagePath           = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	specInterfaceLibraryPrefix               = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
)

// SpecInterfaceAnalyzer checks the name-based Go subset of QG-016.
var SpecInterfaceAnalyzer = &analysis.Analyzer{
	Name:             "specinterface",
	Doc:              "QG-016 Go-adapted name-based subset: in consumer packages, concrete local types whose names end in Validator or Assertion must implement with a value or pointer receiver one of the exact seedworks/invariants BusinessOperationSpecification, BusinessOperationAssertion, BusinessOperationValidatorSpec or seedworks/tacticalpatterns BusinessOperationValidator interfaces; in packages declaring a concrete exact tacticalpatterns.AnemicModel implementer, the same applies to names ending Rule, Spec or Specification; interfaces themselves are not targets, lookalike packages do not satisfy exact identities, and imperative ad-hoc validation detection is not claimed; generated and _test.go files and DigiTFactory framework packages are skipped",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              specInterfaceRun,
}

func specInterfaceRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	pkg := pass.Pkg
	if pkg.Scope() == nil || specInterfaceIsFrameworkPackage(pkg.Path()) {
		return nil, nil
	}

	targetInterfaces := specInterfaceTargetInterfaces(pkg)
	productionFiles := specInterfaceProductionFiles(pass)
	domainPackage := specInterfaceHasDomainModel(pass, productionFiles, pkg)

	for _, name := range pkg.Scope().Names() {
		typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		if !specInterfaceInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}
		if !specInterfaceTargetName(typeName.Name(), domainPackage) {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		if _, isInterface := named.Underlying().(*types.Interface); isInterface {
			continue
		}
		if specInterfaceImplementsAny(named, targetInterfaces) {
			continue
		}
		pass.Reportf(
			typeName.Pos(),
			"QG-016 Go subset: concrete type %s does not implement (value or pointer) any exact invariants.BusinessOperationSpecification, invariants.BusinessOperationAssertion, invariants.BusinessOperationValidatorSpec, or tacticalpatterns.BusinessOperationValidator interface",
			typeName.Name(),
		)
	}
	return nil, nil
}

func specInterfaceTargetInterfaces(pkg *types.Package) []*types.Interface {
	if pkg == nil {
		return nil
	}
	var targets []*types.Interface
	foundSpecification := false
	if invariantsPackage := findImportedPackage(pkg, specInterfaceInvariantsPackagePath, make(map[string]bool)); invariantsPackage != nil {
		for _, name := range []string{"BusinessOperationSpecification", "BusinessOperationAssertion", "BusinessOperationValidatorSpec"} {
			if iface := specInterfaceExactInterface(invariantsPackage, name); iface != nil {
				targets = append(targets, iface)
				foundSpecification = true
			}
		}
	}
	if !foundSpecification {
		if resultPackage := findImportedPackage(pkg, specInterfaceResultPackagePath, make(map[string]bool)); resultPackage != nil {
			if fallback := specInterfaceFallbackSpecification(resultPackage); fallback != nil {
				targets = append(targets, fallback)
			}
		}
	}
	if tacticalPackage := findImportedPackage(pkg, specInterfaceTacticalPatternsPackagePath, make(map[string]bool)); tacticalPackage != nil {
		if iface := specInterfaceExactInterface(tacticalPackage, "BusinessOperationValidator"); iface != nil {
			targets = append(targets, iface)
		}
	}
	return targets
}

func specInterfaceFallbackSpecification(resultPackage *types.Package) *types.Interface {
	if resultPackage == nil || resultPackage.Scope() == nil {
		return nil
	}
	operationData, dataOK := resultPackage.Scope().Lookup("OperationData").(*types.TypeName)
	domainResult, resultOK := resultPackage.Scope().Lookup("DomainOperationResult").(*types.TypeName)
	if !dataOK || operationData == nil || !resultOK || domainResult == nil {
		return nil
	}

	isSatisfiedBy := types.NewFunc(token.NoPos, nil, "IsSatisfiedBy", types.NewSignatureType(
		nil,
		nil,
		nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "data", types.NewPointer(operationData.Type()))),
		types.NewTuple(types.NewVar(token.NoPos, nil, "", types.Typ[types.Bool])),
		false,
	))
	reason := types.NewFunc(token.NoPos, nil, "Reason", types.NewSignatureType(
		nil,
		nil,
		nil,
		nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "", types.Typ[types.String])),
		false,
	))
	domainResultMethod := types.NewFunc(token.NoPos, nil, "DomainResult", types.NewSignatureType(
		nil,
		nil,
		nil,
		nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "", domainResult.Type())),
		false,
	))

	return types.NewInterfaceType([]*types.Func{isSatisfiedBy, reason, domainResultMethod}, nil).Complete()
}

func specInterfaceExactInterface(pkg *types.Package, name string) *types.Interface {
	if pkg == nil || pkg.Scope() == nil || name == "" {
		return nil
	}
	typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
	if !ok || typeName == nil {
		return nil
	}
	iface, ok := types.Unalias(typeName.Type()).Underlying().(*types.Interface)
	if !ok || iface == nil {
		return nil
	}
	return iface.Complete()
}

func specInterfaceHasDomainModel(pass *analysis.Pass, productionFiles map[*token.File]bool, pkg *types.Package) bool {
	if pass == nil || pkg == nil || pkg.Scope() == nil {
		return false
	}
	tacticalPackage := findImportedPackage(pkg, specInterfaceTacticalPatternsPackagePath, make(map[string]bool))
	anemicModel := specInterfaceExactInterface(tacticalPackage, "AnemicModel")
	if anemicModel == nil {
		return false
	}
	for _, name := range pkg.Scope().Names() {
		typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		if !specInterfaceInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		if _, isInterface := named.Underlying().(*types.Interface); isInterface {
			continue
		}
		if specInterfaceImplements(named, anemicModel) || specInterfaceImplements(types.NewPointer(named), anemicModel) {
			return true
		}
	}
	return false
}

func specInterfaceTargetName(name string, domainPackage bool) bool {
	if strings.HasSuffix(name, "Validator") || strings.HasSuffix(name, "Assertion") {
		return true
	}
	if !domainPackage {
		return false
	}
	return strings.HasSuffix(name, "Rule") || strings.HasSuffix(name, "Spec") || strings.HasSuffix(name, "Specification")
}

func specInterfaceImplementsAny(named *types.Named, targets []*types.Interface) bool {
	if named == nil {
		return false
	}
	pointer := types.NewPointer(named)
	for _, target := range targets {
		if target == nil {
			continue
		}
		if specInterfaceImplements(named, target) || specInterfaceImplements(pointer, target) {
			return true
		}
	}
	return false
}

func specInterfaceImplements(typ types.Type, iface *types.Interface) (ok bool) {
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

func specInterfaceIsFrameworkPackage(path string) bool {
	return path == specInterfaceLibraryPrefix || strings.HasPrefix(path, specInterfaceLibraryPrefix+"/")
}

func specInterfaceProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func specInterfaceInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}
