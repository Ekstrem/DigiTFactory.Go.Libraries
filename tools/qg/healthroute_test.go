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

func TestHealthRouteAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "healthroute", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		HealthRouteAnalyzer,
		"example.com/chat/internal/messages/httpapi",
		"example.com/chat/internal/api",
		"example.com/chat/internal/controllers",
		"example.com/chat/internal/httpapi/noroutes",
		"example.com/chat/internal/httpapi/rejected",
		"example.com/chat/internal/httpapi/routehealth",
		"example.com/chat/internal/httpapi/verbhealth",
		"example.com/chat/internal/httpapi/dynamic",
		"example.com/chat/internal/httpapi/generatedskip",
		"example.com/chat/internal/httpapi/testskip",
		"example.com/chat/internal/api/localrouter",
		"example.com/chat/internal/web",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/api",
	)
}

func TestHealthRouteMetadata(t *testing.T) {
	if HealthRouteAnalyzer.Name != "healthroute" {
		t.Fatalf("HealthRouteAnalyzer.Name = %q, want healthroute", HealthRouteAnalyzer.Name)
	}
	if HealthRouteAnalyzer.URL != qualityGateURL {
		t.Fatalf("HealthRouteAnalyzer.URL = %q, want %q", HealthRouteAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-614",
		"chi/v5",
		"Router",
		"api",
		"httpapi",
		"controllers",
		"/hc",
		"health",
		"Handle",
		"Method",
		"Route",
		"Mount",
		"dynamic",
		"AddHealthChecks",
		"no Go equivalent",
		"presence",
		"behavior",
		"generated",
		"_test.go",
		"framework",
		"not actual health-check",
	} {
		if !strings.Contains(HealthRouteAnalyzer.Doc, fragment) {
			t.Fatalf("HealthRouteAnalyzer.Doc = %q, want fragment %q", HealthRouteAnalyzer.Doc, fragment)
		}
	}
}

func TestHealthRouteRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("HealthRouteAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := HealthRouteAnalyzer.Run(pass); err != nil {
			t.Fatalf("HealthRouteAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/chat/internal/api", "api"),
		Files: []*ast.File{
			nil,
			{Name: ast.NewIdent("api")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := HealthRouteAnalyzer.Run(pass); err != nil {
		t.Fatalf("HealthRouteAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
