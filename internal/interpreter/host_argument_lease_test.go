package interpreter

import (
	"errors"
	"reflect"
	"sync"
	"testing"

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
	acquireErr error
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
	r.value = value.Clone()
	return nil
}

func (r *leaseAwareHostReference) ArgumentReferenceIdentity() string { return r.identity }

func (r *leaseAwareHostReference) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:"+r.identity)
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
	first := &leaseAwareHostReference{identity: "a-location", value: runtime.Long(1), events: &events}
	second := &leaseAwareHostReference{identity: "z-location", value: runtime.Long(2), events: &events, acquireErr: acquireFailure}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostLeaseAcquireFailure", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if !errors.Is(err, acquireFailure) {
		t.Fatalf("error = %v, want acquire failure", err)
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
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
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
	return runtime.Long(r.value), nil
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
