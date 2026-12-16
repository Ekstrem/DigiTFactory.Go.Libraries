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

func TestCommandCorrelationAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "commandcorrelation", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		CommandCorrelationAnalyzer,
		"example.com/commandcorrelation/accepted",
		"example.com/commandcorrelation/missing",
		"example.com/commandcorrelation/rejected",
		"example.com/commandcorrelation/skipped",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/commandcorrelationfixture",
	)
}

func TestCommandCorrelationAnalyzerMetadata(t *testing.T) {
	if CommandCorrelationAnalyzer.Name != "commandcorrelation" {
		t.Fatalf("CommandCorrelationAnalyzer.Name = %q, want commandcorrelation", CommandCorrelationAnalyzer.Name)
	}
	if CommandCorrelationAnalyzer.URL != qualityGateURL {
		t.Fatalf("CommandCorrelationAnalyzer.URL = %q, want %q", CommandCorrelationAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-207",
		"static subset",
		"CorrelationToken",
		"github.com/google/uuid.UUID",
		"GetByCorrelationToken",
		"runtime test",
		"handler body dedup calls",
		"not checked",
		"lookalike",
		"packages that do not import uuid",
		"generated",
		"_test.go",
		"framework",
		"aliases",
		"interfaces",
		"not full QG-207",
	} {
		if !strings.Contains(CommandCorrelationAnalyzer.Doc, fragment) {
			t.Fatalf("CommandCorrelationAnalyzer.Doc = %q, want fragment %q", CommandCorrelationAnalyzer.Doc, fragment)
		}
	}
}

func TestCommandCorrelationRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("CommandCorrelationAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := CommandCorrelationAnalyzer.Run(pass); err != nil {
			t.Fatalf("CommandCorrelationAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/commandcorrelation/astonly", "astonly"),
		Files: []*ast.File{
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := CommandCorrelationAnalyzer.Run(pass); err != nil {
		t.Fatalf("CommandCorrelationAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
