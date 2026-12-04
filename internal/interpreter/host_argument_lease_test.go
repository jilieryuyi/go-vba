package interpreter

import (
	"errors"
	"reflect"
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
		return nil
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
