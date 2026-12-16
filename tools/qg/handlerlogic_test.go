package qg

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestHandlerLogicAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "handlerlogic", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		HandlerLogicAnalyzer,
		"example.com/handlerlogic/accepted",
		"example.com/handlerlogic/rejected",
		"example.com/handlerlogic/lookalikeuse",
		"example.com/handlerlogic/skipped",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/handlerlogicfixture",
	)
}

func TestHandlerLogicAnalyzerMetadata(t *testing.T) {
	if HandlerLogicAnalyzer.Name != "handlerlogic" {
		t.Fatalf("HandlerLogicAnalyzer.Name = %q, want handlerlogic", HandlerLogicAnalyzer.Name)
	}
	if HandlerLogicAnalyzer.URL != qualityGateURL {
		t.Fatalf("HandlerLogicAnalyzer.URL = %q, want %q", HandlerLogicAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-202",
		"QG-203",
		"subset",
		"Handler",
		"NewAggregate",
		"AggregateExecutor",
		"provider-equivalent",
		"Commit",
		"handlerscope",
		"Validator",
		"Assertion",
		"case-sensitive",
		"lowercase",
		"generic helpers",
		"specifications",
		"unresolved",
		"generated",
		"_test.go",
		"framework",
		"not full QG-202/QG-203",
	} {
		if !strings.Contains(HandlerLogicAnalyzer.Doc, fragment) {
			t.Fatalf("HandlerLogicAnalyzer.Doc = %q, want fragment %q", HandlerLogicAnalyzer.Doc, fragment)
		}
	}
}

func TestHandlerLogicRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("HandlerLogicAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := HandlerLogicAnalyzer.Run(pass); err != nil {
			t.Fatalf("HandlerLogicAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/handlerlogic/astonly", "astonly"),
		Files: []*ast.File{
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := HandlerLogicAnalyzer.Run(pass); err != nil {
		t.Fatalf("HandlerLogicAnalyzer.Run(AST-only pass) error = %v", err)
	}
}

func TestHandlerLogicRunHandlesUnresolvedTypes(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("HandlerLogicAnalyzer.Run panicked on unresolved types: %v", recovered)
		}
	}()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(
		fset,
		"broken.go",
		"package broken\n\ntype BrokenHandler struct {\n\tfield MissingValidator\n}\n\nfunc (BrokenHandler) Handle() {\n\tMissingValidator()\n}\n",
		0,
	)
	if err != nil {
		t.Fatalf("parse broken fixture: %v", err)
	}
	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	config := types.Config{Error: func(error) {}}
	pkg, _ := config.Check("example.com/handlerlogic/broken", fset, []*ast.File{file}, info)
	if pkg == nil {
		t.Fatal("type checker returned no package for broken fixture")
	}
	pass := &analysis.Pass{
		Fset:      fset,
		Pkg:       pkg,
		Files:     []*ast.File{file},
		TypesInfo: info,
		Report:    func(analysis.Diagnostic) {},
	}
	if _, err := HandlerLogicAnalyzer.Run(pass); err != nil {
		t.Fatalf("HandlerLogicAnalyzer.Run(unresolved pass) error = %v", err)
	}
}
