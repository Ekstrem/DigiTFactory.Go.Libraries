package reactive

import (
	"slices"
	"sync"
	"testing"
)

func TestUnsubscriberCloseUsesObserverIdentity(t *testing.T) {
	var observers []string
	first := NewUnsubscriber(&observers, "first")
	second := NewUnsubscriber(&observers, "second")
	third := NewUnsubscriber(&observers, "third")

	if err := first.Close(); err != nil {
		t.Fatalf("close first observer: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("close second observer: %v", err)
	}

	assertObservers(t, observers, []string{"third"})
	if err := third.Close(); err != nil {
		t.Fatalf("close third observer: %v", err)
	}
	assertObservers(t, observers, nil)
}

func TestUnsubscriberCloseIsIdempotent(t *testing.T) {
	observers := []int{1, 2}
	subscription := NewUnsubscriber(&observers, 1)

	if err := subscription.Close(); err != nil {
		t.Fatalf("first close: %v", err)
	}
	if err := subscription.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}

	assertObservers(t, observers, []int{2})
}

func TestUnsubscriberConcurrentCloseIsIdempotent(t *testing.T) {
	observers := []int{1, 2}
	subscription := NewUnsubscriber(&observers, 1)

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := subscription.Close(); err != nil {
				t.Errorf("concurrent close: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	assertObservers(t, observers, []int{2})
}

func TestNewUnsubscriberDeduplicatesObservers(t *testing.T) {
	var observers []int
	first := NewUnsubscriber(&observers, 42)
	second := NewUnsubscriber(&observers, 42)

	assertObservers(t, observers, []int{42})
	if err := first.Close(); err != nil {
		t.Fatalf("close first duplicate subscription: %v", err)
	}
	assertObservers(t, observers, nil)
	if err := second.Close(); err != nil {
		t.Fatalf("close second duplicate subscription: %v", err)
	}
	assertObservers(t, observers, nil)

	replacement := NewUnsubscriber(&observers, 42)
	if err := first.Close(); err != nil {
		t.Fatalf("close first subscription again: %v", err)
	}
	assertObservers(t, observers, []int{42})
	if err := replacement.Close(); err != nil {
		t.Fatalf("close replacement subscription: %v", err)
	}
	assertObservers(t, observers, nil)
}

func TestNewUnsubscriberAcceptsNilSlice(t *testing.T) {
	var observers []int
	subscription := NewUnsubscriber(&observers, 42)

	assertObservers(t, observers, []int{42})
	if err := subscription.Close(); err != nil {
		t.Fatalf("close subscription from nil slice: %v", err)
	}
	assertObservers(t, observers, nil)
}

func TestNewUnsubscriberNilSlicePointerIsInert(t *testing.T) {
	subscription := NewUnsubscriber[int](nil, 42)
	if subscription == nil {
		t.Fatal("NewUnsubscriber returned nil")
	}
	if err := subscription.Close(); err != nil {
		t.Fatalf("close nil-pointer subscription: %v", err)
	}
}

func TestNewUnsubscriberAvoidsInterfaceEqualityPanic(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("non-comparable dynamic observer caused panic: %v", recovered)
		}
	}()

	var observers []any
	observer := []int{1}
	first := NewUnsubscriber[any](&observers, observer)
	second := NewUnsubscriber[any](&observers, observer)
	if len(observers) != 0 {
		t.Fatalf("inert dynamic subscriptions changed observers: len = %d, want 0", len(observers))
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first inert subscription: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("close second inert subscription: %v", err)
	}

	type nestedObserver struct {
		value any
	}
	var nestedObservers []nestedObserver
	nestedValue := nestedObserver{value: []int{1}}
	firstNested := NewUnsubscriber(&nestedObservers, nestedValue)
	secondNested := NewUnsubscriber(&nestedObservers, nestedValue)
	if len(nestedObservers) != 0 {
		t.Fatalf("inert nested subscriptions changed observers: len = %d, want 0", len(nestedObservers))
	}
	if err := firstNested.Close(); err != nil {
		t.Fatalf("close first nested inert subscription: %v", err)
	}
	if err := secondNested.Close(); err != nil {
		t.Fatalf("close second nested inert subscription: %v", err)
	}
}

func TestUnsubscriberConcurrentSubscribeAndClose(t *testing.T) {
	var observers []int
	const subscriptionCount = 32

	start := make(chan struct{})
	errs := make(chan error, subscriptionCount)
	var wg sync.WaitGroup
	wg.Add(subscriptionCount)
	for observer := 0; observer < subscriptionCount; observer++ {
		go func() {
			defer wg.Done()
			<-start
			subscription := NewUnsubscriber(&observers, observer)
			if err := subscription.Close(); err != nil {
				errs <- err
			}
		}()
	}

	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent close: %v", err)
	}
	assertObservers(t, observers, nil)
}

func assertObservers[T comparable](t *testing.T, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("observers = %v, want %v", got, want)
	}
}
