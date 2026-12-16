package qg

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestEventVersionAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "eventversion", "GOPATH")
	analysistest.Run(t, gopath, EventVersionAnalyzer, "eventversion", "eventversionskip")
}

func TestEventVersionAnalyzerMetadata(t *testing.T) {
	if EventVersionAnalyzer.Name != "eventversion" {
		t.Fatalf("EventVersionAnalyzer.Name = %q, want eventversion", EventVersionAnalyzer.Name)
	}
	for _, fragment := range []string{"QG-312", "QG-705", "GetEventCount", "+ 1", "dynamic data flow", "runtime event ID/version mapping", "behavior-tested", "no silent mass edits", "no automatic edits"} {
		if !strings.Contains(EventVersionAnalyzer.Doc, fragment) {
			t.Fatalf("EventVersionAnalyzer.Doc = %q, want fragment %q", EventVersionAnalyzer.Doc, fragment)
		}
	}
	if EventVersionAnalyzer.URL != qualityGateURL || !strings.Contains(EventVersionAnalyzer.URL, "languages/go/quality-gates.md") {
		t.Fatalf("EventVersionAnalyzer.URL = %q, want %q", EventVersionAnalyzer.URL, qualityGateURL)
	}
	if !strings.Contains(eventVersionRule, qualityGateURL) {
		t.Fatal("eventversion diagnostic rule does not include the canonical quality-gate URL")
	}
}

func TestEventVersionAnalyzerNilPassNoPanic(t *testing.T) {
	if _, err := EventVersionAnalyzer.Run(nil); err != nil {
		t.Fatalf("EventVersionAnalyzer.Run(nil) error = %v", err)
	}
}
