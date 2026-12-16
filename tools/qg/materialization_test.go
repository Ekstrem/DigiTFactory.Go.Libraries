package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestMaterializationAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "materialization", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		MaterializationAnalyzer,
		"example.com/materialization/accepted",
		"example.com/materialization/rejected",
		"example.com/materialization/lookalike",
		"example.com/materialization/skipped",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/iterfixture",
	)
}

func TestMaterializationAnalyzerMetadata(t *testing.T) {
	if MaterializationAnalyzer.Name != "materialization" {
		t.Fatalf("MaterializationAnalyzer.Name = %q, want materialization", MaterializationAnalyzer.Name)
	}
	if MaterializationAnalyzer.URL != qualityGateURL {
		t.Fatalf("MaterializationAnalyzer.URL = %q, want %q", MaterializationAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-616",
		"Go 1.23",
		"iter.Seq[T]",
		"slices.Collect(param)",
		"var x = slices.Collect(param)",
		"len(x)",
		"x[i]",
		"range x",
		"append assignment",
		"element assignment",
		"slices.Sort/Reverse",
		"clear",
		"return slices.Collect(param)",
		"Aliases of x, fields",
		"Generated files",
		"_test.go",
		"not full QG-616",
	} {
		if !strings.Contains(MaterializationAnalyzer.Doc, fragment) {
			t.Fatalf("MaterializationAnalyzer.Doc = %q, want fragment %q", MaterializationAnalyzer.Doc, fragment)
		}
	}
}

func TestMaterializationRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("MaterializationAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := MaterializationAnalyzer.Run(pass); err != nil {
			t.Fatalf("MaterializationAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/materialization/astonly", "astonly"),
		Files: []*ast.File{
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := MaterializationAnalyzer.Run(pass); err != nil {
		t.Fatalf("MaterializationAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
