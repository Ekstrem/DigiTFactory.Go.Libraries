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

func TestNoAbstractAggregateAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "noabstractaggregate", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		NoAbstractAggregateAnalyzer,
		"example.com/noabstractaggregate/rejected",
		"example.com/noabstractaggregate/plainaggregate",
		"example.com/noabstractaggregate/nonstructured",
		"example.com/noabstractaggregate/clean",
		"example.com/noabstractaggregate/skipped",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/metadataprotocol",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns",
	)
}

func TestNoAbstractAggregateAnalyzerMetadata(t *testing.T) {
	if NoAbstractAggregateAnalyzer.Name != "noabstractaggregate" {
		t.Fatalf("NoAbstractAggregateAnalyzer.Name = %q, want noabstractaggregate", NoAbstractAggregateAnalyzer.Name)
	}
	if NoAbstractAggregateAnalyzer.URL != qualityGateURL {
		t.Fatalf("NoAbstractAggregateAnalyzer.URL = %q, want %q", NoAbstractAggregateAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-004",
		"QG-602",
		"name/generic",
		"structs, interfaces, or aliases",
		"AbstractAggregateFactory",
		"DynamicAggregateRoot",
		"DynamicAnemicModel",
		"DynamicValueObject",
		"DynamicBoundedContextScope",
		"DynamicCollectionValueObject",
		"MetadataBusinessOperation",
		"ModelMerger",
		"generic wrapper",
		"usage of metadata-driven framework types is not inferred",
		"tacticalpatterns.Aggregate",
		"generated",
		"_test.go",
	} {
		if !strings.Contains(NoAbstractAggregateAnalyzer.Doc, fragment) {
			t.Fatalf("NoAbstractAggregateAnalyzer.Doc = %q, want fragment %q", NoAbstractAggregateAnalyzer.Doc, fragment)
		}
	}
}

func TestNoAbstractAggregateRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("NoAbstractAggregateAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := NoAbstractAggregateAnalyzer.Run(pass); err != nil {
			t.Fatalf("NoAbstractAggregateAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/noabstractaggregate/astonly", "astonly"),
		Files: []*ast.File{
			nil,
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := NoAbstractAggregateAnalyzer.Run(pass); err != nil {
		t.Fatalf("NoAbstractAggregateAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
