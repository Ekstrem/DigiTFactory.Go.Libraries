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

func TestActorFromAuthAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "actorfromauth", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		ActorFromAuthAnalyzer,
		"example.com/actorfromauth/accepted",
		"example.com/actorfromauth/rejected",
		"example.com/actorfromauth/skipped",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/actorfromauthfixture",
	)
}

func TestActorFromAuthAnalyzerMetadata(t *testing.T) {
	if ActorFromAuthAnalyzer.Name != "actorfromauth" {
		t.Fatalf("ActorFromAuthAnalyzer.Name = %q, want actorfromauth", ActorFromAuthAnalyzer.Name)
	}
	if ActorFromAuthAnalyzer.URL != qualityGateURL {
		t.Fatalf("ActorFromAuthAnalyzer.URL = %q, want %q", ActorFromAuthAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-209",
		"subset",
		"ClientId",
		"ClientIdentifier",
		"ClientID",
		"ActorID",
		"clientId",
		"JSON tag",
		"comma",
		"verified auth context",
		"static anti-pattern subset",
		"authorization is not selected",
		"avoid a client-supplied owner",
		"generated",
		"_test.go",
		"framework",
		"not full QG-209",
	} {
		if !strings.Contains(ActorFromAuthAnalyzer.Doc, fragment) {
			t.Fatalf("ActorFromAuthAnalyzer.Doc = %q, want fragment %q", ActorFromAuthAnalyzer.Doc, fragment)
		}
	}
}

func TestActorFromAuthRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("ActorFromAuthAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := ActorFromAuthAnalyzer.Run(pass); err != nil {
			t.Fatalf("ActorFromAuthAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/actorfromauth/astonly", "astonly"),
		Files: []*ast.File{
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := ActorFromAuthAnalyzer.Run(pass); err != nil {
		t.Fatalf("ActorFromAuthAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
