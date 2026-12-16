package qg

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestSerializationAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "serialization", "GOPATH")
	analysistest.Run(t, gopath, SerializationAnalyzer, "serialization", "serializationskip", "serializationlookalikes")
}

func TestSerializationAnalyzerMetadata(t *testing.T) {
	if SerializationAnalyzer.Name != "serialization" {
		t.Fatalf("SerializationAnalyzer.Name = %q, want serialization", SerializationAnalyzer.Name)
	}
	for _, fragment := range []string{"QG-311", "QG-309", "changed", "registry", "no direct proof", "exact changed-VO extraction boundary", "not full"} {
		if !strings.Contains(SerializationAnalyzer.Doc, fragment) {
			t.Fatalf("SerializationAnalyzer.Doc = %q, want fragment %q", SerializationAnalyzer.Doc, fragment)
		}
	}
	if SerializationAnalyzer.URL != qualityGateURL || !strings.Contains(SerializationAnalyzer.URL, "languages/go/quality-gates.md") {
		t.Fatalf("SerializationAnalyzer.URL = %q, want %q", SerializationAnalyzer.URL, qualityGateURL)
	}
	if !strings.Contains(serializationMarshalRule, qualityGateURL) || !strings.Contains(serializationUnmarshalRule, qualityGateURL) {
		t.Fatal("serialization diagnostic rules do not include the canonical quality-gate URL")
	}
}

func TestSerializationAnalyzerNilPassNoPanic(t *testing.T) {
	if _, err := SerializationAnalyzer.Run(nil); err != nil {
		t.Fatalf("SerializationAnalyzer.Run(nil) error = %v", err)
	}
}
