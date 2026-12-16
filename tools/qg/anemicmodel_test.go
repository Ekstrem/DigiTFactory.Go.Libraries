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

func TestAnemicModelAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "anemicmodel", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		AnemicModelAnalyzer,
		"example.com/anemicmodel/accepted",
		"example.com/anemicmodel/rejected",
		"example.com/anemicmodel/noimport",
		"example.com/anemicmodel/skipped",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/frameworkanemic",
	)
}

func TestAnemicModelAnalyzerDirectReceiverMutation(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "anemicmodel", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		AnemicModelAnalyzer,
		"example.com/anemicmodel/mutationaccepted",
		"example.com/anemicmodel/mutationrejected",
	)
}

func TestAnemicModelAnalyzerMetadata(t *testing.T) {
	if AnemicModelAnalyzer.Name != "anemicmodel" {
		t.Fatalf("AnemicModelAnalyzer.Name = %q, want anemicmodel", AnemicModelAnalyzer.Name)
	}
	if AnemicModelAnalyzer.URL != qualityGateURL {
		t.Fatalf("AnemicModelAnalyzer.URL = %q, want %q", AnemicModelAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-010",
		"QG-006",
		"QG-011",
		"QG-008/QG-011",
		"direct receiver mutation",
		"pointer-receiver methods",
		"local copies",
		"value-receiver field writes are ignored",
		"pointer aliases",
		"interprocedural",
		"limited subset",
		"QG-013",
		"QG-014",
		"QG-015",
		"ValueObject=any",
		"no marker",
		"no direct Go analog",
		"not exhaustively proven",
		"not full",
	} {
		if !strings.Contains(AnemicModelAnalyzer.Doc, fragment) {
			t.Fatalf("AnemicModelAnalyzer.Doc = %q, want fragment %q", AnemicModelAnalyzer.Doc, fragment)
		}
	}
}

func TestAnemicModelRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("AnemicModelAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := AnemicModelAnalyzer.Run(pass); err != nil {
			t.Fatalf("AnemicModelAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/anemicmodel/astonly", "astonly"),
		Files: []*ast.File{
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := AnemicModelAnalyzer.Run(pass); err != nil {
		t.Fatalf("AnemicModelAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
