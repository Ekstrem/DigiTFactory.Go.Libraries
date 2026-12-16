package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	commandCorrelationUUIDPackagePath = "github.com/google/uuid"
	commandCorrelationLibraryPrefix   = "github.com/Ekstrem/DigiTFactory.Go.Libraries"
)

// CommandCorrelationAnalyzer checks the command-carries-token subset of QG-207.
var CommandCorrelationAnalyzer = &analysis.Analyzer{
	Name:             "commandcorrelation",
	Doc:              "QG-207 static subset: in consumer production packages, local concrete struct types whose names end Command are targets; aliases, interfaces and non-struct types are not targets. Each target must carry a correlation token as an exported field named exactly CorrelationToken with type exactly github.com/google/uuid.UUID, or as a method named exactly CorrelationToken returning exactly that uuid.UUID (one result, value or pointer receiver). Targets without either, including commands in packages that do not import uuid and commands whose CorrelationToken field has the wrong type or a lookalike uuid.UUID type, are reported at the type. This checks only the command-carries-correlationToken part of QG-207; actual GetByCorrelationToken deduplication behavior remains a runtime test, and handler body dedup calls are not checked statically. generated files, _test.go files and DigiTFactory framework packages are excluded; this is not full QG-207 validation.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              commandCorrelationRun,
}

func commandCorrelationRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	pkg := pass.Pkg
	if pkg.Scope() == nil || commandCorrelationIsFrameworkPackage(pkg.Path()) {
		return nil, nil
	}
	productionFiles := commandCorrelationProductionFiles(pass)
	uuidType := commandCorrelationUUIDType(pkg)

	for _, name := range pkg.Scope().Names() {
		typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() || !strings.HasSuffix(typeName.Name(), "Command") {
			continue
		}
		if !commandCorrelationInProduction(pass, productionFiles, typeName.Pos()) {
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
		if commandCorrelationHasToken(pass, productionFiles, named, structure, uuidType) {
			continue
		}
		pass.Reportf(
			typeName.Pos(),
			"QG-207 static subset: command type %s must carry the correlation token as exported field CorrelationToken of exact github.com/google/uuid.UUID or as method CorrelationToken() returning that exact uuid.UUID; GetByCorrelationToken dedup behavior remains runtime-tested and handler body dedup calls are not checked",
			typeName.Name(),
		)
	}
	return nil, nil
}

func commandCorrelationIsFrameworkPackage(path string) bool {
	return path == commandCorrelationLibraryPrefix || strings.HasPrefix(path, commandCorrelationLibraryPrefix+"/")
}

func commandCorrelationProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func commandCorrelationInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}

func commandCorrelationUUIDType(pkg *types.Package) types.Type {
	if pkg == nil {
		return nil
	}
	uuidPackage := findImportedPackage(pkg, commandCorrelationUUIDPackagePath, make(map[string]bool))
	if uuidPackage == nil || uuidPackage.Scope() == nil {
		return nil
	}
	typeName, ok := uuidPackage.Scope().Lookup("UUID").(*types.TypeName)
	if !ok || typeName == nil {
		return nil
	}
	return types.Unalias(typeName.Type())
}

func commandCorrelationIsExactUUID(candidate, exact types.Type) bool {
	if candidate == nil || exact == nil {
		return false
	}
	return types.Identical(types.Unalias(candidate), exact)
}

func commandCorrelationHasToken(pass *analysis.Pass, productionFiles map[*token.File]bool, named *types.Named, structure *types.Struct, uuidType types.Type) bool {
	if structure == nil {
		return false
	}
	for index := 0; index < structure.NumFields(); index++ {
		field := structure.Field(index)
		if field == nil || !field.Exported() || field.Name() != "CorrelationToken" {
			continue
		}
		if commandCorrelationIsExactUUID(field.Type(), uuidType) {
			return true
		}
	}
	if named == nil {
		return false
	}
	for index := 0; index < named.NumMethods(); index++ {
		method := named.Method(index)
		if method == nil || method.Name() != "CorrelationToken" {
			continue
		}
		if !commandCorrelationInProduction(pass, productionFiles, method.Pos()) {
			continue
		}
		signature, ok := method.Type().(*types.Signature)
		if !ok || signature == nil {
			continue
		}
		results := signature.Results()
		if results == nil || results.Len() != 1 {
			continue
		}
		if commandCorrelationIsExactUUID(results.At(0).Type(), uuidType) {
			return true
		}
	}
	return false
}
