// Package serialization provides explicitly registered, typed value-object
// serialization compatible with the DigiTFactory v1 JSON envelope format.
package serialization

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
)

var (
	// ErrInvalidAlias reports an empty or whitespace-only discriminator.
	ErrInvalidAlias = errors.New("invalid value object alias")
	// ErrDuplicateAlias reports an alias already registered as canonical or legacy.
	ErrDuplicateAlias = errors.New("duplicate value object alias")
	// ErrDuplicateType reports a concrete type already registered under an alias.
	ErrDuplicateType = errors.New("duplicate value object type")
	// ErrUnknownAlias reports a discriminator that has not been registered.
	ErrUnknownAlias = errors.New("unknown value object alias")
	// ErrUnregisteredType reports a concrete type that has not been registered.
	ErrUnregisteredType = errors.New("unregistered value object type")
	// ErrInvalidFactory reports a nil factory, a nil product, or a changing product type.
	ErrInvalidFactory = errors.New("invalid value object factory")
)

// Factory constructs an empty value object for deserialization. A factory may
// return either a non-nil pointer or a value. Every call must return the same
// concrete type. Factories are called without registry locks held.
type Factory func() any

type registration struct {
	alias   string
	typ     reflect.Type
	factory Factory
}

// Registry maps concrete Go types to stable aliases and aliases to explicit
// factories. It is safe for concurrent registration, lookup, and use by
// serializers. Its zero value is ready for use.
type Registry struct {
	mu      sync.RWMutex
	byAlias map[string]registration
	byType  map[reflect.Type]string
}

// NewRegistry creates an empty value-object alias registry.
func NewRegistry() *Registry {
	return &Registry{
		byAlias: make(map[string]registration),
		byType:  make(map[reflect.Type]string),
	}
}

// Register registers alias as the canonical discriminator for the concrete
// type returned by factory. Aliases are case-sensitive. Duplicate aliases and
// duplicate concrete types are rejected so serialized discriminators remain
// stable and unambiguous.
func (r *Registry) Register(alias string, factory Factory) error {
	if strings.TrimSpace(alias) == "" {
		return fmt.Errorf("%w: alias must not be empty", ErrInvalidAlias)
	}
	if factory == nil {
		return fmt.Errorf("%w: alias %q has a nil factory", ErrInvalidFactory, alias)
	}

	prototype := factory()
	typ, err := concreteType(prototype)
	if err != nil {
		return fmt.Errorf("alias %q: %w", alias, err)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byAlias[alias]; exists {
		return fmt.Errorf("%w: %q", ErrDuplicateAlias, alias)
	}
	if existing, exists := r.byType[typ]; exists {
		return fmt.Errorf("%w: %v is already registered as %q", ErrDuplicateType, typ, existing)
	}
	if r.byAlias == nil {
		r.byAlias = make(map[string]registration)
	}
	if r.byType == nil {
		r.byType = make(map[reflect.Type]string)
	}
	r.byAlias[alias] = registration{alias: alias, typ: typ, factory: factory}
	r.byType[typ] = alias
	return nil
}

// RegisterLegacyAlias explicitly maps legacyAlias to the factory already
// registered under canonicalAlias. Legacy aliases are accepted only while
// deserializing; serialization always emits the canonical alias. No assembly,
// package, or type name is loaded dynamically.
func (r *Registry) RegisterLegacyAlias(canonicalAlias, legacyAlias string) error {
	if strings.TrimSpace(legacyAlias) == "" {
		return fmt.Errorf("%w: legacy alias must not be empty", ErrInvalidAlias)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	registered, exists := r.byAlias[canonicalAlias]
	if !exists || registered.alias != canonicalAlias {
		return fmt.Errorf("%w: canonical alias %q", ErrUnknownAlias, canonicalAlias)
	}
	if _, exists := r.byAlias[legacyAlias]; exists {
		return fmt.Errorf("%w: %q", ErrDuplicateAlias, legacyAlias)
	}
	if r.byAlias == nil {
		r.byAlias = make(map[string]registration)
	}
	r.byAlias[legacyAlias] = registered
	return nil
}

func (r *Registry) aliasFor(value any) (string, error) {
	typ, err := concreteType(value)
	if err != nil {
		return "", ErrUnregisteredType
	}
	r.mu.RLock()
	alias, exists := r.byType[typ]
	r.mu.RUnlock()
	if !exists {
		return "", fmt.Errorf("%w: %v", ErrUnregisteredType, typ)
	}
	return alias, nil
}

func (r *Registry) newTarget(alias string) (target any, result func() any, err error) {
	r.mu.RLock()
	registered, exists := r.byAlias[alias]
	r.mu.RUnlock()
	if !exists {
		return nil, nil, fmt.Errorf("%w: %q", ErrUnknownAlias, alias)
	}

	instance := registered.factory()
	typ, typeErr := concreteType(instance)
	if typeErr != nil {
		return nil, nil, fmt.Errorf("alias %q: %w", alias, typeErr)
	}
	if typ != registered.typ {
		return nil, nil, fmt.Errorf(
			"%w: alias %q registered %v but factory returned %v",
			ErrInvalidFactory, alias, registered.typ, typ,
		)
	}

	value := reflect.ValueOf(instance)
	if value.Kind() == reflect.Pointer {
		return instance, func() any { return instance }, nil
	}

	targetValue := reflect.New(typ)
	return targetValue.Interface(), func() any { return targetValue.Elem().Interface() }, nil
}

func concreteType(value any) (reflect.Type, error) {
	if value == nil {
		return nil, fmt.Errorf("%w: factory returned nil", ErrInvalidFactory)
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if reflected.IsNil() {
			return nil, fmt.Errorf("%w: typed nil %T", ErrInvalidFactory, value)
		}
	}
	return reflected.Type(), nil
}
