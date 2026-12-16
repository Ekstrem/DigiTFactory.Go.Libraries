package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const actorFromAuthLibraryPrefix = "github.com/Ekstrem/DigiTFactory.Go.Libraries"

// ActorFromAuthAnalyzer checks the exact-name static subset of QG-209.
var ActorFromAuthAnalyzer = &analysis.Analyzer{
	Name:             "actorfromauth",
	Doc:              "QG-209 Go subset: in consumer production packages, local concrete struct types whose names end Command are targets; aliases, interfaces and non-struct types are not targets. A target is reported when it declares an exported field or method named exactly ClientId (methods with value or pointer receiver), or when a direct struct field's JSON tag has the exact lowercase name clientId (for example json:\"clientId\" or comma options such as json:\"clientId,omitempty\"); actor identity must come from verified auth context, not request or command body. This is a static anti-pattern subset based on exact names only: fields or methods like ClientIdentifier, ClientID or ActorID are not matched, an unexported field named clientId is not matched unless its JSON tag is clientId, and it does not prove authorization. Even when authorization is not selected it is still valid and preferable to avoid a client-supplied owner; generated files, _test.go files and DigiTFactory framework packages are excluded; this is not full QG-209 validation.",
	URL:              qualityGateURL,
	RunDespiteErrors: true,
	Run:              actorFromAuthRun,
}

func actorFromAuthRun(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, nil
		}
	}()
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	pkg := pass.Pkg
	if pkg.Scope() == nil || actorFromAuthIsFrameworkPackage(pkg.Path()) {
		return nil, nil
	}
	productionFiles := actorFromAuthProductionFiles(pass)

	for _, name := range pkg.Scope().Names() {
		typeName, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName == nil || typeName.IsAlias() || !strings.HasSuffix(typeName.Name(), "Command") {
			continue
		}
		if !actorFromAuthInProduction(pass, productionFiles, typeName.Pos()) {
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
		actorFromAuthCheckFields(pass, typeName, structure)
		actorFromAuthCheckMethods(pass, productionFiles, typeName, named)
	}
	return nil, nil
}

func actorFromAuthIsFrameworkPackage(path string) bool {
	return path == actorFromAuthLibraryPrefix || strings.HasPrefix(path, actorFromAuthLibraryPrefix+"/")
}

func actorFromAuthProductionFiles(pass *analysis.Pass) map[*token.File]bool {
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

func actorFromAuthInProduction(pass *analysis.Pass, productionFiles map[*token.File]bool, position token.Pos) bool {
	if pass == nil || pass.Fset == nil || !position.IsValid() {
		return false
	}
	tokenFile := pass.Fset.File(position)
	return tokenFile != nil && productionFiles[tokenFile]
}

func actorFromAuthCheckFields(pass *analysis.Pass, typeName *types.TypeName, structure *types.Struct) {
	if pass == nil || typeName == nil || structure == nil {
		return
	}
	for index := 0; index < structure.NumFields(); index++ {
		field := structure.Field(index)
		if field == nil {
			continue
		}
		nameViolation := field.Exported() && field.Name() == "ClientId"
		tagViolation := actorFromAuthJSONTagClientID(structure.Tag(index))
		if !nameViolation && !tagViolation {
			continue
		}
		position := field.Pos()
		if !position.IsValid() {
			position = typeName.Pos()
		}
		var description string
		switch {
		case nameViolation && tagViolation:
			description = "declares exported field ClientId whose JSON tag is clientId"
		case nameViolation:
			description = "declares exported field ClientId"
		default:
			description = "field " + field.Name() + " has JSON tag clientId"
		}
		pass.Reportf(
			position,
			"QG-209 Go subset: command type %s %s; actor identity must come from verified auth context, not request or command body",
			typeName.Name(),
			description,
		)
	}
}

func actorFromAuthCheckMethods(pass *analysis.Pass, productionFiles map[*token.File]bool, typeName *types.TypeName, named *types.Named) {
	if pass == nil || typeName == nil || named == nil {
		return
	}
	for index := 0; index < named.NumMethods(); index++ {
		method := named.Method(index)
		if method == nil || method.Name() != "ClientId" {
			continue
		}
		if !actorFromAuthInProduction(pass, productionFiles, method.Pos()) {
			continue
		}
		position := method.Pos()
		if !position.IsValid() {
			position = typeName.Pos()
		}
		pass.Reportf(
			position,
			"QG-209 Go subset: command type %s declares method ClientId; actor identity must come from verified auth context, not request or command body",
			typeName.Name(),
		)
	}
}

func actorFromAuthJSONTagClientID(tag string) bool {
	if tag == "" {
		return false
	}
	value, ok := reflect.StructTag(tag).Lookup("json")
	if !ok {
		return false
	}
	if comma := strings.IndexByte(value, ','); comma >= 0 {
		value = value[:comma]
	}
	return value == "clientId"
}
