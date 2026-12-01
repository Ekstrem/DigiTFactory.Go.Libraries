package invariants_test

import (
	"reflect"
	"testing"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type stubSpecification struct {
	satisfied    bool
	reason       string
	failureLevel result.DomainOperationResult
}

func (s *stubSpecification) IsSatisfiedBy(*result.OperationData) bool {
	return s.satisfied
}

func (s *stubSpecification) Reason() string {
	return s.reason
}

func (s *stubSpecification) DomainResult() result.DomainOperationResult {
	return s.failureLevel
}

type uncomparableSpecification struct {
	labels []string
}

func (s uncomparableSpecification) IsSatisfiedBy(*result.OperationData) bool {
	return false
}

func (s uncomparableSpecification) Reason() string {
	return s.labels[0]
}

func (s uncomparableSpecification) DomainResult() result.DomainOperationResult {
	return result.WithWarnings
}

func TestValidateCommandFailedAssertionReturnsException(t *testing.T) {
	assertion := &stubSpecification{
		satisfied:    false,
		reason:       "invariant violated",
		failureLevel: result.Exception,
	}

	got := invariants.ValidateCommand(nil, definition.BoundedContextDescription{}, assertion)

	assertResult(t, got, result.Exception, []string{"invariant violated"})
}

func TestValidateCommandFailedOrdinaryValidatorReturnsWithWarnings(t *testing.T) {
	validator := &stubSpecification{
		satisfied:    false,
		reason:       "review recommended",
		failureLevel: result.WithWarnings,
	}

	got := invariants.ValidateCommand(nil, definition.BoundedContextDescription{}, validator)

	assertResult(t, got, result.WithWarnings, []string{"review recommended"})
}

func TestValidateCommandAllSpecificationsPassReturnsSuccess(t *testing.T) {
	specifications := []invariants.BusinessOperationSpecification{
		&stubSpecification{satisfied: true, failureLevel: result.Exception},
		&stubSpecification{satisfied: true, failureLevel: result.WithWarnings},
	}

	got := invariants.ValidateCommand(nil, definition.BoundedContextDescription{}, specifications...)

	assertResult(t, got, result.Success, nil)
}

func TestValidateCommandPreservesFailureReasonOrderAndDuplicates(t *testing.T) {
	reasons := []string{"duplicate", "middle", "duplicate", "last"}

	for _, test := range []struct {
		name         string
		failureLevel result.DomainOperationResult
		wantStatus   result.DomainOperationResult
	}{
		{name: "assertions", failureLevel: result.Exception, wantStatus: result.Exception},
		{name: "ordinary validators", failureLevel: result.WithWarnings, wantStatus: result.WithWarnings},
	} {
		t.Run(test.name, func(t *testing.T) {
			specifications := make([]invariants.BusinessOperationSpecification, 0, len(reasons))
			for _, reason := range reasons {
				specifications = append(specifications, &stubSpecification{
					satisfied:    false,
					reason:       reason,
					failureLevel: test.failureLevel,
				})
			}

			got := invariants.ValidateCommand(nil, definition.BoundedContextDescription{}, specifications...)

			assertResult(t, got, test.wantStatus, reasons)
		})
	}
}

func TestValidateCommandAcceptsUncomparableConcreteSpecifications(t *testing.T) {
	spec := uncomparableSpecification{labels: []string{"uncomparable"}}
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("ValidateCommand panicked for an uncomparable specification: %v", recovered)
		}
	}()

	got := invariants.ValidateCommand(nil, definition.BoundedContextDescription{}, spec)

	assertResult(t, got, result.WithWarnings, []string{"uncomparable"})
}

func TestValidateCommandRejectsNilSpecifications(t *testing.T) {
	var nilInterface invariants.BusinessOperationSpecification
	var typedNil *stubSpecification

	for _, test := range []struct {
		name string
		spec invariants.BusinessOperationSpecification
	}{
		{name: "nil interface", spec: nilInterface},
		{name: "typed nil", spec: typedNil},
	} {
		t.Run(test.name, func(t *testing.T) {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Fatalf("ValidateCommand panicked for a nil specification: %v", recovered)
				}
			}()

			got := invariants.ValidateCommand(nil, definition.BoundedContextDescription{}, test.spec)

			assertResult(t, got, result.Exception, []string{"specification is nil"})
		})
	}
}

func TestSpecificationValidatorFailuresPreserveOrderAndDuplicates(t *testing.T) {
	reasons := []string{"duplicate", "middle", "duplicate", "last"}
	specifications := make([]invariants.BusinessOperationSpecification, 0, len(reasons))
	want := make([]invariants.SpecificationFailure, 0, len(reasons))
	for _, reason := range reasons {
		specifications = append(specifications, &stubSpecification{
			satisfied:    false,
			reason:       reason,
			failureLevel: result.WithWarnings,
		})
		want = append(want, invariants.SpecificationFailure{
			Reason:       reason,
			DomainResult: result.WithWarnings,
		})
	}

	got := invariants.NewSpecificationValidator(nil, specifications...).Failures()

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Failures() = %#v, want %#v", got, want)
	}
}

func assertResult(
	t *testing.T,
	got *result.AggregateResult,
	wantStatus result.DomainOperationResult,
	wantReasons []string,
) {
	t.Helper()
	if got == nil {
		t.Fatal("ValidateCommand returned nil")
	}
	if got.Result() != wantStatus {
		t.Errorf("Result() = %v, want %v", got.Result(), wantStatus)
	}
	if !reflect.DeepEqual(got.Reasons, wantReasons) {
		t.Errorf("Reasons = %#v, want %#v", got.Reasons, wantReasons)
	}
}
