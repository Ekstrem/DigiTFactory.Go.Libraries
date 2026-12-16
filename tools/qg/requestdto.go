package qg

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	requestDTOAnemicModelPackagePath = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	requestDTOLibraryPrefix          = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
	requestDTORule                   = "QG-206 subset"
)

// RequestDTOAnalyzer checks the structural flat-request subset of QG-206.
var RequestDTOAnalyzer = &analysis.Analyzer{
	Name:             "requestdto",
	Doc:              "QG-206 partial Go adaptation (structural flat-request subset only): consumer concrete local struct types whose names end Command or Query are reported when the type itself implements exact seedworks/tacticalpatterns.AnemicModel with a value or pointer receiver, or when any direct field type (after unwrapping pointers, slices, maps, arrays and type aliases) is a named type that implements exact AnemicModel or belongs to a domain package. A package is treated as a domain package if its import path contains a case-sensitive domain segment or if it declares a concrete type implementing exact AnemicModel. Standard-library types, google/uuid and primitive fields are not reported. Go ValueObject=any provides no IValueObject marker, so the .NET IValueObject marker check cannot be mapped and this is not full QG-206 validation. Generated files, _test.go files and DigiTFactory framework packages are excluded.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              requestDTORun,
}

func requestDTORun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	if pass.Pkg.Scope() == nil || requestDTOIsFrameworkPackage(pass.Pkg.Path()) {
		return nil, nil
	}

	anemicModel := requestDTOAnemicModel(pass)
	productionFiles := requestDTOProductionFiles(pass)
	domainPackages := make(map[*types.Package]bool)

	for _, name := range pass.Pkg.Scope().Names() {
		typeName, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		if !strings.HasSuffix(typeName.Name(), "Command") && !strings.HasSuffix(typeName.Name(), "Query") {
			continue
		}
		if !requestDTOInProduction(pass, productionFiles, typeName.Pos()) {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		structure, isStruct := named.Underlying().(*types.Struct)
		if !isStruct || structure == nil {
			continue
		}

		if anemicModel != nil &&
			(types.Implements(named, anemicModel) || types.Implements(types.NewPointer(named), anemicModel)) {
			pass.Reportf(
				typeName.Pos(),
				"%s: request DTO type %s implements exact %s.AnemicModel; Command/Query DTOs must expose only flat primitive data, not domain models",
				requestDTORule,
				typeName.Name(),
				requestDTOAnemicModelPackagePath,
			)
			continue
		}

		for index := 0; index < structure.NumFields(); index++ {
			field := structure.Field(index)
			if field == nil {
				continue
			}
			fieldType, reason, bad := requestDTOFieldViolation(field.Type(), anemicModel, domainPackages)
			if !bad {
				continue
			}
			position := field.Pos()
			if !position.IsValid() {
				position = typeName.Pos()
			}
			pass.Reportf(
				position,
				"%s: request DTO %s field %s has type %s %s; Command/Query DTOs must expose only flat primitive data",
				requestDTORule,
				typeName.Name(),
				field.Name(),
				fieldType,
				reason,
			)
		}
	}
	return nil, nil
}

func requestDTOIsFrameworkPackage(path string) bool {
	return path == requestDTOLibraryPrefix || strings.HasPrefix(path, requestDTOLibraryPrefix+"/")
}

func requestDTOAnemicModel(pass *analysis.Pass) *types.Interface {
	if pass == nil || pass.Pkg == nil {
		return nil
	}
	tacticalPatterns := findImportedPackage(pass.Pkg, requestDTOAnemicModelPackagePath, make(map[string]bool))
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

func requestDTOProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func requestDTOInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}

func requestDTOFieldViolation(
	fieldType types.Type,
	anemicModel *types.Interface,
	domainPackages map[*types.Package]bool,
) (typeName string, reason string, violation bool) {
	if fieldType == nil {
		return "", "", false
	}
	fieldType = types.Unalias(fieldType)
	switch unwrapped := fieldType.(type) {
	case *types.Pointer:
		return requestDTOFieldViolation(unwrapped.Elem(), anemicModel, domainPackages)
	case *types.Slice:
		return requestDTOFieldViolation(unwrapped.Elem(), anemicModel, domainPackages)
	case *types.Array:
		return requestDTOFieldViolation(unwrapped.Elem(), anemicModel, domainPackages)
	case *types.Map:
		if keyName, keyReason, bad := requestDTOFieldViolation(unwrapped.Key(), anemicModel, domainPackages); bad {
			return keyName, keyReason, true
		}
		return requestDTOFieldViolation(unwrapped.Elem(), anemicModel, domainPackages)
	case *types.Named:
		if unwrapped == nil || unwrapped.Obj() == nil {
			return "", "", false
		}
		printed := unwrapped.String()
		if anemicModel != nil &&
			(types.Implements(unwrapped, anemicModel) || types.Implements(types.NewPointer(unwrapped), anemicModel)) {
			return printed, fmt.Sprintf(
				"implements exact %s.AnemicModel",
				requestDTOAnemicModelPackagePath,
			), true
		}
		pkg := unwrapped.Obj().Pkg()
		if pkg == nil {
			return "", "", false
		}
		if requestDTOPackageIsDomain(pkg, anemicModel, domainPackages) {
			return printed, fmt.Sprintf("belongs to domain package %q", pkg.Path()), true
		}
		return "", "", false
	default:
		return "", "", false
	}
}

func requestDTOPackageIsDomain(
	pkg *types.Package,
	anemicModel *types.Interface,
	domainPackages map[*types.Package]bool,
) bool {
	if pkg == nil {
		return false
	}
	if domain, ok := domainPackages[pkg]; ok {
		return domain
	}
	if requestDTOPathHasDomainSegment(pkg.Path()) {
		domainPackages[pkg] = true
		return true
	}
	if anemicModel == nil || pkg.Scope() == nil {
		domainPackages[pkg] = false
		return false
	}
	for _, name := range pkg.Scope().Names() {
		typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() {
			continue
		}
		named, ok := types.Unalias(typeName.Type()).(*types.Named)
		if !ok || named == nil {
			continue
		}
		if _, isInterface := named.Underlying().(*types.Interface); isInterface {
			continue
		}
		if types.Implements(named, anemicModel) || types.Implements(types.NewPointer(named), anemicModel) {
			domainPackages[pkg] = true
			return true
		}
	}
	domainPackages[pkg] = false
	return false
}

func requestDTOPathHasDomainSegment(path string) bool {
	if path == "" {
		return false
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "domain" {
			return true
		}
	}
	return false
}
