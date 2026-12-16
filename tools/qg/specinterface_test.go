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

func TestSpecInterfaceAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "specinterface", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		SpecInterfaceAnalyzer,
		"example.com/specinterface/accepted",
		"example.com/specinterface/domain",
		"example.com/specinterface/rejected",
		"example.com/specinterface/generateddomain",
		"example.com/specinterface/skipped",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants",
	)
}

func TestSpecInterfaceAnalyzerMetadata(t *testing.T) {
	if SpecInterfaceAnalyzer.Name != "specinterface" {
		t.Fatalf("SpecInterfaceAnalyzer.Name = %q, want specinterface", SpecInterfaceAnalyzer.Name)
	}
	if SpecInterfaceAnalyzer.URL != qualityGateURL {
		t.Fatalf("SpecInterfaceAnalyzer.URL = %q, want %q", SpecInterfaceAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-016",
		"name-based",
		"Validator",
		"Assertion",
		"Rule",
		"Spec",
		"Specification",
		"AnemicModel",
		"imperative ad-hoc validation detection is not claimed",
		"interfaces themselves are not targets",
		"lookalike",
		"generated",
		"_test.go",
	} {
		if !strings.Contains(SpecInterfaceAnalyzer.Doc, fragment) {
			t.Fatalf("SpecInterfaceAnalyzer.Doc = %q, want fragment %q", SpecInterfaceAnalyzer.Doc, fragment)
		}
	}
}

func TestSpecInterfaceRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("SpecInterfaceAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := SpecInterfaceAnalyzer.Run(pass); err != nil {
			t.Fatalf("SpecInterfaceAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/specinterface/astonly", "astonly"),
		Files: []*ast.File{
			nil,
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := SpecInterfaceAnalyzer.Run(pass); err != nil {
		t.Fatalf("SpecInterfaceAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
