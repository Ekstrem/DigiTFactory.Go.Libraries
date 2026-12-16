package qg

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const specPureRule = "QG-024 semantic check (" + qualityGateURL + "; not full QG-024 runtime behavior)"

// SpecPureAnalyzer checks the strict zero-field, infrastructure-free subset of QG-024.
var SpecPureAnalyzer = &analysis.Analyzer{
	Name: "specpure",
	Doc:  "QG-024 semantic subset: concrete BusinessOperationSpecification implementations must be zero-field structs without forbidden infrastructure dependencies; this is not full QG-024 validation",
	URL:  qualityGateURL,
	Run:  specPureRun,
}

func specPureRun(pass *analysis.Pass) (any, error) {
	resultPkg := findImportedPackage(pass.Pkg, resultPackagePath, make(map[string]bool))
	if resultPkg == nil {
		return nil, nil
	}

	specification := businessOperationSpecification(pass.Pkg, resultPkg)
	if specification == nil {
		return nil, nil
	}

	productionFiles, _ := productionDomainResults(pass)
	declarations, methods := specPureDeclarations(pass, productionFiles)

	for _, name := range pass.Pkg.Scope().Names() {
		typeName, ok := pass.Pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || typeName.IsAlias() || !productionFiles[pass.Fset.File(typeName.Pos())] {
			continue
		}

		named, ok := typeName.Type().(*types.Named)
		if !ok {
			continue
		}
		if _, ok := named.Underlying().(*types.Interface); ok {
			continue
		}

		implementationType := types.Type(named)
		if !types.Implements(implementationType, specification) {
			implementationType = types.NewPointer(named)
			if !types.Implements(implementationType, specification) {
				continue
			}
		}

		var problems []string
		if problem := specPureZeroFieldProblem(typeName.Name(), named); problem != "" {
			problems = append(problems, problem)
		}

		paths := specPureInfrastructurePaths(declarations[typeName], methods[typeName], pass.TypesInfo)
		if len(paths) != 0 {
			problems = append(problems, fmt.Sprintf("%s has forbidden infrastructure dependencies: %s", typeName.Name(), strings.Join(paths, ", ")))
		}

		if len(problems) != 0 {
			pass.Reportf(typeName.Pos(), "%s: %s", specPureRule, strings.Join(problems, "; "))
		}
	}

	return nil, nil
}

func specPureDeclarations(pass *analysis.Pass, productionFiles map[*token.File]bool) (map[*types.TypeName]*ast.TypeSpec, map[*types.TypeName][]*ast.FuncDecl) {
	declarations := make(map[*types.TypeName]*ast.TypeSpec)
	methods := make(map[*types.TypeName][]*ast.FuncDecl)

	for _, file := range pass.Files {
		if !productionFiles[pass.Fset.File(file.Pos())] {
			continue
		}

		for _, declaration := range file.Decls {
			switch declaration := declaration.(type) {
			case *ast.GenDecl:
				if declaration.Tok != token.TYPE {
					continue
				}
				for _, specification := range declaration.Specs {
					typeSpec, ok := specification.(*ast.TypeSpec)
					if !ok || typeSpec.Name == nil {
						continue
					}
					typeName, ok := pass.TypesInfo.Defs[typeSpec.Name].(*types.TypeName)
					if ok {
						declarations[typeName] = typeSpec
					}
				}
			case *ast.FuncDecl:
				if declaration.Recv == nil || declaration.Name == nil {
					continue
				}
				method, ok := pass.TypesInfo.Defs[declaration.Name].(*types.Func)
				if !ok {
					continue
				}
				signature, ok := method.Type().(*types.Signature)
				if !ok || signature.Recv() == nil {
					continue
				}
				named := specPureReceiverNamed(signature.Recv().Type())
				if named != nil && named.Obj() != nil {
					methods[named.Obj()] = append(methods[named.Obj()], declaration)
				}
			}
		}
	}

	return declarations, methods
}

func specPureReceiverNamed(receiverType types.Type) *types.Named {
	if pointer, ok := receiverType.(*types.Pointer); ok {
		receiverType = pointer.Elem()
	}
	named, _ := receiverType.(*types.Named)
	return named
}

func specPureZeroFieldProblem(name string, named *types.Named) string {
	structure, ok := named.Underlying().(*types.Struct)
	if !ok {
		return fmt.Sprintf("%s must be a zero-field struct; underlying type is %s", name, named.Underlying().String())
	}
	if structure.NumFields() == 0 {
		return ""
	}

	fields := make([]string, 0, structure.NumFields())
	for index := 0; index < structure.NumFields(); index++ {
		fields = append(fields, structure.Field(index).Name())
	}
	return fmt.Sprintf("%s must be a zero-field struct; fields: %s", name, strings.Join(fields, ", "))
}

func specPureInfrastructurePaths(declaration *ast.TypeSpec, methods []*ast.FuncDecl, info *types.Info) []string {
	if info == nil {
		return nil
	}

	found := make(map[string]struct{})
	if declaration != nil {
		specPureScanNode(declaration, info, found)
	}
	for _, method := range methods {
		specPureScanNode(method, info, found)
	}

	paths := make([]string, 0, len(found))
	for path := range found {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func specPureScanNode(node ast.Node, info *types.Info, found map[string]struct{}) {
	seenTypes := make(map[types.Type]bool)
	ast.Inspect(node, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.Ident:
			object := info.Uses[node]
			if object == nil {
				object = info.Defs[node]
			}
			specPureScanObject(object, found, seenTypes)
		case *ast.SelectorExpr:
			if selection := info.Selections[node]; selection != nil {
				specPureScanObject(selection.Obj(), found, seenTypes)
			}
		}
		return true
	})
}

func specPureScanObject(object types.Object, found map[string]struct{}, seenTypes map[types.Type]bool) {
	if object == nil {
		return
	}
	if packageName, ok := object.(*types.PkgName); ok {
		specPureAddInfrastructurePath(packageName.Imported().Path(), found)
	} else if object.Pkg() != nil {
		specPureAddInfrastructurePath(object.Pkg().Path(), found)
	}
	specPureScanType(object.Type(), found, seenTypes)
}

func specPureScanType(typ types.Type, found map[string]struct{}, seen map[types.Type]bool) {
	if typ == nil || seen[typ] {
		return
	}
	seen[typ] = true

	switch typ := typ.(type) {
	case *types.Alias:
		if typ.Obj() != nil && typ.Obj().Pkg() != nil {
			specPureAddInfrastructurePath(typ.Obj().Pkg().Path(), found)
		}
		specPureScanType(types.Unalias(typ), found, seen)
	case *types.Named:
		if typ.Obj() != nil && typ.Obj().Pkg() != nil {
			specPureAddInfrastructurePath(typ.Obj().Pkg().Path(), found)
		}
		for index := 0; index < typ.TypeParams().Len(); index++ {
			specPureScanType(typ.TypeParams().At(index).Constraint(), found, seen)
		}
		specPureScanType(typ.Underlying(), found, seen)
	case *types.Pointer:
		specPureScanType(typ.Elem(), found, seen)
	case *types.Slice:
		specPureScanType(typ.Elem(), found, seen)
	case *types.Array:
		specPureScanType(typ.Elem(), found, seen)
	case *types.Map:
		specPureScanType(typ.Key(), found, seen)
		specPureScanType(typ.Elem(), found, seen)
	case *types.Chan:
		specPureScanType(typ.Elem(), found, seen)
	case *types.Struct:
		for index := 0; index < typ.NumFields(); index++ {
			specPureScanType(typ.Field(index).Type(), found, seen)
		}
	case *types.Interface:
		for index := 0; index < typ.NumMethods(); index++ {
			specPureScanType(typ.Method(index).Type(), found, seen)
		}
		for index := 0; index < typ.NumEmbeddeds(); index++ {
			specPureScanType(typ.EmbeddedType(index), found, seen)
		}
	case *types.Signature:
		if typ.Recv() != nil {
			specPureScanType(typ.Recv().Type(), found, seen)
		}
		specPureScanTuple(typ.Params(), found, seen)
		specPureScanTuple(typ.Results(), found, seen)
		for index := 0; index < typ.TypeParams().Len(); index++ {
			specPureScanType(typ.TypeParams().At(index).Constraint(), found, seen)
		}
	case *types.Tuple:
		specPureScanTuple(typ, found, seen)
	case *types.Union:
		for index := 0; index < typ.Len(); index++ {
			specPureScanType(typ.Term(index).Type(), found, seen)
		}
	case *types.TypeParam:
		specPureScanType(typ.Constraint(), found, seen)
	}
}

func specPureScanTuple(tuple *types.Tuple, found map[string]struct{}, seen map[types.Type]bool) {
	if tuple == nil {
		return
	}
	for index := 0; index < tuple.Len(); index++ {
		specPureScanType(tuple.At(index).Type(), found, seen)
	}
}

func specPureAddInfrastructurePath(path string, found map[string]struct{}) {
	if specPureForbiddenInfrastructure(path) {
		found[path] = struct{}{}
	}
}

func specPureForbiddenInfrastructure(path string) bool {
	path = strings.ToLower(path)
	for _, root := range [...]string{"database/sql", "io", "os", "net"} {
		if path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}

	for _, segment := range strings.Split(path, "/") {
		switch segment {
		case "commandrepository", "queryrepository", "eventbus", "sarama", "redigo",
			"application", "infrastructure", "storage", "domainservices", "api":
			return true
		}
		if strings.HasPrefix(segment, "pgx") || strings.HasPrefix(segment, "mgo.") ||
			strings.Contains(segment, "kafka") || strings.Contains(segment, "mongo") || strings.Contains(segment, "redis") {
			return true
		}
	}
	return false
}
