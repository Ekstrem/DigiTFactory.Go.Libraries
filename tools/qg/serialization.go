package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	serializationJSONPackagePath         = "encoding/json"
	serializationResultPackagePath       = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	serializationEventsPackagePath       = "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	serializationPostgresPackagePath     = "github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres"
	serializationMarshalRule             = "QG-311/QG-309 subset (" + qualityGateURL + "): direct encoding/json.Marshal of changed value objects bypasses the serialization registry; exact changed-VO extraction boundary only, not proof that arbitrary serialization paths use the registry"
	serializationUnmarshalRule           = "QG-311/QG-309 subset (" + qualityGateURL + "): direct encoding/json.Unmarshal of DomainEventEntry.ChangedValueObjectsJSON bypasses the serialization registry; exact changed-VO extraction boundary only, not proof that arbitrary serialization paths use the registry"
	serializationMarshalFunctionName     = "Marshal"
	serializationUnmarshalFunctionName   = "Unmarshal"
	serializationChangedValueObjectsName = "GetChangedValueObjects"
)

// SerializationAnalyzer checks the exact changed-value-object extraction subset
// of QG-311/QG-309. It does not prove that arbitrary serialization paths use the
// serialization registry.
var SerializationAnalyzer = &analysis.Analyzer{
	Name:             "serialization",
	Doc:              "QG-311/QG-309 subset: reject direct encoding/json.Marshal of changed value objects and direct encoding/json.Unmarshal of DomainEventEntry.ChangedValueObjectsJSON; exact changed-VO extraction boundary only, not full serialization-flow validation and provides no direct proof that arbitrary serialization paths use the registry",
	URL:              qualityGateURL,
	Run:              serializationRun,
	RunDespiteErrors: true,
}

type serializationContext struct {
	info                      *types.Info
	packageScope              *types.Scope
	changedValueObjectsMethod *types.Func
	domainEventNamed          *types.Named
	domainEventChangedField   *types.Var
	domainEventChangedIndex   int
	entryNamed                *types.Named
	entryChangedField         *types.Var
	entryChangedIndex         int
	initializers              map[*types.Var]ast.Expr
}

func serializationRun(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil {
		return nil, nil
	}

	context := &serializationContext{
		info:         pass.TypesInfo,
		packageScope: pass.Pkg.Scope(),
		initializers: make(map[*types.Var]ast.Expr),
	}

	if resultPackage := findImportedPackage(pass.Pkg, serializationResultPackagePath, make(map[string]bool)); resultPackage != nil {
		context.changedValueObjectsMethod = serializationOperationDataChangedMethod(resultPackage)
	}
	if eventsPackage := findImportedPackage(pass.Pkg, serializationEventsPackagePath, make(map[string]bool)); eventsPackage != nil {
		context.domainEventNamed, context.domainEventChangedField, context.domainEventChangedIndex =
			serializationStructField(eventsPackage, "DomainEvent", "ChangedValueObjects")
	}
	if postgresPackage := findImportedPackage(pass.Pkg, serializationPostgresPackagePath, make(map[string]bool)); postgresPackage != nil {
		context.entryNamed, context.entryChangedField, context.entryChangedIndex =
			serializationStructField(postgresPackage, "DomainEventEntry", "ChangedValueObjectsJSON")
	}
	if context.changedValueObjectsMethod == nil && context.domainEventChangedField == nil && context.entryChangedField == nil {
		return nil, nil
	}

	for _, file := range pass.Files {
		if !serializationProductionFile(pass, file) {
			continue
		}
		context.serializationIndexInitializers(file)
	}

	for _, file := range pass.Files {
		if !serializationProductionFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || call == nil || len(call.Args) == 0 {
				return true
			}
			if serializationIsJSONFunction(call, pass.TypesInfo, serializationMarshalFunctionName) {
				if context.serializationIsChangedValueObjects(call.Args[0], make(map[*types.Var]bool)) {
					pass.Reportf(call.Pos(), "%s", serializationMarshalRule)
				}
			}
			if serializationIsJSONFunction(call, pass.TypesInfo, serializationUnmarshalFunctionName) {
				if context.serializationIsChangedValueObjectsJSON(call.Args[0], make(map[*types.Var]bool)) {
					pass.Reportf(call.Pos(), "%s", serializationUnmarshalRule)
				}
			}
			return true
		})
	}

	return nil, nil
}

func serializationProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || file == nil || ast.IsGenerated(file) || pass.Fset == nil {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}

func serializationOperationDataChangedMethod(pkg *types.Package) *types.Func {
	if pkg == nil {
		return nil
	}
	typeName, ok := pkg.Scope().Lookup("OperationData").(*types.TypeName)
	if !ok || typeName == nil {
		return nil
	}
	named, ok := types.Unalias(typeName.Type()).(*types.Named)
	if !ok || named == nil {
		return nil
	}
	for index := 0; index < named.NumMethods(); index++ {
		method := named.Method(index)
		if method != nil && method.Name() == serializationChangedValueObjectsName {
			return method.Origin()
		}
	}
	return nil
}

func serializationStructField(pkg *types.Package, typeName, fieldName string) (*types.Named, *types.Var, int) {
	if pkg == nil {
		return nil, nil, -1
	}
	object, ok := pkg.Scope().Lookup(typeName).(*types.TypeName)
	if !ok || object == nil {
		return nil, nil, -1
	}
	named, ok := types.Unalias(object.Type()).(*types.Named)
	if !ok || named == nil {
		return nil, nil, -1
	}
	structure, ok := named.Underlying().(*types.Struct)
	if !ok || structure == nil {
		return nil, nil, -1
	}
	for index := 0; index < structure.NumFields(); index++ {
		field := structure.Field(index)
		if field != nil && field.Name() == fieldName {
			return named, field, index
		}
	}
	return named, nil, -1
}

func (context *serializationContext) serializationIndexInitializers(file *ast.File) {
	if context == nil || file == nil {
		return
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.ValueSpec:
			if node != nil {
				context.serializationRecordInitializers(node.Names, node.Values)
			}
		case *ast.AssignStmt:
			if node == nil || node.Tok != token.DEFINE {
				return true
			}
			names := make([]*ast.Ident, 0, len(node.Lhs))
			for _, expression := range node.Lhs {
				identifier, ok := expression.(*ast.Ident)
				if !ok || identifier == nil {
					return true
				}
				names = append(names, identifier)
			}
			context.serializationRecordInitializers(names, node.Rhs)
		}
		return true
	})
}

func (context *serializationContext) serializationRecordInitializers(names []*ast.Ident, values []ast.Expr) {
	if context == nil || context.info == nil || len(names) == 0 || len(values) == 0 {
		return
	}
	if len(values) != len(names) {
		// A single multi-value expression is not a scalar initializer source.
		return
	}
	for index, name := range names {
		if name == nil {
			continue
		}
		variable, ok := context.info.Defs[name].(*types.Var)
		if !ok || variable == nil || (context.packageScope != nil && variable.Parent() == context.packageScope) {
			continue
		}
		context.initializers[variable] = values[index]
	}
}

func (context *serializationContext) serializationIsChangedValueObjects(expression ast.Expr, seen map[*types.Var]bool) bool {
	if context == nil || context.info == nil || expression == nil {
		return false
	}
	expression = serializationUnparen(expression)
	switch expression := expression.(type) {
	case *ast.Ident:
		return context.serializationResolveLocal(expression, seen, context.serializationIsChangedValueObjects)
	case *ast.CallExpr:
		if context.changedValueObjectsMethod != nil {
			called := serializationCalledFunction(expression, context.info)
			if called != nil && called.Origin() == context.changedValueObjectsMethod.Origin() {
				return true
			}
		}
		if serializationIsConversion(expression, context.info) && len(expression.Args) == 1 {
			return context.serializationIsChangedValueObjects(expression.Args[0], seen)
		}
	case *ast.SelectorExpr:
		return context.serializationIsDomainEventChanged(expression)
	}
	return false
}

func (context *serializationContext) serializationIsChangedValueObjectsJSON(expression ast.Expr, seen map[*types.Var]bool) bool {
	if context == nil || context.info == nil || expression == nil {
		return false
	}
	expression = serializationUnparen(expression)
	switch expression := expression.(type) {
	case *ast.Ident:
		return context.serializationResolveLocal(expression, seen, context.serializationIsChangedValueObjectsJSON)
	case *ast.CallExpr:
		if serializationIsConversion(expression, context.info) && len(expression.Args) == 1 {
			return context.serializationIsChangedValueObjectsJSON(expression.Args[0], seen)
		}
	case *ast.SelectorExpr:
		return context.serializationIsEntryChangedJSON(expression)
	}
	return false
}

func (context *serializationContext) serializationResolveLocal(
	identifier *ast.Ident,
	seen map[*types.Var]bool,
	resolve func(ast.Expr, map[*types.Var]bool) bool,
) bool {
	if context == nil || context.info == nil || identifier == nil {
		return false
	}
	variable, ok := context.info.Uses[identifier].(*types.Var)
	if !ok || variable == nil || seen[variable] {
		return false
	}
	initializer, ok := context.initializers[variable]
	if !ok {
		return false
	}
	seen[variable] = true
	defer delete(seen, variable)
	return resolve(initializer, seen)
}

func (context *serializationContext) serializationIsDomainEventChanged(selector *ast.SelectorExpr) bool {
	if context == nil || context.info == nil || selector == nil || selector.Sel == nil {
		return false
	}
	if context.domainEventNamed == nil || context.domainEventChangedField == nil || context.domainEventChangedIndex < 0 {
		return false
	}
	if selector.Sel.Name != context.domainEventChangedField.Name() {
		return false
	}
	if selector.X == nil {
		return false
	}
	selection := context.info.Selections[selector]
	if selection == nil || selection.Kind() != types.FieldVal {
		return false
	}
	index := selection.Index()
	if len(index) != 1 || index[0] != context.domainEventChangedIndex {
		return false
	}
	field, ok := selection.Obj().(*types.Var)
	if !ok || field != context.domainEventChangedField {
		return false
	}
	return serializationExactNamedOrPointer(context.info.TypeOf(selector.X), context.domainEventNamed)
}

func (context *serializationContext) serializationIsEntryChangedJSON(selector *ast.SelectorExpr) bool {
	if context == nil || context.info == nil || selector == nil || selector.Sel == nil {
		return false
	}
	if context.entryNamed == nil || context.entryChangedField == nil || context.entryChangedIndex < 0 {
		return false
	}
	if selector.Sel.Name != context.entryChangedField.Name() {
		return false
	}
	if selector.X == nil {
		return false
	}
	selection := context.info.Selections[selector]
	if selection == nil || selection.Kind() != types.FieldVal {
		return false
	}
	index := selection.Index()
	if len(index) != 1 || index[0] != context.entryChangedIndex {
		return false
	}
	field, ok := selection.Obj().(*types.Var)
	if !ok || field != context.entryChangedField {
		return false
	}
	return serializationExactNamedOrPointer(context.info.TypeOf(selector.X), context.entryNamed)
}

func serializationExactNamedOrPointer(candidate types.Type, named *types.Named) bool {
	if candidate == nil || named == nil {
		return false
	}
	candidate = types.Unalias(candidate)
	if pointer, ok := candidate.(*types.Pointer); ok && pointer != nil {
		candidate = types.Unalias(pointer.Elem())
	}
	return types.Identical(candidate, named)
}

func serializationIsJSONFunction(call *ast.CallExpr, info *types.Info, name string) bool {
	if call == nil || info == nil {
		return false
	}
	called := serializationCalledFunction(call, info)
	if called == nil || called.Name() != name || called.Pkg() == nil || called.Pkg().Path() != serializationJSONPackagePath {
		return false
	}
	signature, ok := called.Type().(*types.Signature)
	return ok && signature != nil && signature.Recv() == nil
}

func serializationCalledFunction(call *ast.CallExpr, info *types.Info) *types.Func {
	if call == nil || info == nil || call.Fun == nil {
		return nil
	}
	function := serializationUnparen(call.Fun)
	for {
		switch instantiated := function.(type) {
		case *ast.IndexExpr:
			if instantiated == nil {
				return nil
			}
			function = serializationUnparen(instantiated.X)
		case *ast.IndexListExpr:
			if instantiated == nil {
				return nil
			}
			function = serializationUnparen(instantiated.X)
		default:
			goto resolved
		}
	}

resolved:
	var object types.Object
	switch function := function.(type) {
	case *ast.Ident:
		if function != nil {
			object = info.Uses[function]
		}
	case *ast.SelectorExpr:
		if function != nil && function.Sel != nil {
			object = info.Uses[function.Sel]
		}
	}
	called, _ := object.(*types.Func)
	return called
}

func serializationIsConversion(call *ast.CallExpr, info *types.Info) bool {
	if call == nil || info == nil || len(call.Args) != 1 || call.Fun == nil {
		return false
	}
	value, ok := info.Types[call.Fun]
	return ok && value.IsType()
}

func serializationUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok || parenthesized == nil || parenthesized.X == nil {
			return expression
		}
		expression = parenthesized.X
	}
}
