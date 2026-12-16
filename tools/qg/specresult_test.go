package qg

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestSpecResultAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "GOPATH")
	analysistest.Run(t, gopath, Analyzer, "specs", "structural", "lookalikes", "skipped")
}

func TestAnalyzerMetadata(t *testing.T) {
	if Analyzer.Name != "specresult" {
		t.Fatalf("Analyzer.Name = %q, want specresult", Analyzer.Name)
	}
	if !strings.Contains(Analyzer.Doc, "semantic QG-018") || !strings.Contains(Analyzer.Doc, "not full QG-018 runtime") {
		t.Fatalf("Analyzer.Doc does not limit the semantic QG-018 claim: %q", Analyzer.Doc)
	}
	if !strings.Contains(Analyzer.URL, "Ekstrem/edm-skills") || !strings.Contains(Analyzer.URL, "languages/go/quality-gates.md") {
		t.Fatalf("Analyzer.URL = %q, want actual edm-go quality-gates source link", Analyzer.URL)
	}
	if !strings.Contains(domainResultRule, qualityGateURL) {
		t.Fatal("diagnostic message does not include the canonical quality-gate URL")
	}
}

func TestValidateDomainResultMalformedReturns(t *testing.T) {
	tests := []struct {
		name string
		body *ast.BlockStmt
		want string
	}{
		{
			name: "nil body",
			body: nil,
			want: "body is unavailable",
		},
		{
			name: "empty return",
			body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{}}},
			want: "exactly one explicit value",
		},
		{
			name: "multiple return values",
			body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{
				ast.NewIdent("result.Exception"),
				ast.NewIdent("result.WithWarnings"),
			}}}},
			want: "exactly one explicit value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decl := &ast.FuncDecl{Name: ast.NewIdent("DomainResult"), Body: tt.body}
			info := &types.Info{Uses: make(map[*ast.Ident]types.Object)}
			_, problem := validateDomainResult(decl, info, nil)
			if !strings.Contains(problem, tt.want) {
				t.Fatalf("validateDomainResult() problem = %q, want substring %q", problem, tt.want)
			}
		})
	}
}
