package interpreter

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type leaseAwareHostReference struct {
	identity string
	value runtime.Variant
	events *[]string
	held int
	writes int
	writeErrAt map[int]error
	acquireErr error
	acquirePanic any
	releaseErr error
}

func (r *leaseAwareHostReference) Read() (runtime.Variant, error) {
	*r.events = append(*r.events, "read:"+r.identity)
	return r.value.Clone(), nil
}

func (r *leaseAwareHostReference) Write(value runtime.Variant) error {
	if r.held != 1 {
		return errors.New("Host reference write occurred without its invocation lease")
	}
	*r.events = append(*r.events, "write:"+r.identity)
	r.writes++
	if err := r.writeErrAt[r.writes]; err != nil {
		return err
	}
	r.value = value.Clone()
	return nil
}

func (r *leaseAwareHostReference) ArgumentReferenceIdentity() string { return r.identity }

func (r *leaseAwareHostReference) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:"+r.identity)
	if r.acquirePanic != nil {
		panic(r.acquirePanic)
	}
	if r.acquireErr != nil {
		return nil, r.acquireErr
	}
	r.held++
	return func() error {
		*r.events = append(*r.events, "release:"+r.identity)
		r.held--
		return r.releaseErr
	}, nil
}


type panicOnReleaseLeaseReference struct {
	identity string
	value runtime.Variant
	events *[]string
	held int
	releasePanic any
}

func (r *panicOnReleaseLeaseReference) ArgumentReferenceIdentity() string { return r.identity }
func (r *panicOnReleaseLeaseReference) Read() (runtime.Variant, error) {
	*r.events = append(*r.events, "read:"+r.identity)
	return r.value.Clone(), nil
}
func (r *panicOnReleaseLeaseReference) Write(value runtime.Variant) error {
	if r.held != 1 {
		return fmt.Errorf("write %s without lease", r.identity)
	}
	r.value = value.Clone()
	*r.events = append(*r.events, "write:"+r.identity)
	return nil
}
func (r *panicOnReleaseLeaseReference) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:"+r.identity)
	r.held++
	return func() error {
		*r.events = append(*r.events, "release:"+r.identity)
		r.held--
		if r.releasePanic != nil {
			panic(r.releasePanic)
		}
		return nil
	}, nil
}

func TestHostProcedureContinuesReleasingLeasesAfterReleasePanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseReleasePanicContinues",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1: second = second + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	events := []string{}
	releasePanic := errors.New("second lease release panic")
	first := &panicOnReleaseLeaseReference{
		identity: "a-first", value: runtime.Long(1), events: &events,
	}
	second := &panicOnReleaseLeaseReference{
		identity: "z-second", value: runtime.Long(2), events: &events, releasePanic: releasePanic,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseReleasePanicContinues", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected lease release panic to be reported")
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) {
		t.Fatalf("error = %T, want *HostArgumentLeaseReleaseError: %v", err, err)
	}
	if !releaseErr.WritesCommitted {
		t.Fatal("release panic after successful write-back must report committed writes")
	}
	if !strings.Contains(err.Error(), "Host lease release panicked") {
		t.Fatalf("error = %v, want converted lease release panic", err)
	}
	want := []string{
		"acquire:a-first", "acquire:z-second",
		"read:a-first", "read:z-second",
		"write:a-first", "write:z-second",
		"release:z-second", "release:a-first",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("held lease counts = %d/%d, want 0/0", first.held, second.held)
	}
	if got, _ := first.value.Int64(); got != 2 {
		t.Fatalf("first committed value = %d, want 2", got)
	}
	if got, _ := second.value.Int64(); got != 3 {
		t.Fatalf("second committed value = %d, want 3", got)
	}
	if !errors.Is(err, releasePanic) {
		t.Fatalf("error chain does not preserve panic cause %q: %v", releasePanic, err)
	}
}

func TestHostProcedureAcquiresLeasesInStableOrderAndHoldsThroughWriteback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseStableOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: second = second + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	events := []string{}
	first := &leaseAwareHostReference{identity: "z-location", value: runtime.Long(1), events: &events}
	second := &leaseAwareHostReference{identity: "a-location", value: runtime.Long(2), events: &events}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseStableOrder", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	want := []string{
		"acquire:a-location", "acquire:z-location",
		"read:z-location", "read:a-location",
		"write:z-location", "write:a-location",
		"release:z-location", "release:a-location",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("lease counts after invocation = %d/%d, want 0/0", first.held, second.held)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first value = %d, want 11", got)
	}
	if got, _ := second.value.Int64(); got != 22 {
		t.Fatalf("second value = %d, want 22", got)
	}
}

func TestHostProcedureReleasesPreviouslyAcquiredLeaseWhenAcquireFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseAcquireFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1: second = second + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	events := []string{}
	acquireFailure := errors.New("second lease unavailable")
	cleanupFailure := errors.New("first lease cleanup failed")
	first := &leaseAwareHostReference{identity: "a-location", value: runtime.Long(1), events: &events, releaseErr: cleanupFailure}
	second := &leaseAwareHostReference{identity: "z-location", value: runtime.Long(2), events: &events, acquireErr: acquireFailure}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseAcquireFailure", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if !errors.Is(err, acquireFailure) {
		t.Fatalf("error = %v, want acquire failure", err)
	}
	if !errors.Is(err, cleanupFailure) {
		t.Fatalf("error = %v, want acquired-lease cleanup failure too", err)
	}
	var acquireErr *HostArgumentLeaseAcquireError
	if !errors.As(err, &acquireErr) {
		t.Fatalf("error = %T, want *HostArgumentLeaseAcquireError", err)
	}
	if acquireErr.Key != "identity:z-location" {
		t.Fatalf("failed acquisition key = %q, want identity:z-location", acquireErr.Key)
	}
	if !errors.Is(acquireErr.CleanupError, cleanupFailure) {
		t.Fatalf("cleanup error = %v, want cleanup failure", acquireErr.CleanupError)
	}
	want := []string{"acquire:a-location", "acquire:z-location", "release:a-location"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("lease counts after failed acquire = %d/%d, want 0/0", first.held, second.held)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatal("Host writes occurred after lease acquisition failed")
	}
}

func TestHostProcedureAcquiresOneLeaseForAliasedByRefLocation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1: second = second + 2"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	events := []string{}
	shared := &leaseAwareHostReference{identity: "shared-location", value: runtime.Long(1), events: &events}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseAlias", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: shared},
		{Value: runtime.Empty(), Reference: shared},
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	want := []string{"acquire:shared-location", "read:shared-location", "write:shared-location", "release:shared-location"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if got, _ := shared.value.Int64(); got != 4 {
		t.Fatalf("aliased value = %d, want 4", got)
	}
	if shared.writes != 1 || shared.held != 0 {
		t.Fatalf("writes/held = %d/%d, want 1/0", shared.writes, shared.held)
	}
}

func TestHostProcedureReportsLeaseReleaseFailureAfterCommit(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseReleaseFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "versioned", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "leased", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("0")},
			}, nil, "versioned = versioned + 1: leased = leased + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	events := []string{}
	releaseFailure := errors.New("release failed")
	reference := &leaseAwareHostReference{
		identity: "release-location", value: runtime.Long(1), events: &events, releaseErr: releaseFailure,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseReleaseFailure", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, releaseFailure) {
		t.Fatalf("error = %v, want release failure", err)
	}
	var leaseReleaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &leaseReleaseErr) {
		t.Fatalf("error = %T, want *HostArgumentLeaseReleaseError", err)
	}
	if !leaseReleaseErr.WritesCommitted {
		t.Fatal("lease release error must report that Host writes were already committed")
	}
	if !errors.Is(leaseReleaseErr, releaseFailure) {
		t.Fatalf("typed lease release error does not unwrap cause: %v", leaseReleaseErr)
	}
	if got, _ := reference.value.Int64(); got != 2 {
		t.Fatalf("committed value = %d, want 2 despite release error", got)
	}
	if reference.held != 0 {
		t.Fatalf("lease held count = %d, want 0", reference.held)
	}
}

type mutexBackedHostReference struct {
	mu sync.Mutex
	value int64
}

func (r *mutexBackedHostReference) Read() (runtime.Variant, error) {
	return runtime.Long(int32(r.value)), nil
}

func (r *mutexBackedHostReference) Write(value runtime.Variant) error {
	n, err := value.Int64()
	if err != nil {
		return err
	}
	r.value = n
	return nil
}

func (r *mutexBackedHostReference) ArgumentReferenceIdentity() string {
	return "shared-counter"
}

func (r *mutexBackedHostReference) AcquireArgumentLease() (func() error, error) {
	r.mu.Lock()
	return func() error {
		r.mu.Unlock()
		return nil
	}, nil
}

type mutexBackedHostLocationAlias struct {
	target *mutexBackedHostReference
}

func (r *mutexBackedHostLocationAlias) Read() (runtime.Variant, error) {
	return runtime.Long(int32(r.target.value)), nil
}

func (r *mutexBackedHostLocationAlias) Write(value runtime.Variant) error {
	n, err := value.Int64()
	if err != nil {
		return err
	}
	r.target.value = n
	return nil
}

func (r *mutexBackedHostLocationAlias) ArgumentReferenceIdentity() string {
	return "shared-counter"
}

type mutexBackedHostLocationLeaseAlias struct {
	*mutexBackedHostLocationAlias
}

func (r *mutexBackedHostLocationLeaseAlias) AcquireArgumentLease() (func() error, error) {
	r.target.mu.Lock()
	return func() error {
		r.target.mu.Unlock()
		return nil
	}, nil
}

func TestHostProcedureLeaseProtectsLocationWhenOnlyAliasProvidesLease(t *testing.T) {
	const workers = 4
	const iterations = 50

	shared := &mutexBackedHostReference{}
	legacyAlias := &mutexBackedHostLocationAlias{target: shared}
	leaseAlias := &mutexBackedHostLocationLeaseAlias{mutexBackedHostLocationAlias: &mutexBackedHostLocationAlias{target: shared}}
	contexts := make([]*EvaluationContext, workers)
	for i := range contexts {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		module := &ast.Module{
			Name: "ConcurrentHostAliasCounter",
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				procedure("Increment", ast.SubProcedure, []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				}, nil, "first = first + 1: second = second + 1"),
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register module for worker %d: %v", i, err)
		}
		contexts[i] = ctx
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for _, ctx := range contexts {
		wg.Add(1)
		go func(ctx *EvaluationContext) {
			defer wg.Done()
			<-start
			for i := 0; i < iterations; i++ {
				_, _, err := ctx.InvokePublicProcedureWithHostArguments(
					"ConcurrentHostAliasCounter", "Increment",
					[]HostCallArgument{
						{Value: runtime.Empty(), Reference: legacyAlias},
						{Value: runtime.Empty(), Reference: leaseAlias},
					},
				)
				if err != nil {
					errs <- err
					return
				}
			}
		}(ctx)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent aliased invocation: %v", err)
	}
	want := int64(workers * iterations * 2)
	if shared.value != want {
		t.Fatalf("shared counter = %d, want %d; lease supplied only by second alias", shared.value, want)
	}
}

func TestHostProcedureLeasePreventsLostUpdatesAcrossIndependentContexts(t *testing.T) {
	const workers = 4
	const iterations = 50

	shared := &mutexBackedHostReference{}
	contexts := make([]*EvaluationContext, workers)
	for i := range contexts {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		module := &ast.Module{
			Name: "ConcurrentHostCounter",
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				procedure("Increment", ast.SubProcedure, []*ast.Parameter{
					{Name: "counter", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				}, nil, "counter = counter + 1"),
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register module for worker %d: %v", i, err)
		}
		contexts[i] = ctx
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for _, ctx := range contexts {
		wg.Add(1)
		go func(ctx *EvaluationContext) {
			defer wg.Done()
			<-start
			for i := 0; i < iterations; i++ {
				_, _, err := ctx.InvokePublicProcedureWithHostArguments(
					"ConcurrentHostCounter", "Increment",
					[]HostCallArgument{{Value: runtime.Empty(), Reference: shared}},
				)
				if err != nil {
					errs <- err
					return
				}
			}
		}(ctx)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent invocation: %v", err)
	}
	want := int64(workers * iterations)
	if shared.value != want {
		t.Fatalf("shared counter = %d, want %d (lost update)", shared.value, want)
	}
}

type legacyHostArgumentReference struct{}

func (legacyHostArgumentReference) Read() (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func (legacyHostArgumentReference) Write(runtime.Variant) error { return nil }

func TestAcquireHostArgumentLeaseUsesLeaseCapableAliasWrapper(t *testing.T) {
	events := []string{}
	leased := &leaseAwareHostReference{identity: "same-location", value: runtime.Long(1), events: &events}
	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "identity:same-location", reference: legacyHostArgumentReference{}},
		{key: "identity:same-location", reference: leased},
	})
	if err != nil {
		t.Fatalf("acquire leases: %v", err)
	}
	if leased.held != 1 {
		t.Fatalf("lease held = %d, want 1", leased.held)
	}
	if err := release(); err != nil {
		t.Fatalf("release leases: %v", err)
	}
	if leased.held != 0 {
		t.Fatalf("lease held after release = %d, want 0", leased.held)
	}
	want := []string{"acquire:same-location", "release:same-location"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

func TestAcquireHostArgumentLeasesReleasePanicIsReported(t *testing.T) {
	request := hostArgumentLeaseRequest{key: "identity:panic-release", reference: &panicReleaseHostReference{}}
	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{request})
	if err != nil {
		t.Fatalf("acquire leases: %v", err)
	}
	err = release()
	if err == nil {
		t.Fatal("expected release panic to be converted to an error")
	}
}

type panicReleaseHostReference struct{}

func (*panicReleaseHostReference) Read() (runtime.Variant, error) { return runtime.Empty(), nil }
func (*panicReleaseHostReference) Write(runtime.Variant) error { return nil }
func (*panicReleaseHostReference) AcquireArgumentLease() (func() error, error) {
	return func() error { panic("release exploded") }, nil
}

type panicAcquireHostReference struct {
	events *[]string
}

func (*panicAcquireHostReference) Read() (runtime.Variant, error) { return runtime.Empty(), nil }
func (*panicAcquireHostReference) Write(runtime.Variant) error { return nil }
func (*panicAcquireHostReference) AcquireArgumentLease() (func() error, error) {
	panic("acquire exploded")
}

func TestAcquireHostArgumentLeasesReleaseEarlierLeaseWhenLaterAcquirePanics(t *testing.T) {
	events := []string{}
	first := &leaseAwareHostReference{identity: "a-location", value: runtime.Long(1), events: &events}
	requests := []hostArgumentLeaseRequest{
		{key: "identity:a-location", reference: first},
		{key: "identity:z-location", reference: &panicAcquireHostReference{}},
	}
	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("expected acquire panic to propagate")
			}
		}()
		_, _ = acquireHostArgumentLeases(requests)
	}()
	if first.held != 0 {
		t.Fatalf("earlier lease remains held after acquire panic: %d", first.held)
	}
	want := []string{"acquire:a-location", "release:a-location"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

type nilReleaseHostReference struct { events *[]string }
func (*nilReleaseHostReference) Read() (runtime.Variant, error) { return runtime.Empty(), nil }
func (*nilReleaseHostReference) Write(runtime.Variant) error { return nil }
func (*nilReleaseHostReference) ArgumentReferenceIdentity() string { return "z-nil-release" }
func (r *nilReleaseHostReference) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:nil-release")
	return nil, nil
}

type blockingLeaseHostReference struct {
	mu sync.Mutex
	value runtime.Variant
	entered chan<- struct{}
	proceed <-chan struct{}
}

func (r *blockingLeaseHostReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingLeaseHostReference) Write(value runtime.Variant) error {
	r.value = value.Clone()
	return nil
}

func (r *blockingLeaseHostReference) AcquireArgumentLease() (func() error, error) {
	r.mu.Lock()
	r.entered <- struct{}{}
	<-r.proceed
	return func() error {
		r.mu.Unlock()
		return nil
	}, nil
}

func TestHostProcedureAllowsIndependentHostLocationsToAcquireLeasesInParallel(t *testing.T) {
	entered := make(chan struct{}, 2)
	proceed := make(chan struct{})
	makeContext := func() *EvaluationContext {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		module := &ast.Module{
			Name: "IndependentHostLocation",
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				procedure("Increment", ast.SubProcedure, []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				}, nil, "value = value + 1"),
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		return ctx
	}
	first := &blockingLeaseHostReference{value: runtime.Long(1), entered: entered, proceed: proceed}
	second := &blockingLeaseHostReference{value: runtime.Long(10), entered: entered, proceed: proceed}
	contexts := []*EvaluationContext{makeContext(), makeContext()}
	refs := []*blockingLeaseHostReference{first, second}
	errs := make(chan error, 2)
	for i := range contexts {
		go func(ctx *EvaluationContext, ref *blockingLeaseHostReference) {
			_, _, err := ctx.InvokePublicProcedureWithHostArguments(
				"IndependentHostLocation", "Increment",
				[]HostCallArgument{{Value: runtime.Empty(), Reference: ref}},
			)
			errs <- err
		}(contexts[i], refs[i])
	}

	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			close(proceed)
			t.Fatal("independent Host locations were serialized by a global lock")
		}
	}
	close(proceed)
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("invoke %d: %v", i, err)
		}
	}
	if got, _ := first.value.Int64(); got != 2 {
		t.Fatalf("first location = %d, want 2", got)
	}
	if got, _ := second.value.Int64(); got != 11 {
		t.Fatalf("second location = %d, want 11", got)
	}
}

func TestAcquireHostArgumentLeasesAggregatesMultipleReleaseFailures(t *testing.T) {
	events := []string{}
	firstErr := errors.New("first release failed")
	secondErr := errors.New("second release failed")
	first := &leaseAwareHostReference{identity: "a-location", value: runtime.Long(1), events: &events, releaseErr: firstErr}
	second := &leaseAwareHostReference{identity: "z-location", value: runtime.Long(2), events: &events, releaseErr: secondErr}
	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "identity:z-location", reference: second},
		{key: "identity:a-location", reference: first},
	})
	if err != nil {
		t.Fatalf("acquire leases: %v", err)
	}
	err = release()
	if !errors.Is(err, firstErr) || !errors.Is(err, secondErr) {
		t.Fatalf("release error = %v, want both release failures", err)
	}
	want := []string{"acquire:a-location", "acquire:z-location", "release:z-location", "release:a-location"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("leases still held: %d/%d", first.held, second.held)
	}
}

type panicReadLeaseHostReference struct {
	identity   string
	panicValue any
	releaseErr error
	held       int
	writes     int
	reads      int
}

func (r *panicReadLeaseHostReference) Read() (runtime.Variant, error) {
	r.reads++
	panic(r.panicValue)
}

func (r *panicReadLeaseHostReference) Write(runtime.Variant) error {
	r.writes++
	return nil
}

func (r *panicReadLeaseHostReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *panicReadLeaseHostReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.held--
		return r.releaseErr
	}, nil
}

func TestHostProcedureReleasesLeaseWhenHostReadPanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseReadPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	reference := &panicReadLeaseHostReference{panicValue: "Host Read exploded"}
	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("expected Host Read panic to propagate")
			}
		}()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments("HostLeaseReadPanic", "Mutate", []HostCallArgument{
			{Value: runtime.Empty(), Reference: reference},
		})
	}()
	if reference.held != 0 {
		t.Fatalf("lease remains held after Host Read panic: %d", reference.held)
	}
}


type versionedHostArgumentReference struct {
	value runtime.Variant
	version uint64
	writes int
	externalUpdateBeforeCompare bool
	compareCalls int
	externalUpdateOnCall int
	emptyReadVersion bool
	emptyWriteVersion bool
	emptyWriteOnCall int
	compareError error
}

func (r *versionedHostArgumentReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *versionedHostArgumentReference) Write(value runtime.Variant) error {
	r.value = value.Clone()
	r.version++
	r.writes++
	return nil
}

func (r *versionedHostArgumentReference) ReadWithVersion() (runtime.Variant, string, error) {
	version := fmt.Sprintf("%d", r.version)
	if r.emptyReadVersion { version = "" }
	return r.value.Clone(), version, nil
}

func (r *versionedHostArgumentReference) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	r.compareCalls++
	if r.compareError != nil { return "", r.compareError }
	if r.externalUpdateBeforeCompare || (r.externalUpdateOnCall > 0 && r.compareCalls == r.externalUpdateOnCall) {
		r.externalUpdateBeforeCompare = false
		r.value = runtime.Long(99)
		r.version++
	}
	if expected != fmt.Sprintf("%d", r.version) {
		return "", ErrHostArgumentVersionConflict
	}
	r.value = value.Clone()
	r.version++
	r.writes++
	if r.emptyWriteVersion || (r.emptyWriteOnCall > 0 && r.compareCalls == r.emptyWriteOnCall) { return "", nil }
	return fmt.Sprintf("%d", r.version), nil
}

func TestHostProcedureVersionedReferenceCommitsWithVersionToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostVersionedCommit",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	reference := &versionedHostArgumentReference{value: runtime.Long(4)}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostVersionedCommit", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil { t.Fatalf("invoke: %v", err) }
	if got, _ := reference.value.Int64(); got != 5 { t.Fatalf("value = %d, want 5", got) }
	if reference.version != 1 || reference.writes != 1 { t.Fatalf("version/writes = %d/%d, want 1/1", reference.version, reference.writes) }
}

func TestHostProcedureVersionConflictDoesNotOverwriteExternalUpdate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostVersionedConflict",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	reference := &versionedHostArgumentReference{
		value: runtime.Long(4),
		externalUpdateBeforeCompare: true,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostVersionedConflict", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, ErrHostArgumentVersionConflict) {
		t.Fatalf("invoke error = %v, want version conflict", err)
	}
	if got, _ := reference.value.Int64(); got != 99 {
		t.Fatalf("value = %d, want preserved external value 99", got)
	}
	if reference.version != 1 {
		t.Fatalf("version = %d, want 1 (external update only)", reference.version)
	}
}


func TestHostProcedureVersionedRollbackConflictPreservesExternalUpdate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostVersionedRollbackConflict",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "left = left + 1\nright = right + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	left := &versionedHostArgumentReference{value: runtime.Long(10), externalUpdateOnCall: 2}
	right := &versionedHostArgumentReference{value: runtime.Long(20), externalUpdateOnCall: 1}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostVersionedRollbackConflict", "MutateBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: left},
		{Value: runtime.Empty(), Reference: right},
	})
	if !errors.Is(err, ErrHostArgumentVersionConflict) {
		t.Fatalf("invoke error = %v, want version conflict", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) {
		t.Fatalf("invoke error type = %T, want *HostArgumentWriteError", err)
	}
	if !writeFailure.StorageMayBeInconsistent() {
		t.Fatal("expected rollback conflict to report potentially inconsistent Host state")
	}
	if len(writeFailure.RollbackErrors) != 1 || writeFailure.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one conflict for argument 1", writeFailure.RollbackErrors)
	}
	if got, _ := left.value.Int64(); got != 99 {
		t.Fatalf("left value = %d, want preserved external value 99", got)
	}
	if got, _ := right.value.Int64(); got != 99 {
		t.Fatalf("right value = %d, want preserved external value 99", got)
	}
}


type legacyAliasHostArgumentReference struct {
	identity string
	target *versionedHostArgumentReference
}

func (r *legacyAliasHostArgumentReference) Read() (runtime.Variant, error) {
	return r.target.Read()
}
func (r *legacyAliasHostArgumentReference) Write(value runtime.Variant) error {
	return r.target.Write(value)
}
func (r *legacyAliasHostArgumentReference) ArgumentReferenceIdentity() string {
	return r.identity
}

// identifiedVersionedHostArgumentReference adds a location identity to a
// versioned reference so a legacy alias view of the same storage can be
// reconciled with the versioned capability.
type identifiedVersionedHostArgumentReference struct {
	*versionedHostArgumentReference
	identity string
}

func (r *identifiedVersionedHostArgumentReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func TestHostProcedureFindsVersionedCapabilityOnAliasedReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostVersionedAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "left = left + 1\nright = right + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	target := &identifiedVersionedHostArgumentReference{
		versionedHostArgumentReference: &versionedHostArgumentReference{value: runtime.Long(4)},
		identity:                       "shared-location",
	}
	legacyView := &legacyAliasHostArgumentReference{identity: "shared-location", target: target.versionedHostArgumentReference}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostVersionedAlias", "MutateBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: legacyView},
		{Value: runtime.Empty(), Reference: target},
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if got, _ := target.value.Int64(); got != 6 {
		t.Fatalf("shared value = %d, want 6", got)
	}
	if target.version != 1 || target.writes != 1 {
		t.Fatalf("version/writes = %d/%d, want 1/1", target.version, target.writes)
	}
}


func TestHostProcedureRejectsEmptyInitialVersionToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostEmptyInitialVersion",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	reference := &versionedHostArgumentReference{value: runtime.Long(4), emptyReadVersion: true}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostEmptyInitialVersion", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, runtime.ErrHostArgumentVersionTokenInvalid) {
		t.Fatalf("invoke error = %v, want invalid version token", err)
	}
	if reference.compareCalls != 0 || reference.writes != 0 {
		t.Fatalf("compare/writes = %d/%d, want 0/0", reference.compareCalls, reference.writes)
	}
}

func TestHostProcedureReportsEmptyPostWriteVersionTokenAsInconsistent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostEmptyPostWriteVersion",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	reference := &versionedHostArgumentReference{value: runtime.Long(4), emptyWriteVersion: true}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostEmptyPostWriteVersion", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, runtime.ErrHostArgumentVersionTokenInvalid) {
		t.Fatalf("invoke error = %v, want invalid version token", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) || !writeFailure.StorageMayBeInconsistent() {
		t.Fatalf("write error = %#v, want potentially inconsistent Host state", writeFailure)
	}
	if len(writeFailure.RollbackErrors) != 1 || writeFailure.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want uncertainty for current location", writeFailure.RollbackErrors)
	}
	if got, _ := reference.value.Int64(); got != 5 {
		t.Fatalf("Host value = %d, want committed value 5 (unknown token prevents safe compensation)", got)
	}
}

func TestHostProcedureVersionedCompareErrorDoesNotMutateLocation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostVersionedCompareError",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	compareErr := errors.New("adapter rejected compare-and-write")
	reference := &versionedHostArgumentReference{value: runtime.Long(4), compareError: compareErr}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostVersionedCompareError", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, compareErr) { t.Fatalf("invoke error = %v, want adapter error", err) }
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) { t.Fatalf("invoke error type = %T, want *HostArgumentWriteError", err) }
	if writeFailure.StorageMayBeInconsistent() { t.Fatal("unexpected rollback failure for a CAS operation that did not mutate") }
	if got, _ := reference.value.Int64(); got != 4 { t.Fatalf("Host value = %d, want unchanged 4", got) }
}


func TestHostProcedureReportsEmptyTokenDuringCompensatingCAS(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostEmptyRollbackToken",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "left = left + 1\nright = right + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	left := &versionedHostArgumentReference{value: runtime.Long(10), emptyWriteOnCall: 2}
	right := &versionedHostArgumentReference{value: runtime.Long(20), externalUpdateBeforeCompare: true}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostEmptyRollbackToken", "MutateBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: left},
		{Value: runtime.Empty(), Reference: right},
	})
	if !errors.Is(err, ErrHostArgumentVersionConflict) {
		t.Fatalf("invoke error = %v, want later location version conflict", err)
	}
	if !errors.Is(err, runtime.ErrHostArgumentVersionTokenInvalid) {
		t.Fatalf("invoke error = %v, want invalid rollback token", err)
	}
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) || !writeFailure.StorageMayBeInconsistent() {
		t.Fatalf("write error = %#v, want rollback uncertainty", writeFailure)
	}
	if len(writeFailure.RollbackErrors) != 1 || writeFailure.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want left argument rollback token error", writeFailure.RollbackErrors)
	}
	if got, _ := left.value.Int64(); got != 10 {
		t.Fatalf("left value = %d, want restored value 10", got)
	}
	if got, _ := right.value.Int64(); got != 99 {
		t.Fatalf("right value = %d, want preserved external value 99", got)
	}
}


func TestHostProcedureLeaseReleaseFailureBeforeCommitIsClassified(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseReleaseFailureBeforeCommit",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = 1 / 0"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	events := []string{}
	releaseFailure := errors.New("release failed before commit")
	reference := &leaseAwareHostReference{
		identity: "release-before-commit", value: runtime.Long(1), events: &events, releaseErr: releaseFailure,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseReleaseFailureBeforeCommit", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, releaseFailure) {
		t.Fatalf("error = %v, want release failure", err)
	}
	var leaseReleaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &leaseReleaseErr) {
		t.Fatalf("error = %T, want *HostArgumentLeaseReleaseError", err)
	}
	if leaseReleaseErr.WritesCommitted {
		t.Fatal("lease release error must report no Host write-back commit")
	}
	if got, _ := reference.value.Int64(); got != 1 {
		t.Fatalf("Host value = %d, want unchanged 1", got)
	}
}


type leaseTransactionalHostReference struct {
	*transactionalHostScalarReference
	held int
	releaseErr error
}

func (r *leaseTransactionalHostReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.held--
		return r.releaseErr
	}, nil
}

func TestHostProcedureAggregatesWriteRollbackAndLeaseReleaseFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseWriteRollbackReleaseAggregate",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: second = second + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	firstWriteRollbackFailure := errors.New("first rollback failed")
	secondWriteFailure := errors.New("second write failed")
	secondRollbackFailure := errors.New("second rollback failed")
	firstReleaseFailure := errors.New("first lease release failed")
	secondReleaseFailure := errors.New("second lease release failed")
	first := &leaseTransactionalHostReference{
		transactionalHostScalarReference: &transactionalHostScalarReference{
			identity: "a-first", name: "first", events: &events, value: runtime.Long(1),
			failAt: map[int]error{2: firstWriteRollbackFailure},
		},
		releaseErr: firstReleaseFailure,
	}
	second := &leaseTransactionalHostReference{
		transactionalHostScalarReference: &transactionalHostScalarReference{
			identity: "z-second", name: "second", events: &events, value: runtime.Long(2),
			failAt: map[int]error{1: secondWriteFailure, 2: secondRollbackFailure},
		},
		releaseErr: secondReleaseFailure,
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseWriteRollbackReleaseAggregate", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected Host write, rollback, and lease release failures")
	}

	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 2 {
		t.Fatalf("primary write failure input = %d, want 2", writeErr.InputIndex)
	}
	if len(writeErr.RollbackErrors) != 2 {
		t.Fatalf("rollback errors = %#v, want both failed compensations", writeErr.RollbackErrors)
	}
	for _, cause := range []error{secondWriteFailure, firstWriteRollbackFailure, secondRollbackFailure} {
		if !errors.Is(err, cause) {
			t.Errorf("aggregate error does not expose cause %q: %v", cause, err)
		}
	}

	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) {
		t.Fatalf("error = %T, want *HostArgumentLeaseReleaseError: %v", err, err)
	}
	if releaseErr.WritesCommitted {
		t.Fatal("partial write failure must not be reported as fully committed")
	}
	for _, cause := range []error{firstReleaseFailure, secondReleaseFailure} {
		if !errors.Is(err, cause) {
			t.Errorf("aggregate error does not expose lease release cause %q: %v", cause, err)
		}
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("lease counts after invocation = %d/%d, want 0/0", first.held, second.held)
	}
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("write/rollback attempts = %d/%d, want 2/2", first.writes, second.writes)
	}
}


func TestHostProcedurePreservesCleanupFailureWhenLeaseAcquirePanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseAcquirePanicCleanup",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1: second = second + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	panicValue := errors.New("adapter acquisition panic")
	cleanupFailure := errors.New("first lease cleanup failed after panic")
	first := &leaseAwareHostReference{
		identity: "a-location", value: runtime.Long(1), events: &events, releaseErr: cleanupFailure,
	}
	second := &leaseAwareHostReference{
		identity: "z-location", value: runtime.Long(2), events: &events, acquirePanic: panicValue,
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments("HostLeaseAcquirePanicCleanup", "Mutate", []HostCallArgument{
			{Value: runtime.Empty(), Reference: first},
			{Value: runtime.Empty(), Reference: second},
		})
	}()
	if recovered == nil {
		t.Fatal("expected Adapter acquisition panic to propagate")
	}
	panicErr, ok := recovered.(*HostArgumentLeaseAcquirePanicError)
	if !ok {
		t.Fatalf("recovered panic = %T, want *HostArgumentLeaseAcquirePanicError (%v)", recovered, recovered)
	}
	if panicErr.Key != "identity:z-location" {
		t.Fatalf("panic key = %q, want identity:z-location", panicErr.Key)
	}
	if panicErr.Value != panicValue {
		t.Fatalf("original panic value = %#v, want %#v", panicErr.Value, panicValue)
	}
	if !errors.Is(panicErr, cleanupFailure) {
		t.Fatalf("panic error does not expose cleanup failure: %v", panicErr)
	}
	if !errors.Is(panicErr, panicValue) {
		t.Fatalf("panic error does not expose original panic cause: %v", panicErr)
	}
	want := []string{"acquire:a-location", "acquire:z-location", "release:a-location"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("lease counts after panic = %d/%d, want 0/0", first.held, second.held)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatal("Host writes occurred after lease acquisition panicked")
	}
}


func TestHostProcedurePreservesInvocationPanicAndLeaseReleaseFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostInvocationPanicCleanup",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	panicValue := errors.New("host read panic")
	cleanupFailure := errors.New("lease release failed after host read panic")
	reference := &panicReadLeaseHostReference{
		identity: "panic-read-location", panicValue: panicValue, releaseErr: cleanupFailure,
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments("HostInvocationPanicCleanup", "Mutate", []HostCallArgument{
			{Value: runtime.Empty(), Reference: reference},
		})
	}()
	if recovered == nil {
		t.Fatal("expected Host Read panic to propagate")
	}
	panicErr, ok := recovered.(*HostArgumentInvocationPanicError)
	if !ok {
		t.Fatalf("recovered panic = %T, want *HostArgumentInvocationPanicError (%v)", recovered, recovered)
	}
	if panicErr.Value != panicValue {
		t.Fatalf("original panic value = %#v, want %#v", panicErr.Value, panicValue)
	}
	if !errors.Is(panicErr, cleanupFailure) {
		t.Fatalf("panic wrapper does not expose lease cleanup failure: %v", panicErr)
	}
	if !errors.Is(panicErr, panicValue) {
		t.Fatalf("panic wrapper does not expose original Host panic cause: %v", panicErr)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(panicErr, &releaseErr) {
		t.Fatalf("cleanup error = %T, want *HostArgumentLeaseReleaseError", panicErr.CleanupError)
	}
	if releaseErr.WritesCommitted {
		t.Fatal("Host writes must not be reported committed when Read panicked")
	}
	if reference.held != 0 {
		t.Fatalf("lease count after panic = %d, want 0", reference.held)
	}
	if reference.writes != 0 {
		t.Fatalf("Host writes after Read panic = %d, want 0", reference.writes)
	}
}


type panicOnceHostArgumentReference struct {
	value runtime.Variant
	writes int
	panicValue any
}

func (r *panicOnceHostArgumentReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panicOnceHostArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	if r.writes == 1 {
		panic(r.panicValue)
	}
	return nil
}

func TestHostProcedureCompensatesLegacyWritePanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLegacyWritePanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	panicValue := "write mutated then panicked"
	reference := &panicOnceHostArgumentReference{value: runtime.Long(4), panicValue: panicValue}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLegacyWritePanic", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected adapter panic to become a write-back error")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error = %T, want *HostArgumentWriteError: %v", err, err)
	}
	var adapterPanic *HostArgumentAdapterPanicError
	if !errors.As(err, &adapterPanic) {
		t.Fatalf("write cause = %T, want *HostArgumentAdapterPanicError", writeErr.Cause)
	}
	if adapterPanic.Operation != "Write" || adapterPanic.Value != panicValue {
		t.Fatalf("adapter panic = %#v, want Write / %#v", adapterPanic, panicValue)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatalf("successful compensation reported inconsistent storage: %#v", writeErr.RollbackErrors)
	}
	if got, _ := reference.value.Int64(); got != 4 {
		t.Fatalf("Host value after compensation = %d, want original 4", got)
	}
	if reference.writes != 2 {
		t.Fatalf("Host write attempts = %d, want failed write plus compensation", reference.writes)
	}
}

type panicVersionedHostArgumentReference struct {
	*versionedHostArgumentReference
	panicValue any
}

func (r *panicVersionedHostArgumentReference) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	r.versionedHostArgumentReference.value = value.Clone()
	r.versionedHostArgumentReference.version++
	r.versionedHostArgumentReference.writes++
	panic(r.panicValue)
}

func TestHostProcedureMarksVersionedWritePanicAsPotentiallyInconsistent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostVersionedWritePanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	panicValue := "CAS committed without returning token"
	base := &versionedHostArgumentReference{value: runtime.Long(4)}
	reference := &panicVersionedHostArgumentReference{versionedHostArgumentReference: base, panicValue: panicValue}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostVersionedWritePanic", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected versioned adapter panic to become a write-back error")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error = %T, want *HostArgumentWriteError: %v", err, err)
	}
	var adapterPanic *HostArgumentAdapterPanicError
	if !errors.As(err, &adapterPanic) {
		t.Fatalf("write cause = %T, want *HostArgumentAdapterPanicError", writeErr.Cause)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("versioned write panic must report unknown Host commit outcome")
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one uncertainty record for argument 1", writeErr.RollbackErrors)
	}
	if base.compareCalls != 0 || base.writes != 1 {
		t.Fatalf("CAS calls/writes = %d/%d, want no stale-token retry and one simulated commit", base.compareCalls, base.writes)
	}
	if got, _ := base.value.Int64(); got != 5 {
		t.Fatalf("Host value = %d, want simulated committed value 5", got)
	}
}


type panicOnEveryHostWriteReference struct {
	value runtime.Variant
	writes int
	panicValue any
}

func (r *panicOnEveryHostWriteReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panicOnEveryHostWriteReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	panic(r.panicValue)
}

func TestHostProcedureReportsRollbackWritePanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostRollbackWritePanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	panicValue := errors.New("adapter panicked during both write and rollback")
	reference := &panicOnEveryHostWriteReference{value: runtime.Long(4), panicValue: panicValue}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostRollbackWritePanic", "Increment", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected write and rollback panic to be reported")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error = %T, want *HostArgumentWriteError: %v", err, err)
	}
	var adapterPanic *HostArgumentAdapterPanicError
	if !errors.As(writeErr.Cause, &adapterPanic) {
		t.Fatalf("primary cause = %T, want *HostArgumentAdapterPanicError", writeErr.Cause)
	}
	if !errors.Is(err, panicValue) {
		t.Fatalf("error chain does not preserve panic error payload: %v", err)
	}
	if len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("rollback errors = %#v, want exactly one", writeErr.RollbackErrors)
	}
	if writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback input index = %d, want 1", writeErr.RollbackErrors[0].InputIndex)
	}
	var rollbackPanic *HostArgumentAdapterPanicError
	if !errors.As(writeErr.RollbackErrors[0].Err, &rollbackPanic) {
		t.Fatalf("rollback cause = %T, want *HostArgumentAdapterPanicError", writeErr.RollbackErrors[0].Err)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("rollback panic must report potentially inconsistent Host storage")
	}
	if reference.writes != 2 {
		t.Fatalf("write attempts = %d, want original write plus rollback", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 4 {
		t.Fatalf("simulated Host value = %d, want rollback payload 4 despite adapter panic", got)
	}
}


type panicOnSelectedHostWriteReference struct {
	value runtime.Variant
	writes int
	panicOnWrite int
}

func (r *panicOnSelectedHostWriteReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panicOnSelectedHostWriteReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	if r.writes == r.panicOnWrite {
		panic(fmt.Errorf("selected Host write panic on call %d", r.writes))
	}
	return nil
}

func TestHostProcedureContinuesRollbackAfterOneLocationPanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostContinueRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("IncrementBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = second + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	// The first location commits, then panics only when its rollback is
	// attempted. The second location panics during its initial write, but
	// accepts its own rollback. The first rollback panic must not abort the
	// reverse-order cleanup loop.
	first := &panicOnSelectedHostWriteReference{value: runtime.Long(10), panicOnWrite: 2}
	second := &panicOnSelectedHostWriteReference{value: runtime.Long(20), panicOnWrite: 1}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostContinueRollback", "IncrementBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected second location write panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want only first location rollback failure", writeErr.RollbackErrors)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("first location rollback panic must report inconsistent Host storage")
	}
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("write attempts = %d/%d, want 2/2 (rollback must continue)", first.writes, second.writes)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second location after rollback = %d, want original 20", got)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first location simulated rollback payload = %d, want 10", got)
	}
}


type panicVersionedHostArrayReference struct {
	identity string
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
	version uint64
	reads int
	writes int
	panicValue any
}

func (r *panicVersionedHostArrayReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panicVersionedHostArrayReference) Write(value runtime.Variant) error {
	r.value = value.Clone()
	r.writes++
	return nil
}

func (r *panicVersionedHostArrayReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *panicVersionedHostArrayReference) ArrayStorageIdentity() string {
	return r.identity
}

func (r *panicVersionedHostArrayReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}

func (r *panicVersionedHostArrayReference) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.reads++
	return r.value.Clone(), r.metadata.Clone(), fmt.Sprintf("%d", r.version), nil
}

func (r *panicVersionedHostArrayReference) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.writes++
	if expected != fmt.Sprintf("%d", r.version) {
		return "", fmt.Errorf("versioned array token mismatch")
	}
	r.value = value.Clone()
	r.metadata = metadata.Clone()
	r.version++
	panic(r.panicValue)
}

func TestHostProcedureMarksVersionedArrayWritePanicAsUncertain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostVersionedArrayWritePanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AcceptValues", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	initialMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
	}
	initialValue, err := runtime.ArrayWithBounds(initialMetadata.Bounds, initialMetadata.ElementDefault)
	if err != nil {
		t.Fatal(err)
	}
	panicValue := errors.New("array CAS committed before panic")
	reference := &panicVersionedHostArrayReference{
		identity: "versioned-array-location",
		value: initialValue,
		metadata: initialMetadata,
		panicValue: panicValue,
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostVersionedArrayWritePanic", "AcceptValues", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected versioned array adapter panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error = %T, want *HostArgumentWriteError: %v", err, err)
	}
	var adapterPanic *HostArgumentAdapterPanicError
	if !errors.As(writeErr.Cause, &adapterPanic) {
		t.Fatalf("primary cause = %T, want *HostArgumentAdapterPanicError", writeErr.Cause)
	}
	if adapterPanic.Operation != "CompareAndWriteArray" || !errors.Is(err, panicValue) {
		t.Fatalf("adapter panic = %#v, panic payload not preserved: %v", adapterPanic, err)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("array CAS panic must report an unknown Host commit outcome")
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want one uncertainty entry for argument 1", writeErr.RollbackErrors)
	}
	if reference.reads != 1 || reference.writes != 1 || reference.version != 1 {
		t.Fatalf("array reads/writes/version = %d/%d/%d, want 1/1/1; stale-token retry is forbidden", reference.reads, reference.writes, reference.version)
	}
	bounds, boundsErr := reference.value.ArrayBounds()
	if boundsErr != nil || !equalHostArrayBounds(bounds, initialMetadata.Bounds) {
		t.Fatalf("simulated committed array bounds = %#v, err=%v", bounds, boundsErr)
	}
}


type trackingVersionedHostArrayReference struct {
	identity string
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
	version int
	reads int
	calls []string
	panicOnCall int
	panicValue any
}

func (r *trackingVersionedHostArrayReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}
func (r *trackingVersionedHostArrayReference) Write(value runtime.Variant) error {
	r.value = value.Clone()
	return nil
}
func (r *trackingVersionedHostArrayReference) ArgumentReferenceIdentity() string {
	return r.identity
}
func (r *trackingVersionedHostArrayReference) ArrayStorageIdentity() string {
	return r.identity
}
func (r *trackingVersionedHostArrayReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}
func (r *trackingVersionedHostArrayReference) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.reads++
	return r.value.Clone(), r.metadata.Clone(), fmt.Sprintf("v%d", r.version), nil
}
func (r *trackingVersionedHostArrayReference) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.calls = append(r.calls, expected)
	if expected != fmt.Sprintf("v%d", r.version) {
		return "", fmt.Errorf("array version conflict: got %s at v%d", expected, r.version)
	}
	r.value = value.Clone()
	r.metadata = metadata.Clone()
	r.version++
	next := fmt.Sprintf("v%d", r.version)
	if r.panicOnCall > 0 && len(r.calls) == r.panicOnCall {
		panic(r.panicValue)
	}
	return next, nil
}

func TestHostProcedureRollsBackCommittedVersionedArrayAfterLaterWriteFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayRollbackAfterLaterFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AcceptBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}, {}}},
				{Name: "scalar", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	originalMetadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: -2, Upper: 3}, {Lower: 4, Upper: 5}},
		Fixed: true,
	}
	originalValue, err := runtime.ArrayWithBounds(originalMetadata.Bounds, originalMetadata.ElementDefault)
	if err != nil {
		t.Fatal(err)
	}
	arrayRef := &trackingVersionedHostArrayReference{
		identity: "rollback-array",
		value: originalValue.Clone(),
		metadata: originalMetadata.Clone(),
	}
	scalarRef := &panicOnSelectedHostWriteReference{value: runtime.Long(9), panicOnWrite: 1}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayRollbackAfterLaterFailure", "AcceptBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: arrayRef},
		{Value: runtime.Empty(), Reference: scalarRef},
	})
	if err == nil {
		t.Fatal("expected later scalar write panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 2 {
		t.Fatalf("failed input index = %d, want 2", writeErr.InputIndex)
	}
	if len(writeErr.RollbackErrors) != 0 {
		t.Fatalf("rollback errors = %#v, want successful array compensation", writeErr.RollbackErrors)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("successful versioned array compensation must leave storage consistent")
	}
	if len(arrayRef.calls) != 2 || arrayRef.calls[0] != "v0" || arrayRef.calls[1] != "v1" {
		t.Fatalf("array CAS expected tokens = %#v, want [v0 v1] (rollback must use commit token)", arrayRef.calls)
	}
	if arrayRef.version != 2 {
		t.Fatalf("array version = %d, want 2 after commit and compensation", arrayRef.version)
	}
	if !equalHostArrayMetadata(arrayRef.metadata, originalMetadata) {
		t.Fatalf("array metadata after compensation = %#v, want original %#v", arrayRef.metadata, originalMetadata)
	}
	bounds, boundsErr := arrayRef.value.ArrayBounds()
	if boundsErr != nil || !equalHostArrayBounds(bounds, originalMetadata.Bounds) {
		t.Fatalf("array value bounds after compensation = %#v, err=%v", bounds, boundsErr)
	}
	if scalarRef.writes != 2 {
		t.Fatalf("scalar writes = %d, want failed write plus successful rollback", scalarRef.writes)
	}
	if got, _ := scalarRef.value.Int64(); got != 9 {
		t.Fatalf("scalar after compensation = %d, want original 9", got)
	}
}


func TestHostProcedureReportsVersionedArrayRollbackPanicAfterLaterWriteFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayRollbackPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AcceptBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}, {}}},
				{Name: "scalar", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: -3, Upper: 2}, {Lower: 7, Upper: 8}},
		Fixed: true,
	}
	value, err := runtime.ArrayWithBounds(metadata.Bounds, metadata.ElementDefault)
	if err != nil {
		t.Fatal(err)
	}
	panicValue := errors.New("array rollback committed before panic")
	arrayRef := &trackingVersionedHostArrayReference{
		identity: "array-rollback-panic",
		value: value.Clone(),
		metadata: metadata.Clone(),
		panicOnCall: 2,
		panicValue: panicValue,
	}
	scalarRef := &panicOnSelectedHostWriteReference{value: runtime.Long(12), panicOnWrite: 1}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayRollbackPanic", "AcceptBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: arrayRef},
		{Value: runtime.Empty(), Reference: scalarRef},
	})
	if err == nil {
		t.Fatal("expected scalar write failure")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if len(writeErr.RollbackErrors) != 1 || writeErr.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback errors = %#v, want array rollback panic for input 1", writeErr.RollbackErrors)
	}
	var adapterPanic *HostArgumentAdapterPanicError
	if !errors.As(writeErr.RollbackErrors[0].Err, &adapterPanic) {
		t.Fatalf("rollback error = %T, want *HostArgumentAdapterPanicError", writeErr.RollbackErrors[0].Err)
	}
	if adapterPanic.Operation != "CompareAndWriteArray rollback" || !errors.Is(err, panicValue) {
		t.Fatalf("rollback panic = %#v, payload not preserved: %v", adapterPanic, err)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("array rollback panic must report potentially inconsistent Host storage")
	}
	if len(arrayRef.calls) != 2 || arrayRef.calls[0] != "v0" || arrayRef.calls[1] != "v1" {
		t.Fatalf("array CAS tokens = %#v, want [v0 v1] without stale-token retry", arrayRef.calls)
	}
	if arrayRef.version != 2 || !equalHostArrayMetadata(arrayRef.metadata, metadata) {
		t.Fatalf("simulated array state version=%d metadata=%#v, want restored metadata %#v", arrayRef.version, arrayRef.metadata, metadata)
	}
	if scalarRef.writes != 2 {
		t.Fatalf("scalar writes = %d, want failed write plus compensation", scalarRef.writes)
	}
}


type failFirstVersionedHostArrayReference struct {
	*trackingVersionedHostArrayReference
	failure error
}

func (r *failFirstVersionedHostArrayReference) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	if len(r.calls) == 0 {
		r.calls = append(r.calls, expected)
		return "", r.failure
	}
	return r.trackingVersionedHostArrayReference.CompareAndWriteArray(expected, value, metadata)
}

func TestHostProcedureRollsBackEarlierArrayWhenLaterArrayCASFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTwoArrayRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AcceptBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 2}},
		Fixed: true,
	}
	firstValue, err := runtime.ArrayWithBounds(metadata.Bounds, metadata.ElementDefault)
	if err != nil {
		t.Fatal(err)
	}
	secondValue, err := runtime.ArrayWithBounds(metadata.Bounds, metadata.ElementDefault)
	if err != nil {
		t.Fatal(err)
	}
	first := &trackingVersionedHostArrayReference{
		identity: "two-array-first",
		value: firstValue.Clone(),
		metadata: metadata.Clone(),
	}
	secondBase := &trackingVersionedHostArrayReference{
		identity: "two-array-second",
		value: secondValue.Clone(),
		metadata: metadata.Clone(),
	}
	conflict := errors.New("second array rejected conditional write")
	second := &failFirstVersionedHostArrayReference{
		trackingVersionedHostArrayReference: secondBase,
		failure: conflict,
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostTwoArrayRollback", "AcceptBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected second array CAS failure")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 2 || !errors.Is(err, conflict) {
		t.Fatalf("write failure = input %d / %v, want input 2 and conflict", writeErr.InputIndex, err)
	}
	if len(writeErr.RollbackErrors) != 0 || writeErr.StorageMayBeInconsistent() {
		t.Fatalf("rollback errors = %#v; storage inconsistent=%v, want successful first-array rollback", writeErr.RollbackErrors, writeErr.StorageMayBeInconsistent())
	}
	if len(first.calls) != 2 || first.calls[0] != "v0" || first.calls[1] != "v1" {
		t.Fatalf("first array CAS tokens = %#v, want [v0 v1]", first.calls)
	}
	if first.version != 2 || !equalHostArrayMetadata(first.metadata, metadata) {
		t.Fatalf("first array after rollback version=%d metadata=%#v", first.version, first.metadata)
	}
	firstBounds, boundsErr := first.value.ArrayBounds()
	if boundsErr != nil || !equalHostArrayBounds(firstBounds, metadata.Bounds) {
		t.Fatalf("first array bounds after rollback = %#v, err=%v", firstBounds, boundsErr)
	}
	if len(second.calls) != 1 || second.calls[0] != "v0" || second.version != 0 {
		t.Fatalf("second array calls/version = %#v/%d, want one rejected v0 CAS and no mutation", second.calls, second.version)
	}
}


func TestHostProcedureAggregatesMultipleRollbackFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostMultipleRollbackFailures",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("IncrementAll", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "third", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, `first = first + 1
second = second + 1
third = third + 1`),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	first := &panicOnSelectedHostWriteReference{value: runtime.Long(10), panicOnWrite: 2}
	second := &panicOnSelectedHostWriteReference{value: runtime.Long(20), panicOnWrite: 2}
	third := &panicOnSelectedHostWriteReference{value: runtime.Long(30), panicOnWrite: 1}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostMultipleRollbackFailures", "IncrementAll", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
		{Value: runtime.Empty(), Reference: third},
	})
	if err == nil {
		t.Fatal("expected third Host write to panic")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 3 {
		t.Fatalf("primary failure input = %d, want 3", writeErr.InputIndex)
	}
	if len(writeErr.RollbackErrors) != 2 {
		t.Fatalf("rollback errors = %#v, want both earlier rollback failures", writeErr.RollbackErrors)
	}
	if writeErr.RollbackErrors[0].InputIndex != 2 || writeErr.RollbackErrors[1].InputIndex != 1 {
		t.Fatalf("rollback error order = [%d %d], want reverse commit order [2 1]",
			writeErr.RollbackErrors[0].InputIndex, writeErr.RollbackErrors[1].InputIndex)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("multiple rollback failures must report potentially inconsistent Host storage")
	}
	for i, ref := range []*panicOnSelectedHostWriteReference{first, second, third} {
		if ref.writes != 2 {
			t.Errorf("reference %d write attempts = %d, want initial write plus rollback", i+1, ref.writes)
		}
	}
	for i, pair := range []struct {
		ref *panicOnSelectedHostWriteReference
		want int64
	}{{first, 10}, {second, 20}, {third, 30}} {
		got, valueErr := pair.ref.value.Int64()
		if valueErr != nil || got != pair.want {
			t.Errorf("reference %d after simulated rollback = %d, err=%v; want %d", i+1, got, valueErr, pair.want)
		}
	}
	var firstPanic, secondPanic *HostArgumentAdapterPanicError
	if !errors.As(writeErr.RollbackErrors[0].Err, &firstPanic) ||
		!errors.As(writeErr.RollbackErrors[1].Err, &secondPanic) {
		t.Fatal("both rollback panic causes must remain discoverable as adapter panic errors")
	}
}

func TestHostProcedureWritesAliasedVersionedArrayExactlyOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayAliasSingleWrite",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AcceptBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: -2, Upper: 3}},
		Fixed: true,
	}
	value, err := runtime.ArrayWithBounds(metadata.Bounds, metadata.ElementDefault)
	if err != nil {
		t.Fatal(err)
	}
	shared := &trackingVersionedHostArrayReference{
		identity: "aliased-array-storage",
		value: value.Clone(),
		metadata: metadata.Clone(),
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostArrayAliasSingleWrite", "AcceptBoth", []HostCallArgument{
		{Value: runtime.Empty(), Reference: shared},
		{Value: runtime.Empty(), Reference: shared},
	})
	if err != nil {
		t.Fatalf("invoke aliased array: %v", err)
	}
	if shared.reads != 1 {
		t.Fatalf("versioned array snapshots = %d, want exactly one", shared.reads)
	}
	if len(shared.calls) != 1 || shared.calls[0] != "v0" {
		t.Fatalf("array CAS calls = %#v, want one commit using v0", shared.calls)
	}
	if shared.version != 1 {
		t.Fatalf("array version = %d, want 1", shared.version)
	}
}


type legacyAliasedScalarReference struct {
	identity string
	target *versionedHostArgumentReference
}

func (r *legacyAliasedScalarReference) Read() (runtime.Variant, error) {
	return r.target.Read()
}
func (r *legacyAliasedScalarReference) Write(value runtime.Variant) error {
	return r.target.Write(value)
}
func (r *legacyAliasedScalarReference) ArgumentReferenceIdentity() string {
	return r.identity
}

type orderedVersionedScalarAlias struct {
	identity    string
	transaction string
	name        string
	target      *versionedHostArgumentReference
	selected    *[]string
}

func (r *orderedVersionedScalarAlias) Read() (runtime.Variant, error) {
	return r.target.Read()
}
func (r *orderedVersionedScalarAlias) Write(value runtime.Variant) error {
	return r.target.Write(value)
}
func (r *orderedVersionedScalarAlias) ArgumentReferenceIdentity() string {
	return r.identity
}
func (r *orderedVersionedScalarAlias) HostArgumentTransactionIdentity() string {
	return r.transaction
}
func (r *orderedVersionedScalarAlias) ReadWithVersion() (runtime.Variant, string, error) {
	*r.selected = append(*r.selected, "read:"+r.name)
	return r.target.ReadWithVersion()
}
func (r *orderedVersionedScalarAlias) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	*r.selected = append(*r.selected, "write:"+r.name)
	return r.target.CompareAndWrite(expected, value)
}

func TestHostProcedureSelectsFirstVersionedScalarAliasInArgumentOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostOrderedVersionedAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AcceptAll", ast.SubProcedure, []*ast.Parameter{
				{Name: "legacy", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "versionedFirst", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "versionedSecond", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	target := &versionedHostArgumentReference{value: runtime.Long(7)}
	selected := []string{}
	legacy := &legacyAliasedScalarReference{identity: "shared-versioned-scalar", target: target}
	first := &orderedVersionedScalarAlias{identity: "shared-versioned-scalar", name: "first", target: target, selected: &selected}
	second := &orderedVersionedScalarAlias{identity: "shared-versioned-scalar", name: "second", target: target, selected: &selected}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostOrderedVersionedAlias", "AcceptAll", []HostCallArgument{
		{Value: runtime.Empty(), Reference: legacy},
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	want := []string{"read:first", "write:first"}
	if !reflect.DeepEqual(selected, want) {
		t.Fatalf("selected versioned wrapper operations = %#v, want %#v", selected, want)
	}
	if target.compareCalls != 1 || target.writes != 1 {
		t.Fatalf("CAS calls/writes = %d/%d, want 1/1", target.compareCalls, target.writes)
	}
}


type leaseOnlyScalarAlias struct {
	*legacyAliasedScalarReference
	target      *versionedHostArgumentReference
	transaction string
	events      *[]string
}
func (r *leaseOnlyScalarAlias) HostArgumentTransactionIdentity() string {
	return r.transaction
}

func (r *leaseOnlyScalarAlias) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "lease:acquire")
	return func() error {
		*r.events = append(*r.events, fmt.Sprintf("lease:release:cas=%d", r.target.compareCalls))
		return nil
	}, nil
}


type leaseScalarAliasWithoutTransactionIdentity struct {
	*legacyAliasedScalarReference
	held int
}

func (r *leaseScalarAliasWithoutTransactionIdentity) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error { r.held--; return nil }, nil
}

type panickingTransactionLeaseAlias struct {
	*leaseOnlyScalarAlias
	panicValue error
}

func (r *panickingTransactionLeaseAlias) HostArgumentTransactionIdentity() string {
	panic(r.panicValue)
}

func TestHostProcedureReleasesLeaseWhenTransactionIdentityCallbackPanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTransactionIdentityPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "versioned", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "leased", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("0")},
			}, nil, "versioned = versioned + 1: leased = leased + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	panicValue := errors.New("transaction identity callback panic")
	target := &versionedHostArgumentReference{value: runtime.Long(5)}
	selected := []string{}
	events := []string{}
	versioned := &orderedVersionedScalarAlias{
		identity: "transaction-panic-location", transaction: "shared-domain",
		name: "versioned", target: target, selected: &selected,
	}
	lease := &panickingTransactionLeaseAlias{
		leaseOnlyScalarAlias: &leaseOnlyScalarAlias{
			legacyAliasedScalarReference: &legacyAliasedScalarReference{
				identity: "transaction-panic-location", target: target,
			},
			target: target, transaction: "shared-domain", events: &events,
		},
		panicValue: panicValue,
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostTransactionIdentityPanic", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: versioned},
		{Value: runtime.Empty(), Reference: lease},
	})
	var capabilityErr *HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityErr) || capabilityErr.Capability != "transaction identity" {
		t.Fatalf("invoke error = %#v, want structured transaction identity panic", err)
	}
	if !errors.Is(err, panicValue) {
		t.Fatalf("invoke error %v does not preserve callback panic cause", err)
	}
	if !reflect.DeepEqual(events, []string{"lease:acquire", "lease:release:cas=0"}) {
		t.Fatalf("lease events = %#v, want acquisition followed by cleanup", events)
	}
	if len(selected) != 0 || target.compareCalls != 0 {
		t.Fatalf("versioned operations occurred before transaction validation: selected=%#v CAS=%d", selected, target.compareCalls)
	}
	if got, _ := target.value.Int64(); got != 5 {
		t.Fatalf("Host value = %d, want unchanged 5", got)
	}
}


func TestHostProcedureRejectsScalarLeaseWithoutTransactionIdentityCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostScalarLeaseMissingTransactionIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "versioned", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "leased", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("0")},
			}, nil, "versioned = versioned + 1: leased = leased + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	target := &versionedHostArgumentReference{value: runtime.Long(12)}
	selected := []string{}
	versioned := &orderedVersionedScalarAlias{
		identity: "missing-scalar-transaction", transaction: "host-scalar-tx",
		name: "versioned", target: target, selected: &selected,
	}
	leased := &leaseScalarAliasWithoutTransactionIdentity{
		legacyAliasedScalarReference: &legacyAliasedScalarReference{
			identity: "missing-scalar-transaction", target: target,
		},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostScalarLeaseMissingTransactionIdentity", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: versioned},
		{Value: runtime.Empty(), Reference: leased},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke error = %v, want unsupported argument for missing transaction identity", err)
	}
	if len(selected) != 0 || target.compareCalls != 0 || target.writes != 0 {
		t.Fatalf("versioned operations=%#v CAS/writes=%d/%d, want no access", selected, target.compareCalls, target.writes)
	}
	if got, _ := target.value.Int64(); got != 12 {
		t.Fatalf("Host scalar = %d, want unchanged 12", got)
	}
	if leased.held != 0 {
		t.Fatalf("lease held after rejection = %d, want 0", leased.held)
	}
}

func TestHostProcedureRejectsEmptyScalarLeaseTransactionIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostEmptyLeaseTransactionIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "versioned", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "leased", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("0")},
			}, nil, "versioned = versioned + 1: leased = leased + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	target := &versionedHostArgumentReference{value: runtime.Long(9)}
	selected := []string{}
	events := []string{}
	versioned := &orderedVersionedScalarAlias{
		identity: "empty-transaction", transaction: "storage-transaction",
		name: "versioned", target: target, selected: &selected,
	}
	leased := &leaseOnlyScalarAlias{
		legacyAliasedScalarReference: &legacyAliasedScalarReference{identity: "empty-transaction", target: target},
		target: target, transaction: "", events: &events,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostEmptyLeaseTransactionIdentity", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: versioned},
		{Value: runtime.Empty(), Reference: leased},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke error = %v, want unsupported argument for empty transaction identity", err)
	}
	if len(selected) != 0 || target.compareCalls != 0 || target.writes != 0 {
		t.Fatalf("versioned operations=%#v CAS/writes=%d/%d, want no access", selected, target.compareCalls, target.writes)
	}
	if got, _ := target.value.Int64(); got != 9 {
		t.Fatalf("Host value = %d, want unchanged 9", got)
	}
	if !reflect.DeepEqual(events, []string{"lease:acquire", "lease:release:cas=0"}) {
		t.Fatalf("lease events = %#v, want acquire and release before any CAS", events)
	}
}

func TestHostProcedureRejectsLeaseAndVersionedScalarAliasesFromDifferentTransactions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostAliasTransactionMismatch",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "legacy", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "versioned", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "leased", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("0")},
			}, nil, "legacy = legacy + 1: versioned = versioned + 2: leased = leased + 3"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	target := &versionedHostArgumentReference{value: runtime.Long(7)}
	selected := []string{}
	events := []string{}
	legacy := &legacyAliasedScalarReference{identity: "mismatched-transaction", target: target}
	versioned := &orderedVersionedScalarAlias{
		identity: "mismatched-transaction", transaction: "transaction-A",
		name: "versioned", target: target, selected: &selected,
	}
	leaseReference := &leaseOnlyScalarAlias{
		legacyAliasedScalarReference: &legacyAliasedScalarReference{identity: "mismatched-transaction", target: target},
		target: target, transaction: "transaction-B", events: &events,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostAliasTransactionMismatch", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: legacy},
		{Value: runtime.Empty(), Reference: versioned},
		{Value: runtime.Empty(), Reference: leaseReference},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke error = %v, want unsupported argument for transaction mismatch", err)
	}
	if len(selected) != 0 {
		t.Fatalf("versioned provider was accessed before transaction validation: %#v", selected)
	}
	if target.compareCalls != 0 || target.writes != 0 {
		t.Fatalf("CAS calls/writes = %d/%d, want 0/0", target.compareCalls, target.writes)
	}
	if got, _ := target.value.Int64(); got != 7 {
		t.Fatalf("Host value = %d, want unchanged 7", got)
	}
	wantEvents := []string{"lease:acquire", "lease:release:cas=0"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("lease events = %#v, want acquire/release without CAS %#v", events, wantEvents)
	}
}

func TestHostProcedureNegotiatesLeaseAndVersionedProviderAcrossDifferentAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostAliasCapabilityComposition",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "legacy", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "versioned", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "leased", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("0")},
			}, nil, "legacy = legacy + 1: versioned = versioned + 2: leased = leased + 3"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	target := &versionedHostArgumentReference{value: runtime.Long(7)}
	selected := []string{}
	events := []string{}
	legacy := &legacyAliasedScalarReference{identity: "composed-location", target: target}
	versioned := &orderedVersionedScalarAlias{
		identity: "composed-location", transaction: "host-db-transaction-1", name: "versioned", target: target, selected: &selected,
	}
	leaseReference := &leaseOnlyScalarAlias{
		legacyAliasedScalarReference: &legacyAliasedScalarReference{identity: "composed-location", target: target},
		target: target, transaction: "host-db-transaction-1", events: &events,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostAliasCapabilityComposition", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: legacy},
		{Value: runtime.Empty(), Reference: versioned},
		{Value: runtime.Empty(), Reference: leaseReference},
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if !reflect.DeepEqual(selected, []string{"read:versioned", "write:versioned"}) {
		t.Fatalf("versioned provider operations = %#v", selected)
	}
	wantEvents := []string{"lease:acquire", "lease:release:cas=1"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("lease provider events = %#v, want %#v", events, wantEvents)
	}
	if target.compareCalls != 1 || target.writes != 1 {
		t.Fatalf("versioned CAS calls/writes = %d/%d, want 1/1", target.compareCalls, target.writes)
	}
}

type partiallyAcquiredLeaseHostReference struct {
	events *[]string
	acquireErr error
	cleanupErr error
}

func (*partiallyAcquiredLeaseHostReference) Read() (runtime.Variant, error) { return runtime.Empty(), nil }
func (*partiallyAcquiredLeaseHostReference) Write(runtime.Variant) error { return nil }
func (*partiallyAcquiredLeaseHostReference) ArgumentReferenceIdentity() string { return "z-partial" }
func (r *partiallyAcquiredLeaseHostReference) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:partial")
	return func() error {
		*r.events = append(*r.events, "release:partial")
		return r.cleanupErr
	}, r.acquireErr
}

func TestAcquireHostArgumentLeasesCleansUpPartialLeaseReturnedWithError(t *testing.T) {
	events := []string{}
	firstCleanupErr := errors.New("first lease cleanup failed")
	partialAcquireErr := errors.New("partial lease acquisition failed")
	partialCleanupErr := errors.New("partial lease cleanup failed")
	first := &leaseAwareHostReference{
		identity: "a-first", value: runtime.Long(1), events: &events,
		releaseErr: firstCleanupErr,
	}
	partial := &partiallyAcquiredLeaseHostReference{
		events: &events, acquireErr: partialAcquireErr, cleanupErr: partialCleanupErr,
	}
	_, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "identity:a-first", reference: first},
		{key: "identity:z-partial", reference: partial},
	})
	if !errors.Is(err, partialAcquireErr) || !errors.Is(err, partialCleanupErr) || !errors.Is(err, firstCleanupErr) {
		t.Fatalf("acquisition error = %v; want acquisition and both cleanup failures", err)
	}
	var acquireErr *HostArgumentLeaseAcquireError
	if !errors.As(err, &acquireErr) {
		t.Fatalf("error type = %T, want *HostArgumentLeaseAcquireError", err)
	}
	if !errors.Is(acquireErr.CleanupError, partialCleanupErr) || !errors.Is(acquireErr.CleanupError, firstCleanupErr) {
		t.Fatalf("cleanup error = %v; want partial and prior lease cleanup failures", acquireErr.CleanupError)
	}
	want := []string{
		"acquire:a-first", "acquire:partial",
		"release:partial", "release:a-first",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("lease events = %#v, want LIFO cleanup %#v", events, want)
	}
	if first.held != 0 {
		t.Fatalf("previous lease remains held after partial acquisition failure: %d", first.held)
	}
}

type panickingPartialLeaseHostReference struct {
	events *[]string
	acquireErr error
	cleanupPanic error
}

func (*panickingPartialLeaseHostReference) Read() (runtime.Variant, error) { return runtime.Empty(), nil }
func (*panickingPartialLeaseHostReference) Write(runtime.Variant) error { return nil }
func (*panickingPartialLeaseHostReference) ArgumentReferenceIdentity() string { return "z-partial-panic" }
func (r *panickingPartialLeaseHostReference) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:partial-panic")
	return func() error {
		*r.events = append(*r.events, "release:partial-panic")
		panic(r.cleanupPanic)
	}, r.acquireErr
}

func TestAcquireHostArgumentLeasesAggregatesPartialCleanupPanic(t *testing.T) {
	events := []string{}
	priorCleanupErr := errors.New("prior lease release failed")
	acquireErr := errors.New("partial acquisition failed")
	partialCleanupPanic := errors.New("partial cleanup panic cause")
	first := &leaseAwareHostReference{
		identity: "a-first", value: runtime.Long(1), events: &events,
		releaseErr: priorCleanupErr,
	}
	partial := &panickingPartialLeaseHostReference{events: &events, acquireErr: acquireErr, cleanupPanic: partialCleanupPanic}
	_, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "identity:a-first", reference: first},
		{key: "identity:z-partial-panic", reference: partial},
	})
	if !errors.Is(err, acquireErr) || !errors.Is(err, priorCleanupErr) {
		t.Fatalf("acquisition error = %v; want acquisition and prior cleanup errors", err)
	}
	var acquireFailure *HostArgumentLeaseAcquireError
	if !errors.As(err, &acquireFailure) {
		t.Fatalf("error type = %T, want *HostArgumentLeaseAcquireError", err)
	}
	if acquireFailure.CleanupError == nil || !errors.Is(acquireFailure.CleanupError, partialCleanupPanic) {
		t.Fatalf("cleanup error = %v, want partial cleanup panic cause in error chain", acquireFailure.CleanupError)
	}
	if !errors.Is(acquireFailure.CleanupError, priorCleanupErr) {
		t.Fatalf("cleanup error does not preserve prior lease failure: %v", acquireFailure.CleanupError)
	}
	want := []string{
		"acquire:a-first", "acquire:partial-panic",
		"release:partial-panic", "release:a-first",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("lease events = %#v, want %#v", events, want)
	}
	if first.held != 0 {
		t.Fatalf("prior lease remains held after partial cleanup panic: %d", first.held)
	}
}


type nestedInvocationHostReference struct {
	value  runtime.Variant
	onRead func() error
	reads  int
	writes int
}

func (r *nestedInvocationHostReference) Read() (runtime.Variant, error) {
	r.reads++
	if r.onRead != nil {
		callback := r.onRead
		r.onRead = nil
		if err := callback(); err != nil {
			return runtime.Variant{}, err
		}
	}
	return r.value.Clone(), nil
}

func (r *nestedInvocationHostReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *nestedInvocationHostReference) ArgumentReferenceIdentity() string {
	return "nested-outer"
}

func TestHostProcedureNestedInvocationIsRejectedAndOuterModuleContextSurvives(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	outerModule := &ast.Module{
		Name: "OuterReentrantModule",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("OffsetBy", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "OffsetBy = 10"),
			procedure("Run", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + OffsetBy()"),
		},
	}
	innerModule := &ast.Module{
		Name: "InnerReentrantModule",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("OffsetBy", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "OffsetBy = 100"),
			procedure("Run", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + OffsetBy()"),
		},
	}
	if err := ctx.RegisterModule(outerModule); err != nil {
		t.Fatalf("register outer module: %v", err)
	}
	if err := ctx.RegisterModule(innerModule); err != nil {
		t.Fatalf("register inner module: %v", err)
	}

	events := []string{}
	innerReference := &leaseAwareHostReference{
		identity: "inner-reentrant-value", value: runtime.Long(1), events: &events,
	}
	outerReference := &nestedInvocationHostReference{value: runtime.Long(1)}
	var nestedErr error
	outerReference.onRead = func() error {
		_, _, nestedErr = ctx.InvokePublicProcedureWithHostArguments(
			"InnerReentrantModule", "Run",
			[]HostCallArgument{{Value: runtime.Empty(), Reference: innerReference}},
		)
		return nil // The Host callback observes and accepts the nested rejection.
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"OuterReentrantModule", "Run",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: outerReference}},
	)
	if err != nil {
		t.Fatalf("outer invocation: %v", err)
	}
	if !errors.Is(nestedErr, ErrHostArgumentInvocationReentrant) {
		t.Fatalf("nested invocation error = %v, want ErrHostArgumentInvocationReentrant", nestedErr)
	}
	if got, _ := innerReference.value.Int64(); got != 1 {
		t.Fatalf("inner value = %d, want untouched 1 after rejected re-entry", got)
	}
	if got, _ := outerReference.value.Int64(); got != 11 {
		t.Fatalf("outer value = %d, want 11 (outer module's Step)", got)
	}
	if outerReference.reads != 1 || outerReference.writes != 1 {
		t.Fatalf("outer Host read/write counts = %d/%d, want 1/1", outerReference.reads, outerReference.writes)
	}
	if innerReference.held != 0 {
		t.Fatalf("inner lease remains held after nested invocation: %d", innerReference.held)
	}
	if ctx.currentModule != nil || ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter state leaked after nested invocation: module=%v callDepth=%d executeDepth=%d callStack=%d",
			ctx.currentModule, ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}
}

type nestedFailingInvocationHostReference struct {
	value runtime.Variant
	onRead func() error
	held int
	writes int
}

func (r *nestedFailingInvocationHostReference) Read() (runtime.Variant, error) {
	if r.onRead != nil {
		callback := r.onRead
		r.onRead = nil
		if err := callback(); err != nil {
			return runtime.Variant{}, err
		}
	}
	return r.value.Clone(), nil
}

func (r *nestedFailingInvocationHostReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *nestedFailingInvocationHostReference) ArgumentReferenceIdentity() string {
	return "nested-failing-outer"
}

func (r *nestedFailingInvocationHostReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.held--
		return nil
	}, nil
}

func TestHostProcedureNestedInvocationIsRejectedWithoutCorruptingOuterInvocation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	outerModule := &ast.Module{
		Name: "OuterAfterNestedFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("OffsetBy", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "OffsetBy = 10"),
			procedure("Run", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + OffsetBy()"),
		},
	}
	innerModule := &ast.Module{
		Name: "InnerRaisesRuntimeError",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Fail", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1\nErr.Raise 722, \"nested.failure\", \"inner procedure failed\""),
		},
	}
	if err := ctx.RegisterModule(outerModule); err != nil {
		t.Fatalf("register outer module: %v", err)
	}
	if err := ctx.RegisterModule(innerModule); err != nil {
		t.Fatalf("register inner module: %v", err)
	}
	events := []string{}
	innerReference := &leaseAwareHostReference{
		identity: "nested-failing-inner", value: runtime.Long(1), events: &events,
	}
	outerReference := &nestedFailingInvocationHostReference{value: runtime.Long(1)}
	var nestedErr error
	outerReference.onRead = func() error {
		_, _, nestedErr = ctx.InvokePublicProcedureWithHostArguments(
			"InnerRaisesRuntimeError", "Fail",
			[]HostCallArgument{{Value: runtime.Empty(), Reference: innerReference}},
		)
		return nil // The Host callback observes and accepts the nested rejection.
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"OuterAfterNestedFailure", "Run",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: outerReference}},
	)
	if err != nil {
		t.Fatalf("outer invocation: %v", err)
	}
	if !errors.Is(nestedErr, ErrHostArgumentInvocationReentrant) {
		t.Fatalf("nested invocation error = %v, want ErrHostArgumentInvocationReentrant", nestedErr)
	}
	if got, _ := outerReference.value.Int64(); got != 11 {
		t.Fatalf("outer value = %d, want 11", got)
	}
	if innerReference.held != 0 {
		t.Fatalf("inner lease remains held: %d", innerReference.held)
	}
	if got, _ := innerReference.value.Int64(); got != 1 {
		t.Fatalf("inner Host value = %d, want 1 because failed VBA execution must not commit staging", got)
	}
	if ctx.currentModule != nil || ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter state leaked: module=%v callDepth=%d executeDepth=%d callStack=%d",
			ctx.currentModule, ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}
}
func TestHostProcedureNestedInvocationRejectsBeforeInnerHostCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	outerModule := &ast.Module{
		Name: "OuterAfterNestedPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 10"),
		},
	}
	innerModule := &ast.Module{
		Name: "InnerHostReadPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(outerModule); err != nil {
		t.Fatalf("register outer module: %v", err)
	}
	if err := ctx.RegisterModule(innerModule); err != nil {
		t.Fatalf("register inner module: %v", err)
	}
	innerReference := &panicReadLeaseHostReference{panicValue: "inner Host Read exploded"}
	outerReference := &nestedFailingInvocationHostReference{value: runtime.Long(1)}
	var nestedErr error
	outerReference.onRead = func() error {
		// The panicking reference is never read: re-entry is rejected while the
		// outer invocation is still in flight, so the panic payload of the inner
		// adapters cannot escape into the outer frame.
		_, _, nestedErr = ctx.InvokePublicProcedureWithHostArguments(
			"InnerHostReadPanic", "Run",
			[]HostCallArgument{{Value: runtime.Empty(), Reference: innerReference}},
		)
		return nil
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"OuterAfterNestedPanic", "Run",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: outerReference}},
	)
	if err != nil {
		t.Fatalf("outer invocation: %v", err)
	}
	if !errors.Is(nestedErr, ErrHostArgumentInvocationReentrant) {
		t.Fatalf("nested invocation error = %v, want ErrHostArgumentInvocationReentrant", nestedErr)
	}
	if innerReference.reads != 0 {
		t.Fatalf("inner Host Reads = %d, want 0 because re-entry is rejected before any callback", innerReference.reads)
	}
	if got, _ := outerReference.value.Int64(); got != 11 {
		t.Fatalf("outer value = %d, want 11", got)
	}
	if innerReference.held != 0 {
		t.Fatalf("inner Lease count = %d, want 0", innerReference.held)
	}
	if outerReference.held != 0 {
		t.Fatalf("outer Lease count = %d, want 0", outerReference.held)
	}
	if outerReference.writes != 1 {
		t.Fatalf("outer Host writes = %d, want 1 because the outer invocation still commits", outerReference.writes)
	}
	if ctx.currentModule != nil || ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter state leaked: module=%v callDepth=%d executeDepth=%d callStack=%d",
			ctx.currentModule, ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}
}

func TestHostProcedurePreservesNonErrorInvocationPanicPayloadAndLeaseReleaseFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostInvocationNonErrorPanicCleanup",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	// Non-error panic payloads cannot participate in errors.Is/As. They must
	// remain available verbatim through the structured panic wrapper instead.
	panicValue := "host read panic payload"
	cleanupFailure := errors.New("lease release failed after non-error panic")
	reference := &panicReadLeaseHostReference{
		identity: "non-error-panic-location", panicValue: panicValue, releaseErr: cleanupFailure,
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments("HostInvocationNonErrorPanicCleanup", "Mutate", []HostCallArgument{
			{Value: runtime.Empty(), Reference: reference},
		})
	}()
	if recovered == nil {
		t.Fatal("expected Host Read panic to propagate")
	}
	panicErr, ok := recovered.(*HostArgumentInvocationPanicError)
	if !ok {
		t.Fatalf("recovered panic = %T, want *HostArgumentInvocationPanicError (%v)", recovered, recovered)
	}
	if panicErr.Value != panicValue {
		t.Fatalf("original panic payload = %#v, want %#v", panicErr.Value, panicValue)
	}
	if !errors.Is(panicErr, cleanupFailure) {
		t.Fatalf("panic wrapper does not expose lease cleanup failure: %v", panicErr)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(panicErr, &releaseErr) {
		t.Fatalf("cleanup error = %T, want *HostArgumentLeaseReleaseError", panicErr.CleanupError)
	}
	if releaseErr.WritesCommitted {
		t.Fatal("Host writes must not be reported committed when Read panicked")
	}
	if reference.held != 0 {
		t.Fatalf("lease count after panic = %d, want 0", reference.held)
	}
	if reference.writes != 0 {
		t.Fatalf("Host writes after Read panic = %d, want 0", reference.writes)
	}
}

func TestHostProcedureAggregatesMultipleLeaseReleaseFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseMultipleReleaseFailures",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: second = second + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	firstReleaseFailure := errors.New("first location release failed")
	secondReleaseFailure := errors.New("second location release failed")
	first := &leaseAwareHostReference{
		identity: "a-location", value: runtime.Long(1), events: &events,
		releaseErr: firstReleaseFailure,
	}
	second := &leaseAwareHostReference{
		identity: "z-location", value: runtime.Long(2), events: &events,
		releaseErr: secondReleaseFailure,
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseMultipleReleaseFailures", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected both lease release failures to be reported")
	}
	if !errors.Is(err, firstReleaseFailure) {
		t.Fatalf("error chain does not expose first release failure: %v", err)
	}
	if !errors.Is(err, secondReleaseFailure) {
		t.Fatalf("error chain does not expose second release failure: %v", err)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) {
		t.Fatalf("error = %T, want *HostArgumentLeaseReleaseError: %v", err, err)
	}
	if !releaseErr.WritesCommitted {
		t.Fatal("release failures after successful write-back must report committed writes")
	}

	want := []string{
		"acquire:a-location", "acquire:z-location",
		"read:a-location", "read:z-location",
		"write:a-location", "write:z-location",
		"release:z-location", "release:a-location",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("held lease counts = %d/%d, want 0/0", first.held, second.held)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first committed value = %d, want 11", got)
	}
	if got, _ := second.value.Int64(); got != 22 {
		t.Fatalf("second committed value = %d, want 22", got)
	}
}

type panicReadWithReleaseFailureHostReference struct {
	identity string
	events *[]string
	held int
	panicValue any
	releaseErr error
}

func (r *panicReadWithReleaseFailureHostReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *panicReadWithReleaseFailureHostReference) Read() (runtime.Variant, error) {
	*r.events = append(*r.events, "read:"+r.identity)
	panic(r.panicValue)
}

func (*panicReadWithReleaseFailureHostReference) Write(runtime.Variant) error {
	return errors.New("Write must not run after Host Read panic")
}

func (r *panicReadWithReleaseFailureHostReference) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:"+r.identity)
	r.held++
	return func() error {
		*r.events = append(*r.events, "release:"+r.identity)
		r.held--
		return r.releaseErr
	}, nil
}

func TestHostProcedurePanicPreservesMultipleLeaseReleaseFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostPanicMultipleLeaseReleaseFailures",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1: second = second + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	panicValue := "Host Read panic before VBA execution"
	firstReleaseFailure := errors.New("first lease release failed during panic cleanup")
	secondReleaseFailure := errors.New("second lease release failed during panic cleanup")
	first := &panicReadWithReleaseFailureHostReference{
		identity: "a-first", events: &events, panicValue: panicValue,
		releaseErr: firstReleaseFailure,
	}
	second := &panicReadWithReleaseFailureHostReference{
		identity: "z-second", events: &events, panicValue: panicValue,
		releaseErr: secondReleaseFailure,
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments("HostPanicMultipleLeaseReleaseFailures", "Mutate", []HostCallArgument{
			{Value: runtime.Empty(), Reference: first},
			{Value: runtime.Empty(), Reference: second},
		})
	}()
	panicErr, ok := recovered.(*HostArgumentInvocationPanicError)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want *HostArgumentInvocationPanicError", recovered, recovered)
	}
	if panicErr.Value != panicValue {
		t.Fatalf("panic payload = %#v, want %#v", panicErr.Value, panicValue)
	}
	if !errors.Is(panicErr, firstReleaseFailure) {
		t.Fatalf("panic error chain lost first release failure: %v", panicErr)
	}
	if !errors.Is(panicErr, secondReleaseFailure) {
		t.Fatalf("panic error chain lost second release failure: %v", panicErr)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(panicErr, &releaseErr) {
		t.Fatalf("cleanup error = %T, want *HostArgumentLeaseReleaseError", panicErr.CleanupError)
	}
	if releaseErr.WritesCommitted {
		t.Fatal("writes must not be marked committed when Host Read panics")
	}
	want := []string{
		"acquire:a-first", "acquire:z-second",
		"read:a-first",
		"release:z-second", "release:a-first",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("held lease counts = %d/%d, want 0/0", first.held, second.held)
	}
}

func TestHostProcedureAggregatesReleasePanicAndReturnedError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseMixedReleaseFailures",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: second = second + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	returnedFailure := errors.New("first lease returned release failure")
	releasePanic := errors.New("second lease release panic failure")
	first := &leaseAwareHostReference{
		identity: "a-returned-error", value: runtime.Long(1), events: &events,
		releaseErr: returnedFailure,
	}
	second := &panicOnReleaseLeaseReference{
		identity: "z-release-panic", value: runtime.Long(2), events: &events,
		releasePanic: releasePanic,
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseMixedReleaseFailures", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected returned release error and release panic to be aggregated")
	}
	if !errors.Is(err, returnedFailure) {
		t.Fatalf("error chain lost returned release failure: %v", err)
	}
	if !errors.Is(err, releasePanic) {
		t.Fatalf("error chain lost panic payload: %v", err)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) {
		t.Fatalf("error = %T, want *HostArgumentLeaseReleaseError", err)
	}
	if !releaseErr.WritesCommitted {
		t.Fatal("successful Host write-back must remain committed despite cleanup failures")
	}
	want := []string{
		"acquire:a-returned-error", "acquire:z-release-panic",
		"read:a-returned-error", "read:z-release-panic",
		"write:a-returned-error", "write:z-release-panic",
		"release:z-release-panic", "release:a-returned-error",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("held lease counts = %d/%d, want 0/0", first.held, second.held)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first committed value = %d, want 11", got)
	}
	if got, _ := second.value.Int64(); got != 22 {
		t.Fatalf("second committed value = %d, want 22", got)
	}
}

func TestHostProcedureAcquirePanicAggregatesMultiplePriorLeaseCleanupFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostAcquirePanicMultipleCleanupFailures",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "third", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1: second = second + 1: third = third + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	firstReleaseErr := errors.New("first prior lease release returned error")
	secondReleasePanic := errors.New("second prior lease release panicked")
	acquirePanic := errors.New("third lease acquisition panicked")
	first := &leaseAwareHostReference{
		identity: "a-first", value: runtime.Long(1), events: &events,
		releaseErr: firstReleaseErr,
	}
	second := &panicOnReleaseLeaseReference{
		identity: "b-second", value: runtime.Long(2), events: &events,
		releasePanic: secondReleasePanic,
	}
	third := &leaseAwareHostReference{
		identity: "z-third", value: runtime.Long(3), events: &events,
		acquirePanic: acquirePanic,
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments("HostAcquirePanicMultipleCleanupFailures", "Mutate", []HostCallArgument{
			{Value: runtime.Empty(), Reference: first},
			{Value: runtime.Empty(), Reference: second},
			{Value: runtime.Empty(), Reference: third},
		})
	}()
	panicErr, ok := recovered.(*HostArgumentLeaseAcquirePanicError)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want *HostArgumentLeaseAcquirePanicError", recovered, recovered)
	}
	if panicErr.Key != "identity:z-third" {
		t.Fatalf("panic key = %q, want identity:z-third", panicErr.Key)
	}
	if panicErr.Value != acquirePanic {
		t.Fatalf("panic payload = %#v, want %#v", panicErr.Value, acquirePanic)
	}
	for _, cause := range []error{acquirePanic, firstReleaseErr, secondReleasePanic} {
		if !errors.Is(panicErr, cause) {
			t.Errorf("panic error chain does not expose %q: %v", cause, panicErr)
		}
	}
	want := []string{
		"acquire:a-first", "acquire:b-second", "acquire:z-third",
		"release:b-second", "release:a-first",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if first.held != 0 || second.held != 0 || third.held != 0 {
		t.Fatalf("held lease counts = %d/%d/%d, want 0/0/0", first.held, second.held, third.held)
	}
	if first.writes != 0 {
		t.Fatalf("first Host writes = %d, want 0", first.writes)
	}
}

func TestAcquireHostArgumentLeasesRejectsNilReleaseAndCleansPriorLeases(t *testing.T) {
	events := []string{}
	cleanupFailure := errors.New("prior lease cleanup failed")
	first := &leaseAwareHostReference{
		identity: "a-first", value: runtime.Long(1), events: &events, releaseErr: cleanupFailure,
	}
	second := &nilReleaseHostReference{events: &events}
	_, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "identity:a-first", reference: first},
		{key: "identity:z-nil-release", reference: second},
	})
	var acquireErr *HostArgumentLeaseAcquireError
	if !errors.As(err, &acquireErr) {
		t.Fatalf("error = %T (%v), want *HostArgumentLeaseAcquireError", err, err)
	}
	if acquireErr.Key != "identity:z-nil-release" {
		t.Fatalf("failed key = %q, want identity:z-nil-release", acquireErr.Key)
	}
	if acquireErr.Cause == nil || !strings.Contains(acquireErr.Cause.Error(), "nil release function") {
		t.Fatalf("acquisition cause = %v, want nil release function", acquireErr.Cause)
	}
	if !errors.Is(err, cleanupFailure) {
		t.Fatalf("error chain does not expose prior cleanup failure: %v", err)
	}
	want := []string{"acquire:a-first", "acquire:nil-release", "release:a-first"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if first.held != 0 {
		t.Fatalf("prior lease held = %d, want 0", first.held)
	}
}
type typedNilLeaseProvider struct{}
func (*typedNilLeaseProvider) Read() (runtime.Variant, error) { return runtime.Empty(), nil }
func (*typedNilLeaseProvider) Write(runtime.Variant) error { return nil }
func (*typedNilLeaseProvider) ArgumentReferenceIdentity() string { return "z-typed-nil" }
func (*typedNilLeaseProvider) AcquireArgumentLease() (func() error, error) { panic("typed nil provider must not be invoked") }

func TestAcquireHostArgumentLeasesRejectsTypedNilProviderBeforeAcquiringAnyLease(t *testing.T) {
	events := []string{}
	first := &leaseAwareHostReference{identity: "a-first", value: runtime.Long(1), events: &events}
	var typedNil *typedNilLeaseProvider
	_, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "identity:a-first", reference: first},
		{key: "identity:z-typed-nil", reference: typedNil},
	})
	var acquireErr *HostArgumentLeaseAcquireError
	if !errors.As(err, &acquireErr) {
		t.Fatalf("error = %T (%v), want *HostArgumentLeaseAcquireError", err, err)
	}
	if acquireErr.Key != "identity:z-typed-nil" {
		t.Fatalf("failed key = %q, want identity:z-typed-nil", acquireErr.Key)
	}
	if acquireErr.Cause == nil || !strings.Contains(acquireErr.Cause.Error(), "nil Host ByRef lease provider") {
		t.Fatalf("cause = %v, want typed-nil provider diagnostic", acquireErr.Cause)
	}
	if len(events) != 0 || first.held != 0 {
		t.Fatalf("provider validation must precede all acquisition; events=%#v held=%d", events, first.held)
	}
}

type changingIdentityHostReference struct {
	*leaseAwareHostReference
	identityCalls int
}

func (r *changingIdentityHostReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	if r.identityCalls == 1 {
		return "stable-location"
	}
	return "identity-changed-after-first-sample"
}

func TestHostProcedureSamplesByRefIdentityOnceBeforeLeaseAcquisition(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostIdentitySnapshot",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	base := &leaseAwareHostReference{
		identity: "stable-location", value: runtime.Long(41), events: &events,
	}
	reference := &changingIdentityHostReference{leaseAwareHostReference: base}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostIdentitySnapshot", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke Host procedure: %v", err)
	}
	if reference.identityCalls != 1 {
		t.Fatalf("ArgumentReferenceIdentity calls = %d, want exactly one", reference.identityCalls)
	}
	if got, _ := base.value.Int64(); got != 42 {
		t.Fatalf("committed Host value = %d, want 42", got)
	}
	if base.writes != 1 || base.held != 0 {
		t.Fatalf("writes/held = %d/%d, want 1/0", base.writes, base.held)
	}
	want := []string{
		"acquire:stable-location",
		"read:stable-location",
		"write:stable-location",
		"release:stable-location",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("Host events = %#v, want %#v", events, want)
	}
}
func TestHostProcedureRejectsTypedNilByRefReferenceBeforeCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTypedNilReference",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	var reference *typedNilLeaseProvider
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostTypedNilReference", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke error = %T (%v), want ErrUnsupportedArgument", err, err)
	}
	if err == nil || !strings.Contains(err.Error(), "nil Host reference") {
		t.Fatalf("invoke error = %v, want nil Host reference diagnostic", err)
	}
}

type transactionIdentityProbe struct {
	identity string
	calls int
	value string
}

func (r *transactionIdentityProbe) Read() (runtime.Variant, error) { return runtime.Empty(), nil }
func (r *transactionIdentityProbe) Write(runtime.Variant) error { return nil }
func (r *transactionIdentityProbe) ArgumentReferenceIdentity() string { return r.identity }
func (r *transactionIdentityProbe) HostArgumentTransactionIdentity() string {
	r.calls++
	if r.calls == 1 {
		return r.value
	}
	return r.value + "-changed"
}

func TestHostArgumentTransactionIdentityValidationSamplesEachCallbackOnce(t *testing.T) {
	lease := &transactionIdentityProbe{identity: "shared-location", value: "transaction-1"}
	versioned := &transactionIdentityProbe{identity: "shared-location", value: "transaction-1"}
	matched, err := hostArgumentTransactionIdentitiesMatch(lease, versioned)
	if err != nil || !matched {
		t.Fatalf("matching transaction identities were rejected: matched=%v err=%v", matched, err)
	}
	if lease.calls != 1 || versioned.calls != 1 {
		t.Fatalf("transaction identity callback counts = %d/%d, want 1/1", lease.calls, versioned.calls)
	}

	lease = &transactionIdentityProbe{identity: "shared-location", value: "transaction-1"}
	versioned = &transactionIdentityProbe{identity: "shared-location", value: "transaction-2"}
	matched, err = hostArgumentTransactionIdentitiesMatch(lease, versioned)
	if err != nil || matched {
		t.Fatalf("different transaction identities were accepted: matched=%v err=%v", matched, err)
	}
	if lease.calls != 1 || versioned.calls != 1 {
		t.Fatalf("mismatch callback counts = %d/%d, want 1/1", lease.calls, versioned.calls)
	}

	lease = &transactionIdentityProbe{identity: "shared-location", value: ""}
	versioned = &transactionIdentityProbe{identity: "shared-location", value: "transaction-1"}
	matched, err = hostArgumentTransactionIdentitiesMatch(lease, versioned)
	if err != nil || matched {
		t.Fatalf("empty transaction identity was accepted: matched=%v err=%v", matched, err)
	}
	if lease.calls != 1 || versioned.calls != 1 {
		t.Fatalf("empty callback counts = %d/%d, want 1/1", lease.calls, versioned.calls)
	}
}


type panickingHostIdentityReference struct {
	panicValue       error
	identityCalls    int
	transactionCalls int
}

func (r *panickingHostIdentityReference) Read() (runtime.Variant, error) { return runtime.Empty(), nil }
func (r *panickingHostIdentityReference) Write(runtime.Variant) error { return nil }
func (r *panickingHostIdentityReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	panic(r.panicValue)
}
func (r *panickingHostIdentityReference) HostArgumentTransactionIdentity() string {
	r.transactionCalls++
	panic(r.panicValue)
}

func TestHostArgumentIdentityCallbacksConvertPanicsToStructuredErrors(t *testing.T) {
	panicValue := errors.New("identity adapter panic")
	reference := &panickingHostIdentityReference{panicValue: panicValue}

	_, err := sampleHostArgumentIdentity(reference)
	var capabilityErr *HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityErr) || capabilityErr.Capability != "identity" {
		t.Fatalf("identity panic error = %#v, want structured identity panic", err)
	}
	if !errors.Is(err, panicValue) {
		t.Fatalf("identity panic cause %v is not discoverable", err)
	}
	if reference.identityCalls != 1 {
		t.Fatalf("identity callback calls = %d, want 1", reference.identityCalls)
	}

	matched, err := hostArgumentTransactionIdentitiesMatch(reference, reference)
	if matched {
		t.Fatal("panicking transaction identity callbacks must not match")
	}
	if !errors.As(err, &capabilityErr) || capabilityErr.Capability != "transaction identity" {
		t.Fatalf("transaction identity panic error = %#v, want structured capability panic", err)
	}
	if !errors.Is(err, panicValue) {
		t.Fatalf("transaction identity panic cause %v is not discoverable", err)
	}
	if reference.transactionCalls != 1 {
		t.Fatalf("transaction identity callback calls = %d, want 1", reference.transactionCalls)
	}
}


func TestHostProcedureReportsInconsistentStorageWhenRollbackAndLeaseReleaseFail(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseRollbackAndReleaseFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: second = second + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	writeFailure := errors.New("second Host write failed")
	rollbackFailure := errors.New("first Host rollback failed")
	releaseFailure := errors.New("first Host lease release failed")
	events := []string{}
	first := &leaseAwareHostReference{
		identity: "a-first", value: runtime.Long(1), events: &events,
		writeErrAt: map[int]error{2: rollbackFailure},
		releaseErr: releaseFailure,
	}
	second := &leaseAwareHostReference{
		identity: "z-second", value: runtime.Long(2), events: &events,
		writeErrAt: map[int]error{1: writeFailure},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseRollbackAndReleaseFailure", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	for _, cause := range []error{writeFailure, rollbackFailure, releaseFailure} {
		if !errors.Is(err, cause) {
			t.Errorf("aggregate error %v does not preserve cause %q", err, cause)
		}
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) || writeErr.InputIndex != 2 {
		t.Fatalf("aggregate error does not preserve primary write failure: %#v", err)
	}
	if !writeErr.StorageMayBeInconsistent() || len(writeErr.RollbackErrors) != 1 {
		t.Fatalf("failed rollback must report inconsistent storage: %#v", writeErr.RollbackErrors)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) {
		t.Fatalf("aggregate error does not expose lease release failure: %v", err)
	}
	if releaseErr.WritesCommitted {
		t.Fatal("partially committed transaction must not report all writes committed")
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("held lease counts = %d/%d, want 0/0", first.held, second.held)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first value = %d, want 11 after failed rollback", got)
	}
	if got, _ := second.value.Int64(); got != 2 {
		t.Fatalf("second value = %d, want original 2", got)
	}
	// Legacy Write may mutate before failing, so the failing location is
	// compensated too (see TestHostProcedureLegacyWritePanicAttemptsCurrentLocationCompensation):
	// first gets its committed write plus its failed rollback, second gets the
	// failed write plus its best-effort compensation.
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("Host writes first/second = %d/%d, want 2/2", first.writes, second.writes)
	}
	wantEvents := []string{
		"acquire:a-first", "acquire:z-second",
		"read:a-first", "read:z-second",
		"write:a-first", "write:z-second", "write:z-second", "write:a-first",
		"release:z-second", "release:a-first",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("events = %#v, want %#v", events, wantEvents)
	}
}

func TestHostLeaseAcquisitionPanicCleansEarlierLeasesAndPreservesCleanupFailure(t *testing.T) {
	events := []string{}
	cleanupPanic := errors.New("earlier lease cleanup panic")
	acquirePanic := errors.New("later lease acquisition panic")
	first := &panicOnReleaseLeaseReference{
		identity: "a-first", value: runtime.Long(1), events: &events,
		releasePanic: cleanupPanic,
	}
	second := &leaseAwareHostReference{
		identity: "z-second", value: runtime.Long(2), events: &events,
		acquirePanic: acquirePanic,
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = acquireHostArgumentLeases([]hostArgumentLeaseRequest{
			{key: "a-first", reference: first},
			{key: "z-second", reference: second},
		})
	}()
	panicErr, ok := recovered.(*HostArgumentLeaseAcquirePanicError)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want *HostArgumentLeaseAcquirePanicError", recovered, recovered)
	}
	if panicErr.Key != "z-second" || !errors.Is(panicErr, acquirePanic) {
		t.Fatalf("panic error key/cause = %q / %v; want z-second and acquisition panic", panicErr.Key, recovered)
	}
	if !errors.Is(panicErr.CleanupError, cleanupPanic) {
		t.Fatalf("cleanup error = %v; want earlier lease cleanup panic", panicErr.CleanupError)
	}
	want := []string{"acquire:a-first", "acquire:z-second", "release:a-first"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("lease events = %#v; want %#v", events, want)
	}
	if first.held != 0 {
		t.Fatalf("earlier lease remains held after acquisition panic: %d", first.held)
	}
}


func TestAcquireHostArgumentLeasesRetainsFailedReleaseForRetry(t *testing.T) {
	events := []string{}
	reference := &retryableHostLeaseReference{
		identity: "same-location",
		value:    runtime.Long(1),
		events:   &events,
	}
	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "identity:same-location", reference: reference},
	})
	if err != nil {
		t.Fatalf("acquire leases: %v", err)
	}
	if reference.held != 1 {
		t.Fatalf("lease held after acquisition = %d, want 1", reference.held)
	}

	firstErr := release()
	if !errors.Is(firstErr, errTransientHostLeaseRelease) {
		t.Fatalf("first release error = %v, want the transient release failure", firstErr)
	}
	if reference.held != 1 {
		t.Fatalf("lease held after failed release = %d, want 1 (the adapter never relinquished it)", reference.held)
	}

	// A release error keeps the exact callback reachable so cleanup can be
	// retried; the retry must succeed without releasing an already-released
	// location a second time.
	if retryErr := release(); retryErr != nil {
		t.Fatalf("retry release = %v, want nil", retryErr)
	}
	if reference.held != 0 {
		t.Fatalf("lease held after retry = %d, want 0", reference.held)
	}
	// Once every obligation is retired, further cleanup is a no-op.
	if thirdErr := release(); thirdErr != nil {
		t.Fatalf("third release = %v, want nil idempotent result", thirdErr)
	}

	want := []string{
		"acquire:same-location",
		"release:same-location", // transient failure keeps the obligation
		"release:same-location", // retry retires it
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("Host callbacks = %#v, want %#v", events, want)
	}
	if reference.held != 0 {
		t.Fatalf("lease held after repeated release = %d, want 0", reference.held)
	}
}


type countingHostArgumentReference struct {
	identityCalls int
	readCalls int
	writeCalls int
}

func (r *countingHostArgumentReference) Read() (runtime.Variant, error) {
	r.readCalls++
	return runtime.Long(1), nil
}

func (r *countingHostArgumentReference) Write(runtime.Variant) error {
	r.writeCalls++
	return nil
}

func (r *countingHostArgumentReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	return "counting-location"
}

func TestHostInvalidNamedMappingDoesNotInspectOrReadByRefReferences(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostNamedMappingPreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutatePair", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "amount", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
			}, nil, "target = target + amount"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		supplied []HostCallArgument
	}{
		{
			name: "duplicate named argument",
			supplied: []HostCallArgument{
				{Name: "target", Value: runtime.Long(1), Reference: &countingHostArgumentReference{}},
				{Name: "target", Value: runtime.Long(2)},
			},
		},
		{
			name: "unknown named argument",
			supplied: []HostCallArgument{
				{Name: "target", Value: runtime.Long(1), Reference: &countingHostArgumentReference{}},
				{Name: "unknown", Value: runtime.Long(2)},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reference := &countingHostArgumentReference{}
			tc.supplied[0].Reference = reference
			_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostNamedMappingPreflight", "MutatePair", tc.supplied)
			if !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("invoke error = %v, want ErrUnsupportedArgument", err)
			}
			if reference.identityCalls != 0 || reference.readCalls != 0 || reference.writeCalls != 0 {
				t.Fatalf("invalid call touched Host reference: identity/read/write = %d/%d/%d, want 0/0/0",
					reference.identityCalls, reference.readCalls, reference.writeCalls)
			}
		})
	}
}


var errTransientHostLeaseRelease = errors.New("transient Host lease release failure")

type retryableHostLeaseReference struct {
	identity string
	value runtime.Variant
	held int
	releaseAttempts int
	events *[]string
}

func (r *retryableHostLeaseReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *retryableHostLeaseReference) Write(value runtime.Variant) error {
	if r.held != 1 {
		return errors.New("Host write occurred without the invocation lease")
	}
	r.value = value.Clone()
	return nil
}

func (r *retryableHostLeaseReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *retryableHostLeaseReference) AcquireArgumentLease() (func() error, error) {
	if r.events != nil {
		*r.events = append(*r.events, "acquire:"+r.identity)
	}
	r.held++
	return func() error {
		r.releaseAttempts++
		if r.events != nil {
			*r.events = append(*r.events, "release:"+r.identity)
		}
		if r.releaseAttempts == 1 {
			// Model an unlock/lease-release operation that failed before
			// relinquishing the external resource.
			return errTransientHostLeaseRelease
		}
		r.held--
		return nil
	}, nil
}

func TestHostProcedureRetainsFailedLeaseReleaseUntilContextCloseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseCleanupRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	reference := &retryableHostLeaseReference{
		identity: "retryable-location",
		value: runtime.Long(41),
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostLeaseCleanupRetry", "Mutate",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(err, errTransientHostLeaseRelease) {
		t.Fatalf("invocation error = %v, want transient lease release failure", err)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) || !releaseErr.WritesCommitted {
		t.Fatalf("invocation error = %#v, want committed-write lease release error", err)
	}
	if got, _ := reference.value.Int64(); got != 42 {
		t.Fatalf("Host value = %d, want committed value 42", got)
	}
	if reference.held != 1 || reference.releaseAttempts != 1 {
		t.Fatalf("after invocation: held=%d release attempts=%d, want 1 and 1", reference.held, reference.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host lease cleanups = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if reference.held != 0 || reference.releaseAttempts != 2 {
		t.Fatalf("after context Close: held=%d release attempts=%d, want 0 and 2", reference.held, reference.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host lease cleanups after retry = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if reference.releaseAttempts != 2 {
		t.Fatalf("successful lease release was repeated: attempts=%d, want 2", reference.releaseAttempts)
	}
}


func TestHostProcedureTransfersFailedLeaseCleanupWhenLaterAcquirePanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseAcquirePanicCleanupRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1: second = second + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	acquirePanic := errors.New("later Host lease acquisition panicked")
	events := []string{}
	first := &retryableHostLeaseReference{
		identity: "a-first", value: runtime.Long(10), events: &events,
	}
	second := &leaseAwareHostReference{
		identity: "z-second", value: runtime.Long(20),
		events: &events, acquirePanic: acquirePanic,
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = ctx.InvokePublicProcedureWithHostArguments(
			"HostLeaseAcquirePanicCleanupRetry", "Mutate",
			[]HostCallArgument{
				{Value: runtime.Empty(), Reference: first},
				{Value: runtime.Empty(), Reference: second},
			},
		)
	}()

	panicErr, ok := recovered.(*HostArgumentLeaseAcquirePanicError)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want *HostArgumentLeaseAcquirePanicError", recovered, recovered)
	}
	if panicErr.Key != "identity:z-second" || !errors.Is(panicErr, acquirePanic) {
		t.Fatalf("panic key/cause = %q / %v, want identity:z-second and original panic", panicErr.Key, recovered)
	}
	if !errors.Is(panicErr.CleanupError, errTransientHostLeaseRelease) {
		t.Fatalf("initial cleanup error = %v, want transient release failure", panicErr.CleanupError)
	}
	if panicErr.Cleanup == nil {
		t.Fatal("acquisition panic did not preserve a retry cleanup handle")
	}
	if first.held != 1 || first.releaseAttempts != 1 {
		t.Fatalf("after acquisition panic: held=%d release attempts=%d, want 1 and 1", first.held, first.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending context lease cleanup count=%d, want 1", len(ctx.pendingHostLeaseCleanup))
	}
	// The failed cleanup of the earlier lease is observable as a release
	// attempt; the retry recorded in the panic error happens later at
	// Context.Close.
	wantEvents := []string{"acquire:a-first", "acquire:z-second", "release:a-first"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("Host acquisition events = %#v, want %#v", events, wantEvents)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry: %v", err)
	}
	if first.held != 0 || first.releaseAttempts != 2 {
		t.Fatalf("after Context.Close: held=%d release attempts=%d, want 0 and 2", first.held, first.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending lease cleanups after successful retry=%d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
}


func TestAcquireHostArgumentLeasesRetriesFailedReleasesInLIFOOrder(t *testing.T) {
	events := []string{}
	first := &retryableHostLeaseReference{identity: "first", value: runtime.Long(1), events: &events}
	second := &retryableHostLeaseReference{identity: "second", value: runtime.Long(2), events: &events}

	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "a-first", reference: first},
		{key: "b-second", reference: second},
	})
	if err != nil {
		t.Fatalf("acquire Host leases: %v", err)
	}
	if first.held != 1 || second.held != 1 {
		t.Fatalf("acquired held leases = %d/%d, want 1/1", first.held, second.held)
	}

	if err := release(); !errors.Is(err, errTransientHostLeaseRelease) {
		t.Fatalf("first release pass error = %v, want transient failures", err)
	}
	if first.held != 1 || second.held != 1 {
		t.Fatalf("after failed release pass held = %d/%d, want 1/1", first.held, second.held)
	}
	if err := release(); err != nil {
		t.Fatalf("second release pass: %v", err)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("after retry held = %d/%d, want 0/0", first.held, second.held)
	}
	if first.releaseAttempts != 2 || second.releaseAttempts != 2 {
		t.Fatalf("release attempts = %d/%d, want 2/2", first.releaseAttempts, second.releaseAttempts)
	}

	want := []string{
		"acquire:first", "acquire:second",
		"release:second", "release:first",
		"release:second", "release:first",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("lease lifecycle events = %#v, want %#v", events, want)
	}
}


type closeDuringHostLeaseReleaseReference struct {
	value runtime.Variant
	ctx *EvaluationContext
	closeErr error
	held bool
}

func (r *closeDuringHostLeaseReleaseReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *closeDuringHostLeaseReleaseReference) Write(value runtime.Variant) error {
	if !r.held {
		return errors.New("Host write occurred without lease")
	}
	r.value = value.Clone()
	return nil
}

func (r *closeDuringHostLeaseReleaseReference) ArgumentReferenceIdentity() string {
	return "close-during-release"
}

func (r *closeDuringHostLeaseReleaseReference) AcquireArgumentLease() (func() error, error) {
	r.held = true
	return func() error {
		r.closeErr = r.ctx.Close()
		r.held = false
		return nil
	}, nil
}

func TestEvaluationContextCloseRejectsCallFromHostLeaseReleaseCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseReleaseCloseGuard",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	reference := &closeDuringHostLeaseReleaseReference{
		value: runtime.Long(8),
		ctx: ctx,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostLeaseReleaseCloseGuard", "Mutate",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("Host invocation: %v", err)
	}
	// The lease release callback runs while the invocation still owns an
	// operation lease, so Close is refused at the admission seal rather than at
	// the execution-depth check. Either sentinel means the same thing here: the
	// call came from inside an active invocation and must be retried later.
	if !errors.Is(reference.closeErr, ErrEvaluationContextCloseReentrant) &&
		!errors.Is(reference.closeErr, ErrResetDuringExecution) {
		t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant or ErrResetDuringExecution", reference.closeErr)
	}
	if ctx.closed {
		t.Fatal("EvaluationContext was closed from inside its Host lease release callback")
	}
	if reference.held {
		t.Fatal("Host lease remained held after invocation")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after Host invocation returned: %v", err)
	}
	if !ctx.closed {
		t.Fatal("EvaluationContext did not close after invocation completed")
	}
}


func TestAcquireHostArgumentLeasesDoesNotRetainSuccessfulPanicCleanup(t *testing.T) {
	events := []string{}
	panicCause := errors.New("later lease acquisition panicked")
	first := &leaseAwareHostReference{identity: "a-first", value: runtime.Long(1), events: &events}
	second := &leaseAwareHostReference{identity: "z-second", value: runtime.Long(2), events: &events, acquirePanic: panicCause}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = acquireHostArgumentLeases([]hostArgumentLeaseRequest{
			{key: "a-first", reference: first},
			{key: "z-second", reference: second},
		})
	}()
	panicErr, ok := recovered.(*HostArgumentLeaseAcquirePanicError)
	if !ok {
		t.Fatalf("panic = %T, want *HostArgumentLeaseAcquirePanicError", recovered)
	}
	if !errors.Is(panicErr, panicCause) {
		t.Fatalf("panic error = %v, want original cause", panicErr)
	}
	if panicErr.CleanupError != nil || panicErr.Cleanup != nil {
		t.Fatalf("successful unwind must not retain cleanup: error=%v cleanup=%v", panicErr.CleanupError, panicErr.Cleanup != nil)
	}
	if first.held != 0 {
		t.Fatalf("first lease held = %d, want 0", first.held)
	}
	want := []string{"acquire:a-first", "acquire:z-second", "release:a-first"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

func TestAcquireHostArgumentLeasesDoesNotRetainSuccessfulErrorCleanup(t *testing.T) {
	events := []string{}
	acquireFailure := errors.New("later lease acquisition failed")
	first := &leaseAwareHostReference{identity: "a-first", value: runtime.Long(1), events: &events}
	second := &leaseAwareHostReference{identity: "z-second", value: runtime.Long(2), events: &events, acquireErr: acquireFailure}

	retryCleanup, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "a-first", reference: first},
		{key: "z-second", reference: second},
	})
	if !errors.Is(err, acquireFailure) {
		t.Fatalf("acquisition error = %v, want original failure", err)
	}
	if retryCleanup != nil {
		t.Fatal("successful cleanup must not return a retained retry closure")
	}
	if first.held != 0 {
		t.Fatalf("first lease held = %d, want 0", first.held)
	}
	want := []string{"acquire:a-first", "acquire:z-second", "release:a-first"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}


type panickingHostLeaseDiagnosticError struct{ sentinel error }

func (e panickingHostLeaseDiagnosticError) Error() string {
	panic("injected Host error formatter panic")
}
func (e panickingHostLeaseDiagnosticError) Unwrap() error { return e.sentinel }

type panickingHostLeasePanicValue struct{}

func (panickingHostLeasePanicValue) String() string {
	panic("injected Host panic value formatter panic")
}

func TestHostLeaseCallbackContainsPanickingErrorFormatters(t *testing.T) {
	sentinel := errors.New("underlying Host lease failure")
	hostErr := panickingHostLeaseDiagnosticError{sentinel: sentinel}

	got := callHostLeaseRelease(func() error { return hostErr })
	if got == nil || !errors.Is(got, sentinel) {
		t.Fatalf("release error = %v, want safe wrapper preserving errors.Is", got)
	}
	if message := got.Error(); !strings.Contains(message, "Host callback error formatter panicked") {
		t.Fatalf("release diagnostic = %q, want formatter-panic fallback", message)
	}

	acquireErr := &HostArgumentLeaseAcquireError{Key: "host:lease", Cause: hostErr}
	if message := acquireErr.Error(); !strings.Contains(message, "Host callback error formatter panicked") {
		t.Fatalf("acquire diagnostic = %q, want formatter-panic fallback", message)
	}
}

func TestHostLeaseCallbackContainsPanickingPanicValueFormatter(t *testing.T) {
	got := callHostLeaseRelease(func() error {
		panic(panickingHostLeasePanicValue{})
	})
	if got == nil || !strings.Contains(got.Error(), "Host callback panic value formatter panicked") {
		t.Fatalf("release panic diagnostic = %v, want safe panic-value fallback", got)
	}

	panicErr := &HostArgumentLeaseAcquirePanicError{
		Key: "host:lease", Value: panickingHostLeasePanicValue{},
	}
	if message := panicErr.Error(); !strings.Contains(message, "Host callback panic value formatter panicked") {
		t.Fatalf("acquire panic diagnostic = %q, want safe panic-value fallback", message)
	}
}
