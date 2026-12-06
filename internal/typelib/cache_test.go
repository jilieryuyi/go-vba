package typelib

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type cacheTestProvider func(context.Context, Identity) (*Library, error)

func (f cacheTestProvider) LoadTypeLibrary(ctx context.Context, identity Identity) (*Library, error) {
	return f(ctx, identity)
}

func TestCachingProviderCachesIsolatedSnapshots(t *testing.T) {
	identity := Identity{GUID: "{CACHE-LIB}", Version: "1", LCID: "0"}
	var calls atomic.Int32
	source := cacheTestProvider(func(context.Context, Identity) (*Library, error) {
		calls.Add(1)
		return sampleLibraryWithIdentity(identity), nil
	})
	cache := NewCachingProvider(source)

	first, err := cache.LoadTypeLibrary(context.Background(), identity)
	if err != nil {
		t.Fatal(err)
	}
	first.Types[0].Name = "CallerMutation"
	second, err := cache.LoadTypeLibrary(context.Background(), identity)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("source calls = %d, want 1", calls.Load())
	}
	if second.Types[0].Name != "IWidget" {
		t.Fatalf("cached snapshot was mutated by caller: %q", second.Types[0].Name)
	}
}

func TestCachingProviderDoesNotCacheErrorsOrInvalidSnapshots(t *testing.T) {
	identity := Identity{GUID: "{CACHE-ERROR}", Version: "1", LCID: "0"}
	var calls atomic.Int32
	sourceErr := errors.New("provider unavailable")
	cache := NewCachingProvider(cacheTestProvider(func(context.Context, Identity) (*Library, error) {
		if calls.Add(1) == 1 {
			return nil, sourceErr
		}
		return &Library{Identity: identity, Name: "valid"}, nil
	}))

	if _, err := cache.LoadTypeLibrary(context.Background(), identity); !errors.Is(err, sourceErr) {
		t.Fatalf("first load error = %v, want source error", err)
	}
	if _, err := cache.LoadTypeLibrary(context.Background(), identity); err != nil {
		t.Fatalf("second load after transient error: %v", err)
	}
	if _, err := cache.LoadTypeLibrary(context.Background(), identity); err != nil {
		t.Fatalf("cached valid load: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("source calls = %d, want 2 (error not cached, success cached)", calls.Load())
	}

	invalidIdentity := Identity{GUID: "{CACHE-INVALID}", Version: "1", LCID: "0"}
	var invalidCalls atomic.Int32
	invalidCache := NewCachingProvider(cacheTestProvider(func(context.Context, Identity) (*Library, error) {
		invalidCalls.Add(1)
		return &Library{Identity: invalidIdentity}, nil
	}))
	for i := 0; i < 2; i++ {
		if _, err := invalidCache.LoadTypeLibrary(context.Background(), invalidIdentity); err == nil {
			t.Fatal("expected invalid snapshot rejection")
		}
	}
	if invalidCalls.Load() != 2 {
		t.Fatalf("invalid snapshot was cached; source calls = %d, want 2", invalidCalls.Load())
	}
}

func TestCachingProviderInvalidateAndClear(t *testing.T) {
	identity := Identity{GUID: "{CACHE-INVALIDATE}", Version: "1", LCID: "0"}
	var calls atomic.Int32
	cache := NewCachingProvider(cacheTestProvider(func(context.Context, Identity) (*Library, error) {
		calls.Add(1)
		return sampleLibraryWithIdentity(identity), nil
	}))
	if _, err := cache.LoadTypeLibrary(context.Background(), identity); err != nil {
		t.Fatal(err)
	}
	cache.Invalidate(identity)
	if _, err := cache.LoadTypeLibrary(context.Background(), identity); err != nil {
		t.Fatal(err)
	}
	cache.Clear()
	if _, err := cache.LoadTypeLibrary(context.Background(), identity); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatalf("source calls = %d, want 3 after initial load and two invalidations", calls.Load())
	}
}

func TestCachingProviderInvalidationWinsAgainstInflightLoad(t *testing.T) {
	identity := Identity{GUID: "{CACHE-INFLIGHT}", Version: "1", LCID: "0"}
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	source := cacheTestProvider(func(context.Context, Identity) (*Library, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return sampleLibraryWithIdentity(identity), nil
	})
	cache := NewCachingProvider(source)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, err := cache.LoadTypeLibrary(context.Background(), identity); err != nil {
			t.Errorf("in-flight load: %v", err)
		}
	}()
	<-started
	cache.Invalidate(identity)
	close(release)
	wg.Wait()

	if _, err := cache.LoadTypeLibrary(context.Background(), identity); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("source calls = %d, want 2 because invalidation must prevent stale publication", calls.Load())
	}
}

func TestCachingProviderConcurrentLoadsReturnIndependentSnapshots(t *testing.T) {
	identity := Identity{GUID: "{CACHE-CONCURRENT}", Version: "1", LCID: "0"}
	cache := NewCachingProvider(cacheTestProvider(func(context.Context, Identity) (*Library, error) {
		return sampleLibraryWithIdentity(identity), nil
	}))

	const workers = 24
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			library, err := cache.LoadTypeLibrary(context.Background(), identity)
			if err != nil {
				t.Errorf("LoadTypeLibrary: %v", err)
				return
			}
			library.Types[0].Name = "mutated"
		}()
	}
	wg.Wait()

	library, err := cache.LoadTypeLibrary(context.Background(), identity)
	if err != nil {
		t.Fatal(err)
	}
	if library.Types[0].Name != "IWidget" {
		t.Fatalf("concurrent caller mutated cached data: %q", library.Types[0].Name)
	}
}

func TestCachingProviderHonorsInvalidInputsAndCancellation(t *testing.T) {
	identity := Identity{GUID: "{CACHE-CONTEXT}", Version: "1", LCID: "0"}
	cache := NewCachingProvider(cacheTestProvider(func(context.Context, Identity) (*Library, error) {
		return sampleLibraryWithIdentity(identity), nil
	}))
	if _, err := cache.LoadTypeLibrary(nil, identity); err == nil {
		t.Fatal("expected nil context error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := cache.LoadTypeLibrary(ctx, identity); err == nil {
		t.Fatal("expected canceled context error")
	}
	if _, err := NewCachingProvider(nil).LoadTypeLibrary(context.Background(), identity); err == nil {
		t.Fatal("expected nil source error")
	}
}

func sampleLibraryWithIdentity(identity Identity) *Library {
	library := sampleLibrary()
	library.Identity = identity
	return library
}


func TestCachingProviderCoalescesConcurrentMisses(t *testing.T) {
	identity := Identity{GUID: "{CACHE-SINGLE-FLIGHT}", Version: "1", LCID: "0"}
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	var startOnce sync.Once
	source := cacheTestProvider(func(context.Context, Identity) (*Library, error) {
		calls.Add(1)
		startOnce.Do(func() { close(started) })
		<-release
		return sampleLibraryWithIdentity(identity), nil
	})
	cache := NewCachingProvider(source)

	const workers = 16
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			library, err := cache.LoadTypeLibrary(context.Background(), identity)
			if err != nil {
				t.Errorf("LoadTypeLibrary: %v", err)
				return
			}
			library.Types[0].Name = "caller-local"
		}()
	}
	<-started

	key := identity.Key()
	deadline := time.After(5 * time.Second)
	for {
		cache.mu.Lock()
		flight := cache.flights[key]
		joined := 0
		if flight != nil {
			joined = flight.waiters
		}
		cache.mu.Unlock()
		if joined == workers-1 {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("only %d of %d callers joined the in-flight load", joined, workers-1)
		default:
			runtime.Gosched()
		}
	}
	close(release)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("source calls = %d, want 1 for %d concurrent misses", got, workers)
	}
	library, err := cache.LoadTypeLibrary(context.Background(), identity)
	if err != nil {
		t.Fatal(err)
	}
	if library.Types[0].Name != "IWidget" {
		t.Fatalf("coalesced caller mutated shared cache snapshot: %q", library.Types[0].Name)
	}
}


func TestCachingProviderWaiterCancellationDoesNotCancelLeader(t *testing.T) {
	identity := Identity{GUID: "{CACHE-WAITER-CANCEL}", Version: "1", LCID: "0"}
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	var startOnce sync.Once
	source := cacheTestProvider(func(context.Context, Identity) (*Library, error) {
		calls.Add(1)
		startOnce.Do(func() { close(started) })
		<-release
		return sampleLibraryWithIdentity(identity), nil
	})
	cache := NewCachingProvider(source)

	leaderDone := make(chan error, 1)
	go func() {
		_, err := cache.LoadTypeLibrary(context.Background(), identity)
		leaderDone <- err
	}()
	<-started

	waiterCtx, cancelWaiter := context.WithCancel(context.Background())
	waiterDone := make(chan error, 1)
	go func() {
		_, err := cache.LoadTypeLibrary(waiterCtx, identity)
		waiterDone <- err
	}()
	deadline := time.After(5 * time.Second)
	for {
		cache.mu.Lock()
		flight := cache.flights[identity.Key()]
		joined := 0
		if flight != nil {
			joined = flight.waiters
		}
		cache.mu.Unlock()
		if joined == 1 {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("waiter did not join leader's in-flight load")
		default:
			runtime.Gosched()
		}
	}

	cancelWaiter()
	if err := <-waiterDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("waiter error = %v, want context.Canceled", err)
	}
	close(release)
	if err := <-leaderDone; err != nil {
		t.Fatalf("leader load was canceled by waiter: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("source calls = %d, want 1", got)
	}
	if _, err := cache.LoadTypeLibrary(context.Background(), identity); err != nil {
		t.Fatalf("cached result after waiter cancellation: %v", err)
	}
}
