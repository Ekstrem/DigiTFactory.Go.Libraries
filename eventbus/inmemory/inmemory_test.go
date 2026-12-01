package inmemory

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
)

const testBoundedContext = "test"

var _ events.DurableEventBus = (*EventBus)(nil)

type testHandler struct {
	handle func(context.Context, *events.DomainEvent) error
}

func (h *testHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	if h.handle == nil {
		return nil
	}
	return h.handle(ctx, event)
}

type functionHandler func(context.Context, *events.DomainEvent) error

func (h functionHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	return h(ctx, event)
}

type indirectlyNonComparableHandler struct {
	value any
}

func (h indirectlyNonComparableHandler) HandleEvent(context.Context, *events.DomainEvent) error {
	return nil
}

type publishFunc func(context.Context, *events.DomainEvent) error

func testPublishMethods(t *testing.T, busFactory func() *EventBus, test func(*testing.T, *EventBus, publishFunc)) {
	t.Helper()

	methods := []struct {
		name    string
		publish func(*EventBus) publishFunc
	}{
		{name: "Publish", publish: func(bus *EventBus) publishFunc { return bus.Publish }},
		{name: "PublishAsync", publish: func(bus *EventBus) publishFunc { return bus.PublishAsync }},
	}

	for _, method := range methods {
		t.Run(method.name, func(t *testing.T) {
			bus := busFactory()
			test(t, bus, method.publish(bus))
		})
	}
}

func newTestEvent() *events.DomainEvent {
	return &events.DomainEvent{BoundedContextName: testBoundedContext}
}

func TestProjectionDoesNotStartWhileDurableHandlerIsBlocked(t *testing.T) {
	testPublishMethods(t, func() *EventBus { return New(nil) }, func(t *testing.T, bus *EventBus, publish publishFunc) {
		durableStarted := make(chan struct{})
		releaseDurable := make(chan struct{})
		var releaseOnce sync.Once
		release := func() { releaseOnce.Do(func() { close(releaseDurable) }) }
		defer release()
		projectionCalled := make(chan struct{}, 1)

		bus.SubscribeDurable(testBoundedContext, &testHandler{handle: func(context.Context, *events.DomainEvent) error {
			close(durableStarted)
			<-releaseDurable
			return nil
		}})
		bus.Subscribe(testBoundedContext, &testHandler{handle: func(context.Context, *events.DomainEvent) error {
			projectionCalled <- struct{}{}
			return nil
		}})

		published := make(chan error, 1)
		go func() {
			published <- publish(context.Background(), newTestEvent())
		}()

		select {
		case <-durableStarted:
		case <-time.After(2 * time.Second):
			t.Fatal("durable handler did not start")
		}

		select {
		case <-projectionCalled:
			t.Fatal("projection started while durable handler was blocked")
		case <-time.After(50 * time.Millisecond):
		}

		release()
		select {
		case err := <-published:
			if err != nil {
				t.Fatalf("publish returned an unexpected error: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("publish did not finish after durable handler was released")
		}

		select {
		case <-projectionCalled:
		default:
			t.Fatal("projection did not run after durable handler completed")
		}
	})
}

func TestDurableErrorStopsDispatchAndIsUnwrappable(t *testing.T) {
	durableErr := errors.New("durable write failed")

	testPublishMethods(t, func() *EventBus { return New(nil) }, func(t *testing.T, bus *EventBus, publish publishFunc) {
		var laterDurableCalls atomic.Int32
		var projectionCalls atomic.Int32

		bus.SubscribeDurable(testBoundedContext, &testHandler{handle: func(context.Context, *events.DomainEvent) error {
			return durableErr
		}})
		bus.SubscribeDurable(testBoundedContext, &testHandler{handle: func(context.Context, *events.DomainEvent) error {
			laterDurableCalls.Add(1)
			return nil
		}})
		bus.Subscribe(testBoundedContext, &testHandler{handle: func(context.Context, *events.DomainEvent) error {
			projectionCalls.Add(1)
			return nil
		}})

		err := publish(context.Background(), newTestEvent())
		if !errors.Is(err, durableErr) {
			t.Fatalf("publish error %v does not wrap durable error %v", err, durableErr)
		}
		if err == durableErr {
			t.Fatal("publish returned the durable error without adding context")
		}
		if got := laterDurableCalls.Load(); got != 0 {
			t.Fatalf("later durable handler ran %d times after an error", got)
		}
		if got := projectionCalls.Load(); got != 0 {
			t.Fatalf("projection ran %d times after a durable error", got)
		}
	})
}

func TestProjectionsRunAfterDurableSuccess(t *testing.T) {
	testPublishMethods(t, func() *EventBus { return New(nil) }, func(t *testing.T, bus *EventBus, publish publishFunc) {
		var calls []string
		record := func(name string) func(context.Context, *events.DomainEvent) error {
			return func(context.Context, *events.DomainEvent) error {
				calls = append(calls, name)
				return nil
			}
		}

		bus.Subscribe(testBoundedContext, &testHandler{handle: record("projection-1")})
		bus.SubscribeDurable(testBoundedContext, &testHandler{handle: record("durable-1")})
		bus.Subscribe(testBoundedContext, &testHandler{handle: record("projection-2")})
		bus.SubscribeDurable(testBoundedContext, &testHandler{handle: record("durable-2")})

		if err := publish(context.Background(), newTestEvent()); err != nil {
			t.Fatalf("publish returned an unexpected error: %v", err)
		}

		want := []string{"durable-1", "durable-2", "projection-1", "projection-2"}
		if !reflect.DeepEqual(calls, want) {
			t.Fatalf("handler order = %v, want %v", calls, want)
		}
	})
}

func TestProjectionFailureIsLoggedWithoutErasingDurableSuccess(t *testing.T) {
	projectionErr := errors.New("projection unavailable")
	var logs bytes.Buffer

	testPublishMethods(t, func() *EventBus {
		logs.Reset()
		logger := slog.New(slog.NewTextHandler(&logs, nil))
		return New(logger)
	}, func(t *testing.T, bus *EventBus, publish publishFunc) {
		var durableCalls atomic.Int32
		var laterProjectionCalls atomic.Int32

		bus.SubscribeDurable(testBoundedContext, &testHandler{handle: func(context.Context, *events.DomainEvent) error {
			durableCalls.Add(1)
			return nil
		}})
		bus.Subscribe(testBoundedContext, &testHandler{handle: func(context.Context, *events.DomainEvent) error {
			return projectionErr
		}})
		bus.Subscribe(testBoundedContext, &testHandler{handle: func(context.Context, *events.DomainEvent) error {
			laterProjectionCalls.Add(1)
			return nil
		}})

		if err := publish(context.Background(), newTestEvent()); err != nil {
			t.Fatalf("projection failure escaped as publish error: %v", err)
		}
		if got := durableCalls.Load(); got != 1 {
			t.Fatalf("durable handler ran %d times, want 1", got)
		}
		if got := laterProjectionCalls.Load(); got != 1 {
			t.Fatalf("later projection ran %d times, want 1", got)
		}
		if output := logs.String(); !strings.Contains(output, "error dispatching domain event") || !strings.Contains(output, projectionErr.Error()) {
			t.Fatalf("projection failure is not observable in logs: %q", output)
		}
	})
}

func TestConcurrentPublishesAndSubscriptionsDoNotPanic(t *testing.T) {
	bus := New(nil)
	event := newTestEvent()

	const (
		workers    = 8
		iterations = 100
	)

	start := make(chan struct{})
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			<-start

			projection := &testHandler{}
			durable := &testHandler{}
			for j := 0; j < iterations; j++ {
				bus.Subscribe(testBoundedContext, projection)
				bus.SubscribeDurable(testBoundedContext, durable)
				if err := bus.Publish(context.Background(), event); err != nil {
					errCh <- err
					return
				}
				bus.Unsubscribe(testBoundedContext, projection)
				bus.UnsubscribeDurable(testBoundedContext, durable)
				if err := bus.PublishAsync(context.Background(), event); err != nil {
					errCh <- err
					return
				}
			}
		}()
	}

	close(start)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("concurrent publish returned an unexpected error: %v", err)
	}
}

func TestNilLoggerIsSafe(t *testing.T) {
	bus := New(nil)
	projection := &testHandler{handle: func(context.Context, *events.DomainEvent) error {
		return errors.New("projection failure")
	}}
	durable := &testHandler{}

	bus.Subscribe(testBoundedContext, projection)
	bus.SubscribeDurable(testBoundedContext, durable)
	if err := bus.Publish(context.Background(), newTestEvent()); err != nil {
		t.Fatalf("publish returned an unexpected error: %v", err)
	}
	bus.Unsubscribe(testBoundedContext, projection)
	bus.UnsubscribeDurable(testBoundedContext, durable)
}

func TestUnsubscribeNonComparableHandlersDoesNotPanic(t *testing.T) {
	tests := []struct {
		name    string
		handler events.DomainEventHandler
	}{
		{
			name: "function",
			handler: functionHandler(func(context.Context, *events.DomainEvent) error {
				return nil
			}),
		},
		{
			name:    "comparable type with non-comparable value",
			handler: indirectlyNonComparableHandler{value: []string{"non-comparable"}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			bus := New(nil)
			bus.Subscribe(testBoundedContext, test.handler)
			bus.SubscribeDurable(testBoundedContext, test.handler)
			bus.Unsubscribe(testBoundedContext, test.handler)
			bus.UnsubscribeDurable(testBoundedContext, test.handler)
		})
	}
}
