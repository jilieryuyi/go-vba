package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type testDispatchReference struct { value runtime.Variant }

func (reference *testDispatchReference) Read() (runtime.Variant, error) { return reference.value.Clone(), nil }
func (reference *testDispatchReference) Write(value runtime.Variant) error { reference.value = value.Clone(); return nil }

func TestBuildExternalDispatchRequestPreservesTypeLibraryMetadata(t *testing.T) {
	member := typelib.Member{
		Name: "Transform", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		DISPID: 42, HasDISPID: true,
		Parameters: []typelib.Parameter{
			{Name: "input", Type: "Long", Direction: typelib.DirectionIn, ByReference: true},
			{Name: "locale", Type: "Long", Direction: typelib.DirectionIn, Optional: true, IsLCID: true},
			{Name: "result", Type: "Variant", Direction: typelib.DirectionOut, IsRetval: true},
			{Name: "rest", Type: "Variant", Direction: typelib.DirectionIn, IsParamArray: true},
		},
	}
	bound := &semantic.BoundExternalMember{LibraryIdentity: "lib-guid|1.0|0", LibraryName: "Example", TypeName: "Transformer", Member: member}
	slots := []semantic.BoundExternalArgument{
		{Parameter: member.Parameters[0], Value: runtime.Long(7), Reference: &testDispatchReference{value: runtime.Long(7)}},
		{Parameter: member.Parameters[1], Missing: true},
		{Parameter: member.Parameters[2], Missing: true},
		{Parameter: member.Parameters[3], Variadic: []any{runtime.String("a"), runtime.String("b")}},
	}

	request, err := BuildExternalDispatchRequest(bound, slots)
	if err != nil {
		t.Fatal(err)
	}
	if request.LibraryIdentity != bound.LibraryIdentity || request.LibraryName != "Example" || request.TypeName != "Transformer" {
		t.Fatalf("dispatch identity not preserved: %#v", request)
	}
	if request.MemberName != "Transform" || request.DISPID != 42 || !request.HasDISPID || request.InvokeKind != runtime.DispatchInvokeMethod {
		t.Fatalf("member metadata not preserved: %#v", request)
	}
	if len(request.Arguments) != 4 {
		t.Fatalf("got %d argument slots, want 4", len(request.Arguments))
	}
	first := request.Arguments[0]
	if !first.ByReference || first.Direction != "in" || first.ParameterType != "Long" {
		t.Fatalf("parameter flags not preserved: %#v", first)
	}
	if !request.Arguments[1].Missing || request.Arguments[1].Value.Kind() != runtime.MissingKind || !request.Arguments[1].IsLCID {
		t.Fatalf("LCID Missing slot not preserved: %#v", request.Arguments[1])
	}
	if !request.Arguments[2].IsRetval || !request.Arguments[2].Missing {
		t.Fatalf("retval slot not preserved: %#v", request.Arguments[2])
	}
	if !request.Arguments[3].IsParamArray || len(request.Arguments[3].Variadic) != 2 {
		t.Fatalf("ParamArray not preserved: %#v", request.Arguments[3])
	}
}

func TestBuildExternalDispatchRequestMapsPropertyInvokeKinds(t *testing.T) {
	for _, tc := range []struct {
		source typelib.InvokeKind
		want runtime.DispatchInvokeKind
	}{
		{typelib.InvokePropertyGet, runtime.DispatchInvokePropertyGet},
		{typelib.InvokePropertyPut, runtime.DispatchInvokePropertyPut},
		{typelib.InvokePropertyPutRef, runtime.DispatchInvokePropertyPutRef},
	} {
		member := typelib.Member{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: tc.source}
		request, err := BuildExternalDispatchRequest(&semantic.BoundExternalMember{Member: member}, nil)
		if err != nil {
			t.Fatalf("%s: %v", tc.source, err)
		}
		if request.InvokeKind != tc.want {
			t.Fatalf("%s mapped to %s, want %s", tc.source, request.InvokeKind, tc.want)
		}
	}
}

func TestBuildExternalDispatchRequestRejectsOpaqueValues(t *testing.T) {
	member := typelib.Member{Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{{Name: "value", Type: "Variant"}}}
	bound := &semantic.BoundExternalMember{Member: member}
	_, err := BuildExternalDispatchRequest(bound, []semantic.BoundExternalArgument{{Parameter: member.Parameters[0], Value: "not a runtime variant"}})
	if err == nil {
		t.Fatal("expected opaque value conversion error")
	}
}

func TestBuildExternalDispatchRequestRejectsSlotOrderMismatch(t *testing.T) {
	member := typelib.Member{Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{{Name: "first"}, {Name: "second"}}}
	bound := &semantic.BoundExternalMember{Member: member}
	_, err := BuildExternalDispatchRequest(bound, []semantic.BoundExternalArgument{{Parameter: member.Parameters[1]}, {Parameter: member.Parameters[0]}})
	if err == nil {
		t.Fatal("expected parameter slot mismatch")
	}
}

func TestBuildExternalDispatchRequestAcceptsEmptyParamArray(t *testing.T) {
	parameter := typelib.Parameter{Name: "items", Type: "Variant", IsParamArray: true}
	member := typelib.Member{Name: "Collect", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{Parameter: parameter}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !request.Arguments[0].IsParamArray || len(request.Arguments[0].Variadic) != 0 || request.Arguments[0].Value.Kind() != runtime.EmptyKind {
		t.Fatalf("empty ParamArray slot not preserved: %#v", request.Arguments[0])
	}
}
