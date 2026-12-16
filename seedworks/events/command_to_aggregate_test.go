package events

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNewCommandToAggregateNowPreservesTokenAndUsesUnixMilliseconds(t *testing.T) {
	token := uuid.New()
	before := time.Now().UTC().UnixMilli()
	command := NewCommandToAggregateNow(token, "RenameOrder", "Order")
	after := time.Now().UTC().UnixMilli()

	if command.CorrelationToken() != token {
		t.Errorf("CorrelationToken() = %v, want %v", command.CorrelationToken(), token)
	}
	if command.Version() < before || command.Version() > after {
		t.Errorf("Version() = %d, want UTC Unix milliseconds in [%d, %d]", command.Version(), before, after)
	}
	if command.CommandName() != "RenameOrder" || command.SubjectName() != "Order" {
		t.Errorf("command metadata = (%q, %q), want (RenameOrder, Order)", command.CommandName(), command.SubjectName())
	}
}
