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

func TestRetryPolicyAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "retrypolicy", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		RetryPolicyAnalyzer,
		"example.com/retrypolicy/api/accepted",
		"example.com/retrypolicy/api/sleep",
		"example.com/retrypolicy/httpapi/after",
		"example.com/retrypolicy/application/alias",
		"example.com/retrypolicy/commands/sleep",
		"example.com/retrypolicy/handlers/after",
		"example.com/retrypolicy/queries/sleep",
		"example.com/retrypolicy/infrastructure/retry",
		"example.com/retrypolicy/storage/postgres",
		"example.com/retrypolicy/eventbus",
		"example.com/retrypolicy/api/lookalike",
		"example.com/retrypolicy/api/skipped",
		"example.com/retrypolicy/apiary/retry",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/retrypolicyfixture/application",
	)
}

func TestRetryPolicyAnalyzerMetadata(t *testing.T) {
	if RetryPolicyAnalyzer.Name != "retrypolicy" {
		t.Fatalf("RetryPolicyAnalyzer.Name = %q, want retrypolicy", RetryPolicyAnalyzer.Name)
	}
	if RetryPolicyAnalyzer.URL != qualityGateURL {
		t.Fatalf("RetryPolicyAnalyzer.URL = %q, want %q", RetryPolicyAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-613",
		"Go",
		"subset",
		"Polly",
		"time.Sleep",
		"time.After",
		"exact segment",
		"api",
		"httpapi",
		"handlers",
		"application",
		"commands",
		"queries",
		"infrastructure",
		"backoff",
		"not reject every retry",
		"generated",
		"_test.go",
		"framework",
	} {
		if !strings.Contains(RetryPolicyAnalyzer.Doc, fragment) {
			t.Fatalf("RetryPolicyAnalyzer.Doc = %q, want fragment %q", RetryPolicyAnalyzer.Doc, fragment)
		}
	}
}

func TestRetryPolicyRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("RetryPolicyAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := RetryPolicyAnalyzer.Run(pass); err != nil {
			t.Fatalf("RetryPolicyAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/retrypolicy/api", "api"),
		Files: []*ast.File{
			nil,
			{Name: ast.NewIdent("api")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := RetryPolicyAnalyzer.Run(pass); err != nil {
		t.Fatalf("RetryPolicyAnalyzer.Run(AST-only pass) error = %v", err)
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "retry.go", `package api

import "time"

func retry() {
	for i := 0; i < 3; i++ {
		time.Sleep(time.Millisecond)
	}
}
`, 0)
	if err != nil {
		t.Fatalf("parse AST-only fixture: %v", err)
	}
	pass = &analysis.Pass{
		Fset: fset,
		Pkg:  types.NewPackage("example.com/retrypolicy/api", "api"),
		Files: []*ast.File{
			file,
		},
		TypesInfo: &types.Info{},
	}
	if _, err := RetryPolicyAnalyzer.Run(pass); err != nil {
		t.Fatalf("RetryPolicyAnalyzer.Run(AST-only loop pass) error = %v", err)
	}
}
