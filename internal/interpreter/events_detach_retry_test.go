package interpreter

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDetachWithEventsContinuesAndRetriesOnlyFailedUnsubscribers(t *testing.T) {
	panicCause := errors.New("host unsubscribe panic")
	panicCalls := 0
	successCalls := 0
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					panicCalls++
					if panicCalls == 1 {
						panic(panicCause)
					}
				},
				func() {
					successCalls++
				},
			},
		},
		withEventsGeneration: map[string]uint64{"source": 12},
	}

	firstErr := instance.detachWithEvents()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first detach error = %v, want original panic cause", firstErr)
	}
	if panicCalls != 1 || successCalls != 1 {
		t.Fatalf("first detach calls: panicking=%d successful=%d, want 1/1",
			panicCalls, successCalls)
	}
	if instance.withEventsGenerationMatches("source", 12) {
		t.Fatal("event generation remained active after detach began")
	}
	if got := len(instance.withEventsUnsubs["source"]); got != 1 {
		t.Fatalf("retained unsubscribe callbacks = %d, want only the failed callback", got)
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("retry detach: %v", err)
	}
	if panicCalls != 2 || successCalls != 1 {
		t.Fatalf("retry calls: panicking=%d successful=%d, want 2/1",
			panicCalls, successCalls)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("unsubscribe callbacks after retry = %v, want none", instance.withEventsUnsubs)
	}
	if instance.withEventsGeneration["source"] != 13 {
		t.Fatalf("generation after retry = %d, want 13 (no duplicate invalidation)",
			instance.withEventsGeneration["source"])
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("repeated detach: %v", err)
	}
	if panicCalls != 2 || successCalls != 1 {
		t.Fatalf("repeated detach duplicated callbacks: panicking=%d successful=%d",
			panicCalls, successCalls)
	}
}

func TestWithEventsRollbackRetainsOnlyFailedUnsubscribers(t *testing.T) {
	panicCause := errors.New("rollback unsubscribe panic")
	panicCalls := 0
	successCalls := 0
	instance := &classInstance{
		listeners:            make(map[string]map[uint64]EventHandler),
		withEventsUnsubs:     make(map[string][]func()),
		withEventsGeneration: make(map[string]uint64),
	}

	err := instance.rollbackWithEventsSubscriptions("source", []func(){
		func() {
			panicCalls++
			if panicCalls == 1 {
				panic(panicCause)
			}
		},
		func() { successCalls++ },
	})
	if !errors.Is(err, panicCause) {
		t.Fatalf("rollback error = %v, want original panic cause", err)
	}
	if panicCalls != 1 || successCalls != 1 {
		t.Fatalf("rollback calls = %d/%d, want 1/1", panicCalls, successCalls)
	}
	if got := len(instance.withEventsUnsubs["source"]); got != 1 {
		t.Fatalf("retained rollback callbacks = %d, want only failed callback", got)
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("retry retained rollback: %v", err)
	}
	if panicCalls != 2 || successCalls != 1 {
		t.Fatalf("retry calls = %d/%d, want 2/1", panicCalls, successCalls)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("pending rollback callbacks after retry = %v, want none", instance.withEventsUnsubs)
	}
}

func TestWithEventsRollbackKeepsCommittedSubscriptionsWhenOldCleanupFails(t *testing.T) {
	panicCause := errors.New("old source unsubscribe panic")
	oldCalls := 0
	newCalls := 0
	instance := &classInstance{
		listeners:            make(map[string]map[uint64]EventHandler),
		withEventsUnsubs:     make(map[string][]func()),
		withEventsGeneration: make(map[string]uint64),
	}
	newSubscription := func() { newCalls++ }
	instance.withEventsUnsubs["source"] = []func(){newSubscription}

	err := instance.rollbackWithEventsSubscriptions("source", []func(){
		func() {
			oldCalls++
			if oldCalls == 1 {
				panic(panicCause)
			}
		},
	})
	if !errors.Is(err, panicCause) {
		t.Fatalf("old subscription cleanup error = %v, want original panic", err)
	}
	pending := instance.withEventsUnsubs["source"]
	if len(pending) != 2 {
		t.Fatalf("pending callbacks after old cleanup failure = %d, want new active + old failed", len(pending))
	}

	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("detach after committed replacement: %v", err)
	}
	if oldCalls != 2 {
		t.Fatalf("old unsubscribe calls = %d, want 2", oldCalls)
	}
	if newCalls != 1 {
		t.Fatalf("new unsubscribe calls = %d, want 1", newCalls)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("pending subscriptions after detach = %v, want empty", instance.withEventsUnsubs)
	}
}

func TestRollbackFailureAfterDetachSnapshotIsImmediatelyRetried(t *testing.T) {
	lateCleanupCalls := 0
	lateCleanup := func() {
		lateCleanupCalls++
		if lateCleanupCalls == 1 {
			panic(errors.New("late rollback cleanup transient failure"))
		}
	}
	var rollbackErr error
	var instance *classInstance
	instance = &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					// detachWithEvents has already taken its cleanup snapshot
					// before invoking this adapter callback.
					rollbackErr = instanceRollback(instance, lateCleanup)
				},
			},
		},
		withEventsGeneration: make(map[string]uint64),
	}
	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("detach with reentrant rollback: %v", err)
	}
	if rollbackErr == nil || !errors.Is(rollbackErr, ErrObjectDisposed) && !containsErrorText(rollbackErr, "late rollback cleanup transient failure") {
		t.Fatalf("rollback error = %v, want recorded transient cleanup failure", rollbackErr)
	}
	if lateCleanupCalls != 2 {
		t.Fatalf("late cleanup calls = %d, want immediate retry after disposal snapshot", lateCleanupCalls)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("late cleanup obligations remained after detach = %v", instance.withEventsUnsubs)
	}
}

func instanceRollback(instance *classInstance, cleanup func()) error {
	return instance.rollbackWithEventsSubscriptions("source", []func(){cleanup})
}

func containsErrorText(err error, text string) bool {
	return err != nil && strings.Contains(err.Error(), text)
}

func TestConcurrentRollbackAfterDetachSnapshotDoesNotStrandCleanup(t *testing.T) {
	entered := make(chan struct{})
	releaseDetach := make(chan struct{})
	rollbackDone := make(chan error, 1)
	detachDone := make(chan error, 1)
	var once sync.Once
	lateCalls := 0
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					once.Do(func() { close(entered) })
					<-releaseDetach
				},
			},
		},
		withEventsGeneration: make(map[string]uint64),
	}

	go func() { detachDone <- instance.detachWithEvents() }()
	<-entered
	go func() {
		rollbackDone <- instance.rollbackWithEventsSubscriptions("source", []func(){
			func() {
				lateCalls++
				if lateCalls == 1 {
					panic(errors.New("transient concurrent cleanup failure"))
				}
			},
		})
	}()

	rollbackErr := <-rollbackDone
	if rollbackErr == nil || !strings.Contains(rollbackErr.Error(), "transient concurrent cleanup failure") {
		close(releaseDetach)
		<-detachDone
		t.Fatalf("concurrent rollback error = %v, want transient cleanup failure", rollbackErr)
	}
	close(releaseDetach)
	if err := <-detachDone; err != nil {
		t.Fatalf("outer detach: %v", err)
	}
	if lateCalls != 2 {
		t.Fatalf("late cleanup attempts = %d, want 2", lateCalls)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("cleanup obligations stranded after concurrent detach = %v", instance.withEventsUnsubs)
	}
}


// Field names are stored in a map, but adapter unsubscribe callbacks are
// externally observable. Disposal must invoke them in stable key order.
func TestDetachWithEventsUsesDeterministicFieldOrder(t *testing.T) {
	var calls []string
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: map[string][]func(){
			"zeta":  {func() { calls = append(calls, "zeta-1") }, func() { calls = append(calls, "zeta-2") }},
			"alpha": {func() { calls = append(calls, "alpha-1") }},
			"mu":    {func() { calls = append(calls, "mu-1") }},
		},
		withEventsGeneration: make(map[string]uint64),
	}
	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("detach WithEvents: %v", err)
	}
	want := []string{"alpha-1", "mu-1", "zeta-1", "zeta-2"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("unsubscribe order = %v, want %v", calls, want)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("pending unsubscribers after successful detach = %v, want none", instance.withEventsUnsubs)
	}
}


func TestConcurrentRollbackPublicationsAreAllRetriedByActiveDetach(t *testing.T) {
	const obligations = 24
	entered := make(chan struct{})
	release := make(chan struct{})
	detachDone := make(chan error, 1)
	var enteredOnce sync.Once
	instance := &classInstance{
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: map[string][]func(){
			"initial": {
				func() {
					enteredOnce.Do(func() { close(entered) })
					<-release
				},
			},
		},
		withEventsGeneration: make(map[string]uint64),
	}

	go func() { detachDone <- instance.detachWithEvents() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("initial unsubscribe did not enter")
	}

	var attempts [obligations]atomic.Int32
	var group sync.WaitGroup
	errs := make(chan error, obligations)
	group.Add(obligations)
	for i := 0; i < obligations; i++ {
		i := i
		go func() {
			defer group.Done()
			err := instance.rollbackWithEventsSubscriptions("late", []func(){func() {
				if attempts[i].Add(1) == 1 {
					panic(errors.New("transient rollback cleanup"))
				}
			}})
			errs <- err
		}()
	}
	group.Wait()
	close(errs)
	for err := range errs {
		if err == nil || !strings.Contains(err.Error(), "transient rollback cleanup") {
			close(release)
			<-detachDone
			t.Fatalf("rollback result = %v, want retained transient failure", err)
		}
	}

	close(release)
	select {
	case err := <-detachDone:
		if err != nil {
			t.Fatalf("active detach after concurrent publications: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active detach did not consume concurrent cleanup publications")
	}

	for i := 0; i < obligations; i++ {
		if got := attempts[i].Load(); got != 2 {
			t.Fatalf("late cleanup %d attempts = %d, want 2", i, got)
		}
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("pending cleanup obligations after active detach = %d, want 0", len(instance.withEventsUnsubs))
	}
}
