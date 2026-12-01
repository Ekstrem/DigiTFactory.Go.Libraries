package serialization

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

type registryVO struct {
	Value string `json:"value"`
}

type otherRegistryVO struct {
	Value string `json:"value"`
}

type concurrentRegistryVO struct {
	Value int64 `json:"value"`
}

func TestRegistryRejectsDuplicateAliases(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register("stable", func() any { return &registryVO{} }); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	if err := registry.Register("stable", func() any { return &otherRegistryVO{} }); !errors.Is(err, ErrDuplicateAlias) {
		t.Fatalf("duplicate Register() error = %v, want ErrDuplicateAlias", err)
	}
	if err := registry.RegisterLegacyAlias("stable", "legacy"); err != nil {
		t.Fatalf("RegisterLegacyAlias() error = %v", err)
	}
	if err := registry.Register("legacy", func() any { return &otherRegistryVO{} }); !errors.Is(err, ErrDuplicateAlias) {
		t.Fatalf("legacy-name Register() error = %v, want ErrDuplicateAlias", err)
	}
	if err := registry.RegisterLegacyAlias("stable", "legacy"); !errors.Is(err, ErrDuplicateAlias) {
		t.Fatalf("duplicate RegisterLegacyAlias() error = %v, want ErrDuplicateAlias", err)
	}
	if err := registry.RegisterLegacyAlias("stable", "stable"); !errors.Is(err, ErrDuplicateAlias) {
		t.Fatalf("canonical RegisterLegacyAlias() error = %v, want ErrDuplicateAlias", err)
	}
}

func TestRegistryRejectsDuplicateConcreteType(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register("first", func() any { return &registryVO{} }); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if err := registry.Register("second", func() any { return &registryVO{} }); !errors.Is(err, ErrDuplicateType) {
		t.Fatalf("Register() error = %v, want ErrDuplicateType", err)
	}
}

func TestRegistryRejectsInvalidRegistration(t *testing.T) {
	tests := []struct {
		name    string
		alias   string
		factory Factory
		want    error
	}{
		{name: "empty alias", alias: "", factory: func() any { return &registryVO{} }, want: ErrInvalidAlias},
		{name: "blank alias", alias: " \t", factory: func() any { return &registryVO{} }, want: ErrInvalidAlias},
		{name: "nil factory", alias: "nil", factory: nil, want: ErrInvalidFactory},
		{name: "nil result", alias: "nil-result", factory: func() any { return nil }, want: ErrInvalidFactory},
		{name: "typed nil result", alias: "typed-nil", factory: func() any { return (*registryVO)(nil) }, want: ErrInvalidFactory},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registry := NewRegistry()
			if err := registry.Register(test.alias, test.factory); !errors.Is(err, test.want) {
				t.Fatalf("Register() error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestRegistryLegacyAliasValidation(t *testing.T) {
	registry := NewRegistry()
	if err := registry.RegisterLegacyAlias("missing", "legacy"); !errors.Is(err, ErrUnknownAlias) {
		t.Fatalf("RegisterLegacyAlias() error = %v, want ErrUnknownAlias", err)
	}
	if err := registry.Register("stable", func() any { return &registryVO{} }); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	for _, alias := range []string{"", " \n"} {
		if err := registry.RegisterLegacyAlias("stable", alias); !errors.Is(err, ErrInvalidAlias) {
			t.Fatalf("RegisterLegacyAlias(%q) error = %v, want ErrInvalidAlias", alias, err)
		}
	}
}

func TestRegistrySupportsValueFactories(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register("value", func() any { return registryVO{} }); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	serializer := NewJSONEnvelopeSerializer(registry)
	decoded, err := serializer.Deserialize([]byte(`[{"key":"key","type":"value","payload":{"value":"ok"}}]`))
	if err != nil {
		t.Fatalf("Deserialize() error = %v", err)
	}
	value, ok := decoded["key"].(registryVO)
	if !ok {
		t.Fatalf("decoded type = %T, want registryVO", decoded["key"])
	}
	if value.Value != "ok" {
		t.Fatalf("decoded value = %q, want ok", value.Value)
	}
}

func TestRegistryConcurrentRegistrationAndUse(t *testing.T) {
	registry := NewRegistry()
	const contenders = 12
	start := make(chan struct{})
	errs := make(chan error, contenders)
	var registrationWG sync.WaitGroup
	for range contenders {
		registrationWG.Add(1)
		go func() {
			defer registrationWG.Done()
			<-start
			err := registry.Register("concurrent", func() any { return &concurrentRegistryVO{} })
			if err != nil && !errors.Is(err, ErrDuplicateAlias) && !errors.Is(err, ErrDuplicateType) {
				errs <- fmt.Errorf("unexpected registration error: %w", err)
			}
		}()
	}
	close(start)
	registrationWG.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if _, err := registry.aliasFor(&concurrentRegistryVO{}); err != nil {
		t.Fatalf("successful registration was not retained: %v", err)
	}

	serializer := NewJSONEnvelopeSerializer(registry)
	original := map[string]any{"key": &concurrentRegistryVO{Value: 42}}
	const readers = 8
	const iterations = 50
	concurrentErrs := make(chan error, readers+1)
	var useWG sync.WaitGroup
	for range readers {
		useWG.Add(1)
		go func() {
			defer useWG.Done()
			for range iterations {
				data, err := serializer.Serialize(original)
				if err != nil {
					concurrentErrs <- fmt.Errorf("Serialize(): %w", err)
					return
				}
				decoded, err := serializer.Deserialize(data)
				if err != nil {
					concurrentErrs <- fmt.Errorf("Deserialize(): %w", err)
					return
				}
				if got := decoded["key"].(*concurrentRegistryVO).Value; got != 42 {
					concurrentErrs <- fmt.Errorf("decoded value = %d, want 42", got)
					return
				}
			}
		}()
	}
	useWG.Add(1)
	go func() {
		defer useWG.Done()
		for index := range iterations {
			if err := registry.RegisterLegacyAlias("concurrent", fmt.Sprintf("legacy-%d", index)); err != nil {
				concurrentErrs <- fmt.Errorf("RegisterLegacyAlias(): %w", err)
				return
			}
		}
	}()
	useWG.Wait()
	close(concurrentErrs)
	for err := range concurrentErrs {
		t.Error(err)
	}
}
