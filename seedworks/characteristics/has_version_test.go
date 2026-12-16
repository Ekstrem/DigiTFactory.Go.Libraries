package characteristics

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNewVersioningUsesUTCUnixMilliseconds(t *testing.T) {
	zone := time.FixedZone("UTC+03", 3*60*60)
	stamp := time.Date(2025, time.February, 3, 4, 5, 6, 987654321, zone)
	versioning := NewVersioning(stamp)

	if got, want := versioning.Version(), stamp.UTC().UnixMilli(); got != want {
		t.Fatalf("Version() = %d, want UTC Unix milliseconds %d", got, want)
	}
	if got := versioning.CorrelationToken(); got != uuid.Nil {
		t.Fatalf("legacy CorrelationToken() = %v, want uuid.Nil", got)
	}
}

func TestNewVersioningWithCorrelationTokenPreservesTokenAndVersion(t *testing.T) {
	zone := time.FixedZone("UTC-05", -5*60*60)
	stamp := time.Date(2025, time.June, 7, 8, 9, 10, 123456789, zone)
	token := uuid.New()
	versioning := NewVersioningWithCorrelationToken(stamp, token)

	if got := versioning.CorrelationToken(); got != token {
		t.Errorf("CorrelationToken() = %v, want %v", got, token)
	}
	if got, want := versioning.Version(), stamp.UTC().UnixMilli(); got != want {
		t.Errorf("Version() = %d, want UTC Unix milliseconds %d", got, want)
	}
}
