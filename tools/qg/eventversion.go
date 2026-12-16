package qg

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	eventVersionRule              = "QG-312/QG-705 subset (" + qualityGateURL + "): GetEventCount result is incremented by 1 to derive an event version; this cannot prove all dynamic data flow, QG-705 runtime event ID/version mapping remains behavior-tested, and no automatic edits are made"
	eventVersionCountMethodName   = "GetEventCount"
	eventVersionScalarResultIndex = -1
)

// EventVersionAnalyzer checks the simple GetEventCount plus-one derivation
// subset of QG-312/QG-705. It reports only and never edits source code.
var EventVersionAnalyzer = &analysis.Analyzer{
	Name:             "eventversion",
	Doc:              "QG-312/QG-705 subset: reject GetEventCount(...) count results flowing into arithmetic + 1 version derivation through direct expressions or simple local initializers; cannot prove all dynamic data flow, QG-705 runtime event ID/version mapping remains behavior-tested, and the analyzer reports only with no silent mass edits and no automatic edits",
	URL:              qualityGateURL,
	Run:              eventVersionRun,
	RunDespiteErrors: true,
}

type eventVersionInitializer struct {
	expression  ast.Expr
	resultIndex int
}

type eventVersionContext struct {
	info         *types.Info
	packageScope *types.Scope
	initializers map[*types.Var]eventVersionInitializer
}

func eventVersionRun(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.Pkg == nil || pass.TypesInfo == nil {
		return nil, nil
	}

	context := &eventVersionContext{
		info:         pass.TypesInfo,
		packageScope: pass.Pkg.Scope(),
		initializers: make(map[*types.Var]eventVersionInitializer),
	}

	for _, file := range pass.Files {
		if !eventVersionProductionFile(pass, file) {
			continue
		}
		context.eventVersionIndexInitializers(file)
	}

	for _, file := range pass.Files {
		if !eventVersionProductionFile(pass, file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			binary, ok := node.(*ast.BinaryExpr)
			if !ok || binary == nil || binary.Op != token.ADD {
				return true
			}
			if context.eventVersionIsCountIncrement(binary) {
				pass.Reportf(binary.Pos(), "%s", eventVersionRule)
			}
			return true
		})
	}

	return nil, nil
}

func eventVersionProductionFile(pass *analysis.Pass, file *ast.File) bool {
	if pass == nil || file == nil || ast.IsGenerated(file) || pass.Fset == nil {
		return false
	}
	tokenFile := pass.Fset.File(file.Pos())
	return tokenFile != nil && !strings.HasSuffix(tokenFile.Name(), "_test.go")
}

func (context *eventVersionContext) eventVersionIndexInitializers(file *ast.File) {
	if context == nil || file == nil {
		return
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.ValueSpec:
			if node != nil {
				context.eventVersionRecordInitializers(node.Names, node.Values)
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
			context.eventVersionRecordInitializers(names, node.Rhs)
		}
		return true
	})
}

func (context *eventVersionContext) eventVersionRecordInitializers(names []*ast.Ident, values []ast.Expr) {
	if context == nil || context.info == nil || len(names) == 0 || len(values) == 0 {
		return
	}
	multiValue := len(values) == 1 && len(names) > 1
	oneToOne := len(values) == len(names)
	if !multiValue && !oneToOne {
		return
	}
	for index, name := range names {
		if name == nil || name.Name == "_" {
			continue
		}
		variable, ok := context.info.Defs[name].(*types.Var)
		if !ok || variable == nil || (context.packageScope != nil && variable.Parent() == context.packageScope) {
			continue
		}
		initializer := eventVersionInitializer{
			expression:  values[0],
			resultIndex: eventVersionScalarResultIndex,
		}
		if oneToOne {
			initializer.expression = values[index]
		}
		if multiValue {
			initializer.resultIndex = index
		}
		context.initializers[variable] = initializer
	}
}

func (context *eventVersionContext) eventVersionIsCountIncrement(binary *ast.BinaryExpr) bool {
	if context == nil || context.info == nil || binary == nil || binary.Op != token.ADD {
		return false
	}
	if context.eventVersionCountSource(binary.X, eventVersionScalarResultIndex, make(map[*types.Var]bool)) &&
		eventVersionIsConstantOne(binary.Y, context.info) {
		return true
	}
	return context.eventVersionCountSource(binary.Y, eventVersionScalarResultIndex, make(map[*types.Var]bool)) &&
		eventVersionIsConstantOne(binary.X, context.info)
}

func (context *eventVersionContext) eventVersionCountSource(expression ast.Expr, resultIndex int, seen map[*types.Var]bool) bool {
	if context == nil || context.info == nil || expression == nil {
		return false
	}
	expression = eventVersionUnparen(expression)
	switch expression := expression.(type) {
	case *ast.Ident:
		if expression == nil {
			return false
		}
		variable, ok := context.info.Uses[expression].(*types.Var)
		if !ok || variable == nil || seen[variable] {
			return false
		}
		initializer, ok := context.initializers[variable]
		if !ok || initializer.expression == nil {
			return false
		}
		seen[variable] = true
		defer delete(seen, variable)
		return context.eventVersionCountSource(initializer.expression, initializer.resultIndex, seen)
	case *ast.CallExpr:
		if expression == nil {
			return false
		}
		if eventVersionIsConversion(expression, context.info) && len(expression.Args) == 1 {
			return context.eventVersionCountSource(expression.Args[0], eventVersionScalarResultIndex, seen)
		}
		signature := context.eventVersionCountCallSignature(expression)
		if signature == nil || !eventVersionFirstResultIsInteger(signature) {
			return false
		}
		if resultIndex == eventVersionScalarResultIndex {
			return signature.Results().Len() == 1
		}
		return resultIndex == 0
	}
	return false
}

func (context *eventVersionContext) eventVersionCountCallSignature(call *ast.CallExpr) *types.Signature {
	if context == nil || context.info == nil || call == nil || call.Fun == nil {
		return nil
	}
	selector, ok := eventVersionUnparen(call.Fun).(*ast.SelectorExpr)
	if !ok || selector == nil || selector.Sel == nil || selector.Sel.Name != eventVersionCountMethodName {
		return nil
	}
	selection := context.info.Selections[selector]
	if selection == nil || (selection.Kind() != types.MethodVal && selection.Kind() != types.MethodExpr) {
		return nil
	}
	method, ok := selection.Obj().(*types.Func)
	if !ok || method == nil || method.Name() != eventVersionCountMethodName {
		return nil
	}
	signature, ok := method.Type().(*types.Signature)
	if !ok || signature == nil {
		return nil
	}
	return signature
}

func eventVersionFirstResultIsInteger(signature *types.Signature) bool {
	if signature == nil || signature.Results() == nil || signature.Results().Len() == 0 {
		return false
	}
	return eventVersionIsIntegerType(signature.Results().At(0).Type())
}

func eventVersionIsIntegerType(candidate types.Type) bool {
	if candidate == nil {
		return false
	}
	basic, ok := types.Unalias(candidate).Underlying().(*types.Basic)
	return ok && basic != nil && basic.Info()&types.IsInteger != 0
}

func eventVersionIsConstantOne(expression ast.Expr, info *types.Info) bool {
	if expression == nil || info == nil {
		return false
	}
	expression = eventVersionUnparen(expression)
	value, ok := info.Types[expression]
	if !ok || value.Value == nil {
		return false
	}
	constantValue := value.Value
	if constantValue.Kind() != constant.Int && constantValue.Kind() != constant.Float && constantValue.Kind() != constant.Complex {
		return false
	}
	integer, ok := constant.Int64Val(constant.ToInt(constantValue))
	return ok && integer == 1
}

func eventVersionIsConversion(call *ast.CallExpr, info *types.Info) bool {
	if call == nil || info == nil || len(call.Args) != 1 || call.Fun == nil {
		return false
	}
	value, ok := info.Types[call.Fun]
	return ok && value.IsType()
}

func eventVersionUnparen(expression ast.Expr) ast.Expr {
	for {
		parenthesized, ok := expression.(*ast.ParenExpr)
		if !ok || parenthesized == nil || parenthesized.X == nil {
			return expression
		}
		expression = parenthesized.X
	}
}
