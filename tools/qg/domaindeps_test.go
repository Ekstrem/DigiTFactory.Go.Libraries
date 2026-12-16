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

func TestDomainDepsAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "domaindeps", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		DomainDepsAnalyzer,
		"example.com/orders/domainaccepted",
		"example.com/orders/domainrejected",
		"example.com/orders/support",
		"example.com/orders/lookalike",
		"example.com/orders/domainskip",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/coretest",
	)
}

func TestDomainDepsAnalyzerMetadata(t *testing.T) {
	if DomainDepsAnalyzer.Name != "domaindeps" {
		t.Fatalf("DomainDepsAnalyzer.Name = %q, want domaindeps", DomainDepsAnalyzer.Name)
	}
	if DomainDepsAnalyzer.URL != qualityGateURL {
		t.Fatalf("DomainDepsAnalyzer.URL = %q, want %q", DomainDepsAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{"QG-001", "QG-107", "subset", "AnemicModel", "direct import", "not full"} {
		if !strings.Contains(DomainDepsAnalyzer.Doc, fragment) {
			t.Fatalf("DomainDepsAnalyzer.Doc = %q, want fragment %q", DomainDepsAnalyzer.Doc, fragment)
		}
	}
}

func TestDomainDepsRunHandlesASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("domainDepsRun panicked: %v", recovered)
		}
	}()
	if _, err := domainDepsRun(&analysis.Pass{}); err != nil {
		t.Fatalf("domainDepsRun() error = %v", err)
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/orders/domain", "domain"),
		Files: []*ast.File{
			{Name: ast.NewIdent("domain")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := domainDepsRun(pass); err != nil {
		t.Fatalf("domainDepsRun() error = %v", err)
	}
}
