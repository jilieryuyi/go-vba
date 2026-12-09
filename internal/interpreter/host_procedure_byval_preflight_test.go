package interpreter

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Host reference attached to ByVal is a contract violation. Rejection must
// happen before identity, lease, or Read callbacks can observe the adapter.
func TestHostProcedureRejectsByValReferenceBeforeAdapterCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostByValReferencePreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Accept", ast.SubProcedure, []*ast.Parameter{{
				Name: "value",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	reference := &leaseAwareHostReference{
		identity: "must-not-be-sampled",
		value: runtime.Long(41),
		events: &events,
	}
	supplied := []HostCallArgument{{Name: "value", Value: runtime.Long(7), Reference: reference}}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostByValReferencePreflight", "Accept", supplied,
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	if !reflect.DeepEqual(events, []string{}) {
		t.Fatalf("adapter callbacks ran during ByVal preflight: %#v", events)
	}
	if len(updated) != 1 || updated[0].Value.Kind() != runtime.LongKind {
		t.Fatalf("updated arguments = %#v, want unchanged Long value", updated)
	}
	if got, convErr := updated[0].Value.Int64(); convErr != nil || got != 7 {
		t.Fatalf("returned ByVal value = %v, %v; want 7", got, convErr)
	}
	if updated[0].Reference != reference {
		t.Fatal("preflight result unexpectedly replaced the caller's reference")
	}
}

// Typed-nil references must be rejected before invoking optional identity or
// transaction capabilities; interface != nil is not sufficient in Go.
func TestHostProcedureRejectsTypedNilByRefBeforeAdapterCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTypedNilReferencePreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Accept", ast.SubProcedure, []*ast.Parameter{{
				Name: "value",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByRef,
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	var typedNil *leaseAwareHostReference
	var reference runtime.ArgumentReference = typedNil
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostTypedNilReferencePreflight", "Accept",
		[]HostCallArgument{{Name: "value", Value: runtime.Long(7), Reference: reference}},
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestHostProcedureRejectsParamArrayReferenceBeforeAdapterCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostParamArrayReferencePreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Accept", ast.SubProcedure, []*ast.Parameter{{
				Name: "items",
				Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				Passing: ast.ByVal,
				ParamArray: true,
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	reference := &leaseAwareHostReference{
		identity: "paramarray-must-not-be-sampled",
		value: runtime.Long(41),
		events: &events,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostParamArrayReferencePreflight", "Accept",
		[]HostCallArgument{{Value: runtime.Long(7), Reference: reference}},
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	if len(events) != 0 {
		t.Fatalf("adapter callbacks ran during ParamArray preflight: %#v", events)
	}
}

func TestHostProcedurePreflightsAllArgumentsBeforeSamplingAnyByRefIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostMixedArgumentPreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Accept", ast.SubProcedure, []*ast.Parameter{
				{
					Name: "writable",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
				},
				{
					Name: "snapshot",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByVal,
				},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	validByRef := &leaseAwareHostReference{
		identity: "valid-first-byref",
		value: runtime.Long(11),
		events: &events,
	}
	invalidByVal := &leaseAwareHostReference{
		identity: "invalid-later-byval",
		value: runtime.Long(22),
		events: &events,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostMixedArgumentPreflight", "Accept",
		[]HostCallArgument{
			{Name: "writable", Value: runtime.Long(11), Reference: validByRef},
			{Name: "snapshot", Value: runtime.Long(22), Reference: invalidByVal},
		},
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	if len(events) != 0 {
		t.Fatalf("ByRef identity was sampled before full argument preflight completed: %#v", events)
	}
}
