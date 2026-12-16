package qg

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestCustomInfraAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "custominfra", "GOPATH")
	analysistest.Run(t, gopath, CustomInfraAnalyzer,
		"consumer",
		"aliasconsumer",
		"duplicates",
		"lookalikeconsumer",
		"custominfraskip",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres",
	)
}

func TestCustomInfraMetadata(t *testing.T) {
	if CustomInfraAnalyzer.Name != "custominfra" {
		t.Fatalf("CustomInfraAnalyzer.Name = %q, want custominfra", CustomInfraAnalyzer.Name)
	}
	for _, fragment := range []string{"QG-106", "QG-301", "alias", "generated", "test", "generic", "framework"} {
		if !strings.Contains(CustomInfraAnalyzer.Doc, fragment) {
			t.Fatalf("CustomInfraAnalyzer.Doc = %q, want fragment %q", CustomInfraAnalyzer.Doc, fragment)
		}
	}
	if CustomInfraAnalyzer.URL != qualityGateURL {
		t.Fatalf("CustomInfraAnalyzer.URL = %q, want %q", CustomInfraAnalyzer.URL, qualityGateURL)
	}
}

func TestCustomInfraMalformedPassDoesNotPanic(t *testing.T) {
	for _, pass := range []*analysis.Pass{nil, &analysis.Pass{}} {
		if _, err := CustomInfraAnalyzer.Run(pass); err != nil {
			t.Fatalf("CustomInfraAnalyzer.Run(%#v) returned error: %v", pass, err)
		}
	}
}
