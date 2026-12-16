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

func TestAggregateContractAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "aggregatecontract", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		AggregateContractAnalyzer,
		"example.com/aggregatecontract/accepted",
		"example.com/aggregatecontract/rejected",
		"example.com/aggregatecontract/noresult",
		"example.com/aggregatecontract/lookalikedomain",
		"example.com/aggregatecontract/nondomain",
		"example.com/aggregatecontract/skipped",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns",
	)
}

func TestAggregateContractAnalyzerMetadata(t *testing.T) {
	if AggregateContractAnalyzer.Name != "aggregatecontract" {
		t.Fatalf("AggregateContractAnalyzer.Name = %q, want aggregatecontract", AggregateContractAnalyzer.Name)
	}
	if AggregateContractAnalyzer.URL != qualityGateURL {
		t.Fatalf("AggregateContractAnalyzer.URL = %q, want %q", AggregateContractAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-005",
		"QG-007",
		"IAggregate",
		"static constructor",
		"Go",
		"naming/factory/method-return adaptation",
		"not full parity",
		"AnemicModel",
		"AggregateResult",
		"GetValueObjects",
		"generated",
		"_test.go",
	} {
		if !strings.Contains(AggregateContractAnalyzer.Doc, fragment) {
			t.Fatalf("AggregateContractAnalyzer.Doc = %q, want fragment %q", AggregateContractAnalyzer.Doc, fragment)
		}
	}
}

func TestAggregateContractRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("AggregateContractAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := AggregateContractAnalyzer.Run(pass); err != nil {
			t.Fatalf("AggregateContractAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/aggregatecontract/astonly", "astonly"),
		Files: []*ast.File{
			nil,
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := AggregateContractAnalyzer.Run(pass); err != nil {
		t.Fatalf("AggregateContractAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
