package tacticalpatterns

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

// Commit begins a transition from aggregate to model within bc.
// Aggregate and model have the same static type, as in the .NET API. The
// bounded context is explicit because Go's AnemicModel has no context marker.
//
// Commit panics if either model is nil, including a typed nil in an interface.
// Specification evaluation is deferred until a terminal builder method.
func Commit[T AnemicModel](
	aggregate T,
	model T,
	bc definition.BoundedContextDescription,
) CommandValidationBuilder {
	if isNilAnemicModelInput(aggregate) {
		panic("tacticalpatterns: aggregate is nil")
	}
	if isNilAnemicModelInput(model) {
		panic("tacticalpatterns: model is nil")
	}
	return CommandValidationBuilder{
		data: result.NewOperationData(aggregate, model),
		bc:   bc,
	}
}

// CommandValidationBuilder is the command-validation stage of an aggregate
// operation. Its zero value is invalid and its methods panic with instructions
// to use Commit. Methods copy specification slices before appending, so derived
// builder branches do not overwrite one another's registrations.
//
// Invalid stage transitions and attempts to discard registered rules are
// programmer errors and panic. Ordinary failed and nil specifications instead
// produce domain results at a terminal method.
type CommandValidationBuilder struct {
	data       *result.OperationData
	bc         definition.BoundedContextDescription
	validators []invariants.BusinessOperationSpecification
}

// ValidateCommand registers one command specification and returns an
// independent builder branch. The specification is not evaluated immediately.
// A nil specification is a failed Exception specification, not a panic.
func (b CommandValidationBuilder) ValidateCommand(
	specification invariants.BusinessOperationSpecification,
) CommandValidationBuilder {
	b.ensureInitialized()
	return CommandValidationBuilder{
		data:       b.data,
		bc:         b.bc,
		validators: appendOperationSpecification(b.validators, specification),
	}
}

// WithoutCommandValidation explicitly declares that no command rules exist and
// opens the state-validation stage. It panics if a command rule is already
// registered, because silently discarding that rule would be programmer error.
func (b CommandValidationBuilder) WithoutCommandValidation() StateValidationBuilder {
	b.ensureInitialized()
	if len(b.validators) != 0 {
		panic("tacticalpatterns: command validators are already registered; WithoutCommandValidation is only valid before them")
	}
	return StateValidationBuilder{
		data:       b.data,
		bc:         b.bc,
		validators: copyOperationSpecifications(b.validators),
	}
}

// ValidateState completes the command stage and registers one state
// specification. It panics unless at least one command rule was registered;
// use WithoutCommandValidation first when there are no command rules.
func (b CommandValidationBuilder) ValidateState(
	specification invariants.BusinessOperationSpecification,
) StateValidationBuilder {
	b.ensureInitialized()
	if len(b.validators) == 0 {
		panic("tacticalpatterns: register a command validator or call WithoutCommandValidation first")
	}
	return StateValidationBuilder{
		data:       b.data,
		bc:         b.bc,
		validators: copyOperationSpecifications(b.validators),
		assertions: appendOperationSpecification(nil, specification),
	}
}

// WithoutStateAssertions completes an operation that has command rules but no
// state assertions. It evaluates the command rules and returns their domain
// result. It panics if no command rules were registered.
func (b CommandValidationBuilder) WithoutStateAssertions() *result.AggregateResult {
	b.ensureInitialized()
	if len(b.validators) == 0 {
		panic("tacticalpatterns: use WithoutCommandValidation first, or WithoutValidation when no rules exist")
	}
	return createAggregateOperationResult(b.data, b.bc, b.validators, nil)
}

// WithoutValidation returns an explicit Success for an operation with no
// rules. It panics if command rules were registered, because it cannot be used
// to discard them.
func (b CommandValidationBuilder) WithoutValidation() *result.AggregateResult {
	b.ensureInitialized()
	if len(b.validators) != 0 {
		panic("tacticalpatterns: WithoutValidation cannot discard registered command validators")
	}
	return result.NewAggregateResultSuccess(b.data, b.bc)
}

func (b CommandValidationBuilder) ensureInitialized() {
	if b.data == nil {
		panic("tacticalpatterns: command builder is not initialized; use Commit")
	}
}

// StateValidationBuilder is the state-validation stage of an aggregate
// operation. Its zero value is invalid and its methods panic with instructions
// to use Commit. State registrations use copy-on-append branch semantics.
type StateValidationBuilder struct {
	data       *result.OperationData
	bc         definition.BoundedContextDescription
	validators []invariants.BusinessOperationSpecification
	assertions []invariants.BusinessOperationSpecification
}

// ValidateState registers one state specification and returns an independent
// builder branch. A nil specification is a failed Exception specification, not
// a panic.
func (b StateValidationBuilder) ValidateState(
	specification invariants.BusinessOperationSpecification,
) StateValidationBuilder {
	b.ensureInitialized()
	return StateValidationBuilder{
		data:       b.data,
		bc:         b.bc,
		validators: copyOperationSpecifications(b.validators),
		assertions: appendOperationSpecification(b.assertions, specification),
	}
}

// ToAggregateResult evaluates every command specification exactly once. If no
// command Exception occurs, it likewise evaluates every state specification
// exactly once. A command Exception skips the complete state stage.
//
// Exception dominates warnings and its result contains only Exception reasons.
// If there are only warning failures, all warning reasons are retained in
// registration order. Success requires every evaluated specification to pass.
// Unknown failure severity fails closed as Exception. A failed specification
// declaring Success is programmer error and panics.
//
// ToAggregateResult panics if no state assertions were registered; use
// WithoutStateAssertions explicitly instead.
func (b StateValidationBuilder) ToAggregateResult() *result.AggregateResult {
	b.ensureInitialized()
	if len(b.assertions) == 0 {
		panic("tacticalpatterns: No state assertions are registered; use WithoutStateAssertions explicitly")
	}
	return createAggregateOperationResult(b.data, b.bc, b.validators, b.assertions)
}

// WithoutStateAssertions explicitly completes an operation with no registered
// state assertions. It panics if assertions were registered, because it cannot
// be used to discard them.
func (b StateValidationBuilder) WithoutStateAssertions() *result.AggregateResult {
	b.ensureInitialized()
	if len(b.assertions) != 0 {
		panic("tacticalpatterns: WithoutStateAssertions cannot discard registered state assertions")
	}
	return createAggregateOperationResult(b.data, b.bc, b.validators, nil)
}

func (b StateValidationBuilder) ensureInitialized() {
	if b.data == nil {
		panic("tacticalpatterns: state builder is not initialized; use Commit")
	}
}

type aggregateOperationFailure struct {
	reason string
	level  result.DomainOperationResult
}

func createAggregateOperationResult(
	data *result.OperationData,
	bc definition.BoundedContextDescription,
	validators []invariants.BusinessOperationSpecification,
	assertions []invariants.BusinessOperationSpecification,
) *result.AggregateResult {
	commandFailures := evaluateAggregateOperationSpecifications(data, validators)
	blockingCommand := false
	for _, failure := range commandFailures {
		if failure.level == result.Exception {
			blockingCommand = true
			break
		}
	}

	var stateFailures []aggregateOperationFailure
	if !blockingCommand {
		stateFailures = evaluateAggregateOperationSpecifications(data, assertions)
	}

	failures := make([]aggregateOperationFailure, 0, len(commandFailures)+len(stateFailures))
	failures = append(failures, commandFailures...)
	failures = append(failures, stateFailures...)

	exceptionReasons := make([]string, 0, len(failures))
	for _, failure := range failures {
		if failure.level == result.Exception {
			exceptionReasons = append(exceptionReasons, failure.reason)
		}
	}
	if len(exceptionReasons) != 0 {
		return result.NewAggregateResultException(data, bc, exceptionReasons)
	}

	if len(failures) != 0 {
		warningReasons := make([]string, 0, len(failures))
		for _, failure := range failures {
			warningReasons = append(warningReasons, failure.reason)
		}
		return result.NewAggregateResultWithWarnings(data, bc, warningReasons)
	}

	return result.NewAggregateResultSuccess(data, bc)
}

func evaluateAggregateOperationSpecifications(
	data *result.OperationData,
	specifications []invariants.BusinessOperationSpecification,
) []aggregateOperationFailure {
	validationFailures := invariants.NewSpecificationValidator(data, specifications...).Failures()
	failures := make([]aggregateOperationFailure, 0, len(validationFailures))
	for _, failure := range validationFailures {
		if failure.DomainResult == result.Success {
			panic("tacticalpatterns: failed specification declares Success; use Exception or WithWarnings")
		}

		level := result.Exception
		if failure.DomainResult == result.WithWarnings {
			level = result.WithWarnings
		}
		// Exception and every unknown severity fail closed.
		failures = append(failures, aggregateOperationFailure{
			reason: failure.Reason,
			level:  level,
		})
	}
	return failures
}

func appendOperationSpecification(
	specifications []invariants.BusinessOperationSpecification,
	specification invariants.BusinessOperationSpecification,
) []invariants.BusinessOperationSpecification {
	appended := make([]invariants.BusinessOperationSpecification, len(specifications)+1)
	copy(appended, specifications)
	appended[len(specifications)] = specification
	return appended
}

func copyOperationSpecifications(
	specifications []invariants.BusinessOperationSpecification,
) []invariants.BusinessOperationSpecification {
	if len(specifications) == 0 {
		return nil
	}
	copied := make([]invariants.BusinessOperationSpecification, len(specifications))
	copy(copied, specifications)
	return copied
}
