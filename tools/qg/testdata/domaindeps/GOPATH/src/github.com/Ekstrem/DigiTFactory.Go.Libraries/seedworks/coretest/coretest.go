package coretest

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type Model struct{}

func (*Model) ID() uuid.UUID                   { return uuid.Nil }
func (*Model) Version() int64                  { return 0 }
func (*Model) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (*Model) CommandName() string             { return "" }
func (*Model) SubjectName() string             { return "" }
func (*Model) GetValueObjects() map[string]any { return nil }

var _ tacticalpatterns.AnemicModel = (*Model)(nil)

// The framework owns repository ports; this import must be skipped by the
// consumer-oriented domaindeps rule.
var _ = repository.None
