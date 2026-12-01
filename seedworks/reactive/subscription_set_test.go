package reactive

import (
	"sync"
	"testing"
)

func TestSubscriptionSetZeroValueAndSnapshot(t *testing.T) {
	var set SubscriptionSet[string]
	if got := set.Len(); got != 0 {
		t.Fatalf("empty set length = %d, want 0", got)
	}
	assertObservers(t, set.Observers(), nil)

	first := set.Subscribe("first")
	second := set.Subscribe("second")
	assertObservers(t, set.Observers(), []string{"first", "second"})

	snapshot := set.Observers()
	snapshot[0] = "changed"
	assertObservers(t, set.Observers(), []string{"first", "second"})

	if err := first.Close(); err != nil {
		t.Fatalf("close first set subscription: %v", err)
	}
	assertObservers(t, set.Observers(), []string{"second"})
	if err := second.Close(); err != nil {
		t.Fatalf("close second set subscription: %v", err)
	}
	assertObservers(t, set.Observers(), nil)
}

func TestSubscriptionSetDuplicatePolicyAndStaleHandles(t *testing.T) {
	set := NewSubscriptionSet[int]()
	first := set.Subscribe(42)
	second := set.Subscribe(42)
	assertObservers(t, set.Observers(), []int{42})

	if err := first.Close(); err != nil {
		t.Fatalf("close first duplicate subscription: %v", err)
	}
	assertObservers(t, set.Observers(), nil)

	replacement := set.Subscribe(42)
	if err := second.Close(); err != nil {
		t.Fatalf("close stale duplicate subscription: %v", err)
	}
	assertObservers(t, set.Observers(), []int{42})

	if err := replacement.Close(); err != nil {
		t.Fatalf("close replacement subscription: %v", err)
	}
	assertObservers(t, set.Observers(), nil)
}

func TestSubscriptionSetAvoidsInterfaceEqualityPanic(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("non-comparable dynamic observer caused panic: %v", recovered)
		}
	}()

	var set SubscriptionSet[any]
	observer := []int{1}
	first := set.Subscribe(observer)
	second := set.Subscribe(observer)
	if got := set.Len(); got != 2 {
		t.Fatalf("non-comparable dynamic observers were deduplicated: len = %d, want 2", got)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first dynamic observer: %v", err)
	}
	if got := set.Len(); got != 1 {
		t.Fatalf("set length after first close = %d, want 1", got)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("close second dynamic observer: %v", err)
	}
	if got := set.Len(); got != 0 {
		t.Fatalf("set length after second close = %d, want 0", got)
	}
}

func TestSubscriptionSetConcurrentUse(t *testing.T) {
	var set SubscriptionSet[int]
	const (
		subscriptionCount = 32
		iterations        = 25
	)

	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(subscriptionCount)
	for observer := 0; observer < subscriptionCount; observer++ {
		go func() {
			defer wg.Done()
			<-start
			for iteration := 0; iteration < iterations; iteration++ {
				subscription := set.Subscribe(observer)
				snapshot := set.Observers()
				seen := make(map[int]struct{}, len(snapshot))
				for _, current := range snapshot {
					if _, duplicate := seen[current]; duplicate {
						t.Errorf("concurrent snapshot contains duplicate observer %d: %v", current, snapshot)
					}
					seen[current] = struct{}{}
				}
				_ = set.Len()
				if err := subscription.Close(); err != nil {
					t.Errorf("concurrent set close: %v", err)
				}
				if err := subscription.Close(); err != nil {
					t.Errorf("concurrent second set close: %v", err)
				}
			}
		}()
	}

	close(start)
	wg.Wait()
	assertObservers(t, set.Observers(), nil)
	if got := set.Len(); got != 0 {
		t.Fatalf("set length after concurrent closes = %d, want 0", got)
	}
}
