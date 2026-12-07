package interpreter

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestHostMemberCallClosesArgumentsAndTransfersIndependentResult(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: state}))
	if err != nil {
		t.Fatalf("clone argument: %v", err)
	}

	result, err := ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
		// Simulate a Host method returning the same COM object passed as input.
		return argument, nil
	})
	if err != nil {
		t.Fatalf("invoke Host member: %v", err)
	}
	if state.clones != 2 {
		t.Fatalf("independent reference count = %d, want 2 (argument + returned result)", state.clones)
	}
	if state.releases != 1 {
		t.Fatalf("argument/result alias releases before caller consumes result = %d, want 1", state.releases)
	}
	if _, err := result.Object(); err != nil {
		t.Fatalf("returned object invalidated by argument cleanup: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("close returned result: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("final Release count = %d, want 2", state.releases)
	}
}

func TestHostMemberCallClosesArgumentsWhenAdapterReturnsError(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: state}))
	if err != nil {
		t.Fatal(err)
	}

	_, err = ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
		return runtime.Variant{}, ErrUnsupportedMember
	})
	if err != ErrUnsupportedMember {
		t.Fatalf("invocation error = %v, want ErrUnsupportedMember", err)
	}
	if state.releases != 1 {
		t.Fatalf("argument Release count = %d, want 1", state.releases)
	}
}

func TestHostMemberCallRetainsFailedArgumentCleanupAcrossPanic(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: state}))
	if err != nil {
		t.Fatal(err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
			panic("host invocation panic")
		})
	}()
	if recovered != "host invocation panic" {
		t.Fatalf("panic value = %#v, want original Host panic", recovered)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending temporary cleanup entries = %d, want 1", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases before retry = %d, want 0", state.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending temporary cleanup entries after Close = %d, want 0", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 1 {
		t.Fatalf("final Release count = %d, want 1", state.releases)
	}
}

func TestHostMemberCallReportsReleaseFailureAndContextCloseRetries(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: state}))
	if err != nil {
		t.Fatal(err)
	}

	_, err = ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
		return runtime.Long(42), nil
	})
	if err == nil {
		t.Fatal("expected temporary argument Release failure")
	}
	if len(ctx.pendingVariantCleanup) == 0 {
		t.Fatal("failed temporary argument cleanup was not retained")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending temporary cleanup entries after Close = %d, want 0", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 1 {
		t.Fatalf("final Release count = %d, want 1", state.releases)
	}
}

type ownedReturnDispatchHost struct{}

func (*ownedReturnDispatchHost) VBATypeName() string { return "IWidget" }

func (*ownedReturnDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if len(request.Arguments) != 1 {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	return request.Arguments[0].Value, nil
}

func TestRegisteredExternalDispatchRetainsAliasedArgumentResult(t *testing.T) {
	state := &environmentOwnedObjectState{}
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{OWNED-ARGUMENT}", Version: "1.0", LCID: "0"},
		Name: "OwnedArgument",
		Types: []typelib.Type{{
			Name: "IWidget",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Echo", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				ReturnType: "Variant",
				Parameters: []typelib.Parameter{{Name: "value", Type: "Variant", Direction: typelib.DirectionIn}},
			}},
		}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{
		Name: member.Name, Kind: semantic.ExternalMemberSymbol,
		ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
		t.Fatalf("register external member: %v", err)
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(&ownedReturnDispatchHost{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatal(err)
	}

	result, err := ctx.Evaluate(parseExpressionForContext("obj.Echo(sourceObject)"))
	if err != nil {
		t.Fatalf("invoke external Echo: %v", err)
	}
	if state.releases != 1 {
		t.Fatalf("temporary external argument releases = %d, want 1", state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
	if _, err := result.Object(); err != nil {
		t.Fatalf("external result was invalidated by argument/context cleanup: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("releases after context close = %d, want 2 (temporary + source slot)", state.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("close returned object: %v", err)
	}
	if state.releases != 3 {
		t.Fatalf("final releases = %d, want 3", state.releases)
	}
}

type panicReleaseState struct {
	clones int
	releases int
	panicNext bool
}

type panicReleaseObject struct {
	state *panicReleaseState
	closed bool
}

func (o *panicReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.clones++
	return &panicReleaseObject{state: o.state}, nil
}

func (o *panicReleaseObject) Close() error {
	if o.closed {
		return nil
	}
	if o.state.panicNext {
		o.state.panicNext = false
		panic("simulated COM Release panic")
	}
	o.closed = true
	o.state.releases++
	return nil
}

func TestHostMemberCallPreservesInvocationPanicWhenReleaseAlsoPanics(t *testing.T) {
	state := &panicReleaseState{panicNext: true}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&panicReleaseObject{state: state}))
	if err != nil {
		t.Fatal(err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
			panic("original Host invocation panic")
		})
	}()
	if recovered != "original Host invocation panic" {
		t.Fatalf("panic value = %#v, want original Host invocation panic", recovered)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending temporary cleanup entries = %d, want 1", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases before retry = %d, want 0", state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if state.releases != 1 {
		t.Fatalf("final Release count = %d, want 1", state.releases)
	}
}

type plainEchoHost struct{}

func (*plainEchoHost) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if name != "Echo" || len(arguments) != 1 {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	return arguments[0], nil
}

func TestPlainHostMemberResultSurvivesSourceEnvironmentAndArgumentCleanup(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(&plainEchoHost{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatal(err)
	}

	result, err := ctx.Evaluate(parseExpressionForContext("obj.Echo(sourceObject)"))
	if err != nil {
		t.Fatalf("invoke plain Host Echo: %v", err)
	}
	if state.releases != 1 {
		t.Fatalf("temporary Host argument releases = %d, want 1", state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
	if _, err := result.Object(); err != nil {
		t.Fatalf("returned object invalidated by source Environment close: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("releases after context close = %d, want 2", state.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("close Host result: %v", err)
	}
	if state.releases != 3 {
		t.Fatalf("final releases = %d, want 3", state.releases)
	}
}


func TestHostMemberCallCleanupRemainsRetryableAcrossRepeatedContextClose(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 2}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: state}))
	if err != nil {
		t.Fatalf("clone argument: %v", err)
	}

	_, err = ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
		return runtime.Long(42), nil
	})
	if err == nil {
		t.Fatal("expected initial temporary Release failure")
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending cleanup after invocation = %d, want 1", len(ctx.pendingVariantCleanup))
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first context Close should report the second transient Release failure")
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending cleanup after failed Close = %d, want 1", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases before final retry = %d, want 0", state.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close should complete retained cleanup: %v", err)
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending cleanup after successful retry = %d, want 0", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 1 {
		t.Fatalf("final successful Release count = %d, want 1", state.releases)
	}
}


type setterOwnershipDispatchHost struct {
	expectedKind runtime.DispatchInvokeKind
	observed     bool
}

func (*setterOwnershipDispatchHost) VBATypeName() string { return "ISetterOwnership" }

func (h *setterOwnershipDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if request.InvokeKind != h.expectedKind || len(request.Arguments) != 1 {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	if _, err := request.Arguments[0].Value.Object(); err != nil {
		return runtime.Variant{}, err
	}
	h.observed = true
	return runtime.Empty(), nil
}

func TestExternalPropertyPutAndPutRefDoNotConsumeBorrowedEnvironmentValue(t *testing.T) {
	for _, tc := range []struct {
		name       string
		invokeKind typelib.InvokeKind
		dispatch   runtime.DispatchInvokeKind
	}{
		{name: "Property Put", invokeKind: typelib.InvokePropertyPut, dispatch: runtime.DispatchInvokePropertyPut},
		{name: "Property PutRef", invokeKind: typelib.InvokePropertyPutRef, dispatch: runtime.DispatchInvokePropertyPutRef},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare source object: %v", err)
			}
			cell, err := ctx.findVisibleVariable("sourceObject")
			if err != nil {
				t.Fatal(err)
			}
			borrowed, err := cell.currentValue()
			if err != nil {
				t.Fatal(err)
			}

			parameter := typelib.Parameter{Name: "rhs", Type: "Variant", Direction: typelib.DirectionIn}
			bound := &semantic.BoundExternalMember{
				TypeName: "ISetterOwnership",
				Member: typelib.Member{
					Name: "Value", Kind: typelib.MemberProperty,
					InvokeKind: tc.invokeKind, Parameters: []typelib.Parameter{parameter},
				},
			}
			host := &setterOwnershipDispatchHost{expectedKind: tc.dispatch}
			handled, err := ctx.assignRegisteredExternalSlots(host, bound, nil, borrowed)
			if err != nil {
				t.Fatalf("assign external property: %v", err)
			}
			if !handled || !host.observed {
				t.Fatal("external property setter was not dispatched")
			}
			if _, err := borrowed.Object(); err != nil {
				t.Fatalf("borrowed Environment object was consumed by setter cleanup: %v", err)
			}
			if state.releases != 2 {
				t.Fatalf("temporary setter snapshot releases = %d, want 2; Environment owner must remain alive", state.releases)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close EvaluationContext: %v", err)
			}
			if state.releases != 3 {
				t.Fatalf("final Release count = %d, want 3 including Environment owner", state.releases)
			}
		})
	}
}


func TestExternalSetterBindingFailureReleasesOnlyItsOwnedValueSnapshot(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	cell, err := ctx.findVisibleVariable("sourceObject")
	if err != nil {
		t.Fatal(err)
	}
	borrowed, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}

	bound := &semantic.BoundExternalMember{
		TypeName: "ISetterOwnership",
		Member: typelib.Member{
			Name: "IndexedValue", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
			Parameters: []typelib.Parameter{
				{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
				{Name: "rhs", Type: "Variant", Direction: typelib.DirectionIn},
			},
		},
	}
	host := &setterOwnershipDispatchHost{expectedKind: runtime.DispatchInvokePropertyPutRef}
	if _, err := ctx.assignRegisteredExternalSlots(host, bound, nil, borrowed); err == nil {
		t.Fatal("expected binding failure for missing required index")
	}
	if host.observed {
		t.Fatal("setter dispatched despite incomplete required index arguments")
	}
	if _, err := borrowed.Object(); err != nil {
		t.Fatalf("binding failure consumed borrowed Environment object: %v", err)
	}
	if state.releases != 1 {
		t.Fatalf("owned setter snapshot releases after binding failure = %d, want 1", state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("final Release count = %d, want 2 including Environment owner", state.releases)
	}
}


type borrowedSetterHost struct {
	observed bool
	wantIndex int64
}

func (*borrowedSetterHost) ReadMember(name string) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func (h *borrowedSetterHost) LetMember(name string, value runtime.Variant) error {
	if _, err := value.Object(); err != nil {
		return err
	}
	h.observed = true
	return nil
}

func (h *borrowedSetterHost) SetMember(name string, value runtime.Variant) error {
	return h.LetMember(name, value)
}

func (*borrowedSetterHost) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func (h *borrowedSetterHost) LetMemberWithArguments(name string, indices []runtime.Variant, value runtime.Variant) error {
	return h.checkIndexedSetter(indices, value)
}

func (h *borrowedSetterHost) SetMemberWithArguments(name string, indices []runtime.Variant, value runtime.Variant) error {
	return h.checkIndexedSetter(indices, value)
}

func (h *borrowedSetterHost) checkIndexedSetter(indices []runtime.Variant, value runtime.Variant) error {
	if len(indices) != 1 {
		return ErrUnsupportedArgument
	}
	index, err := indices[0].Int64()
	if err != nil || index != h.wantIndex {
		return ErrUnsupportedArgument
	}
	if _, err := value.Object(); err != nil {
		return err
	}
	h.observed = true
	return nil
}

func TestOpaqueHostLetAndSetUseIndependentArgumentSnapshots(t *testing.T) {
	for _, tc := range []struct {
		name      string
		kind      ast.AssignmentKind
		indexed   bool
	}{
		{name: "member Let", kind: ast.LetAssignment},
		{name: "member Set", kind: ast.SetAssignment},
		{name: "indexed Let", kind: ast.LetAssignment, indexed: true},
		{name: "indexed Set", kind: ast.SetAssignment, indexed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare source object: %v", err)
			}
			cell, err := ctx.findVisibleVariable("sourceObject")
			if err != nil {
				t.Fatal(err)
			}
			borrowed, err := cell.currentValue()
			if err != nil {
				t.Fatal(err)
			}

			host := &borrowedSetterHost{wantIndex: 7}
			var target *variable
			if tc.indexed {
				target, err = indexedMemberCell(ctx, host, "Item", []runtime.Variant{runtime.Long(7)})
			} else {
				target, err = hostMemberCell(ctx, host, "Value")
			}
			if err != nil {
				t.Fatalf("create Host l-value: %v", err)
			}
			if err := target.writeValue(borrowed, tc.kind); err != nil {
				t.Fatalf("write Host member: %v", err)
			}
			if !host.observed {
				t.Fatal("Host setter did not observe the independently owned object argument")
			}
			if _, err := borrowed.Object(); err != nil {
				t.Fatalf("Host setter cleanup consumed borrowed Environment value: %v", err)
			}
			if state.releases != 1 {
				t.Fatalf("call-scoped setter snapshot releases = %d, want 1", state.releases)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close EvaluationContext: %v", err)
			}
			if state.releases != 2 {
				t.Fatalf("final Release count = %d, want 2 including Environment owner", state.releases)
			}
		})
	}
}


func TestOpaqueHostSetterReleasesSnapshotsOnErrorAndPanic(t *testing.T) {
	t.Run("callback error", func(t *testing.T) {
		state := &environmentOwnedObjectState{}
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		borrowed := runtime.ObjectValue(&environmentOwnedObject{state: state})
		wantErr := ErrUnsupportedMember
		err := ctx.invokeHostMemberSetter([]runtime.Variant{borrowed}, func(arguments []runtime.Variant) error {
			if _, objectErr := arguments[0].Object(); objectErr != nil {
				return objectErr
			}
			return wantErr
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("setter error = %v, want %v", err, wantErr)
		}
		if state.releases != 1 {
			t.Fatalf("snapshot releases after callback error = %d, want 1", state.releases)
		}
		if _, err := borrowed.Object(); err != nil {
			t.Fatalf("callback error consumed borrowed source: %v", err)
		}
	})

	t.Run("callback panic", func(t *testing.T) {
		state := &environmentOwnedObjectState{}
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		borrowed := runtime.ObjectValue(&environmentOwnedObject{state: state})
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			_ = ctx.invokeHostMemberSetter([]runtime.Variant{borrowed}, func(arguments []runtime.Variant) error {
				panic("Host setter panic")
			})
		}()
		if recovered != "Host setter panic" {
			t.Fatalf("panic = %#v, want original Host setter panic", recovered)
		}
		if state.releases != 1 {
			t.Fatalf("snapshot releases after callback panic = %d, want 1", state.releases)
		}
		if _, err := borrowed.Object(); err != nil {
			t.Fatalf("callback panic consumed borrowed source: %v", err)
		}
	})
}


type indexedObjectArgumentHost struct {
	observed bool
}

func (*indexedObjectArgumentHost) VBATypeName() string { return "IIndexedObjectArguments" }

func (h *indexedObjectArgumentHost) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if len(arguments) != 1 {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	if _, err := arguments[0].Object(); err != nil {
		return runtime.Variant{}, err
	}
	h.observed = true
	return runtime.Empty(), nil
}

func (*indexedObjectArgumentHost) LetMemberWithArguments(string, []runtime.Variant, runtime.Variant) error {
	return nil
}

func (*indexedObjectArgumentHost) SetMemberWithArguments(string, []runtime.Variant, runtime.Variant) error {
	return nil
}

func TestIndexedHostLValueRetainsAndClosesObjectIndexSnapshot(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.DeclareVariable("indexObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare index object: %v", err)
	}
	cell, err := ctx.findVisibleVariable("indexObject")
	if err != nil {
		t.Fatal(err)
	}
	borrowed, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}

	host := &indexedObjectArgumentHost{}
	lvalue, err := indexedMemberCell(ctx, host, "Item", []runtime.Variant{borrowed})
	if err != nil {
		t.Fatalf("create indexed Host l-value: %v", err)
	}
	if len(ctx.Variables.lvalueCleanup) != 1 {
		t.Fatalf("persistent l-value cleanup owners = %d, want 1", len(ctx.Variables.lvalueCleanup))
	}
	if _, err := lvalue.currentValue(); err != nil {
		t.Fatalf("read indexed Host l-value: %v", err)
	}
	if !host.observed {
		t.Fatal("Host did not receive its retained object index")
	}
	if state.releases != 0 {
		t.Fatalf("object index released before l-value teardown = %d, want 0", state.releases)
	}
	if _, err := borrowed.Object(); err != nil {
		t.Fatalf("l-value snapshot consumed caller's object index: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("Release count after context teardown = %d, want 2 (l-value snapshot and Environment owner)", state.releases)
	}
	if len(ctx.pendingLValueCleanup) != 0 {
		t.Fatalf("context fallback l-value cleanup after Close = %d, want 0", len(ctx.pendingLValueCleanup))
	}
}


func TestIndexedHostLValueCleanupRetriesFailedRelease(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.DeclareVariable("indexObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare index object: %v", err)
	}
	root := ctx.Variables
	cell, err := root.findVariable("indexObject")
	if err != nil {
		t.Fatal(err)
	}
	borrowed, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	activation := NewChildEnvironment(root)
	ctx.Variables = activation
	if _, err := indexedMemberCell(ctx, &indexedObjectArgumentHost{}, "Item", []runtime.Variant{borrowed}); err != nil {
		t.Fatalf("create indexed Host l-value: %v", err)
	}
	if err := activation.Close(); err == nil {
		t.Fatal("activation Close should report the transient l-value Release failure")
	}
	if len(activation.lvalueCleanup) != 1 {
		t.Fatalf("retained activation l-value owners after failed Close = %d, want 1", len(activation.lvalueCleanup))
	}
	if err := activation.Close(); err != nil {
		t.Fatalf("activation Close should retry the retained l-value Release: %v", err)
	}
	if len(activation.lvalueCleanup) != 0 {
		t.Fatalf("retained activation l-value owners after successful retry = %d, want 0", len(activation.lvalueCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("successful Releases after retry = %d, want 2", state.releases)
	}
}


func TestIndexedHostLValueSnapshotsCloseWithProcedureActivation(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.DeclareVariable("indexObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatal(err)
	}
	root := ctx.Variables
	cell, err := root.findVariable("indexObject")
	if err != nil {
		t.Fatal(err)
	}
	borrowed, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	activation := NewChildEnvironment(root)
	ctx.Variables = activation
	if _, err := indexedMemberCell(ctx, &indexedObjectArgumentHost{}, "Item", []runtime.Variant{borrowed}); err != nil {
		t.Fatal(err)
	}
	if len(activation.lvalueCleanup) != 1 {
		t.Fatalf("activation l-value owners = %d, want 1", len(activation.lvalueCleanup))
	}
	if err := activation.Close(); err != nil {
		t.Fatalf("close procedure activation: %v", err)
	}
	if len(activation.lvalueCleanup) != 0 {
		t.Fatalf("activation l-value owners after close = %d, want 0", len(activation.lvalueCleanup))
	}
	if state.releases != 1 {
		t.Fatalf("Release count after activation close = %d, want 1 (snapshot only)", state.releases)
	}
	if _, err := borrowed.Object(); err != nil {
		t.Fatalf("activation cleanup consumed caller's object: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	if state.releases != 2 {
		t.Fatalf("Release count after context close = %d, want 2", state.releases)
	}
}


func TestByRefAliasDoesNotReleaseCallerActivationLValue(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.DeclareVariable("indexObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatal(err)
	}
	root := ctx.Variables
	rootCell, err := root.findVariable("indexObject")
	if err != nil {
		t.Fatal(err)
	}
	borrowed, err := rootCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}

	caller := NewChildEnvironment(root)
	ctx.Variables = caller
	proxy, err := indexedMemberCell(ctx, &indexedObjectArgumentHost{}, "Item", []runtime.Variant{borrowed})
	if err != nil {
		t.Fatalf("create caller indexed l-value: %v", err)
	}
	callee := NewChildEnvironment(caller)
	if err := callee.BindReference("item", proxy); err != nil {
		t.Fatalf("bind ByRef alias in callee: %v", err)
	}
	if err := callee.Close(); err != nil {
		t.Fatalf("close callee activation: %v", err)
	}
	if state.releases != 0 {
		t.Fatalf("callee activation released caller-owned l-value snapshot = %d, want 0", state.releases)
	}
	if _, err := proxy.currentValue(); err != nil {
		t.Fatalf("caller proxy became invalid after callee returned: %v", err)
	}
	if _, err := borrowed.Object(); err != nil {
		t.Fatalf("ByRef alias cleanup consumed caller's original object: %v", err)
	}
	if err := caller.Close(); err != nil {
		t.Fatalf("close caller activation: %v", err)
	}
	if state.releases != 1 {
		t.Fatalf("caller activation Release count = %d, want 1", state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close root context: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("total Release count = %d, want 2 (caller snapshot and root Environment owner)", state.releases)
	}
}


func TestByRefAliasDoesNotReleaseCallerActivationLValue(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.DeclareVariable("indexObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatal(err)
	}
	root := ctx.Variables
	rootCell, err := root.findVariable("indexObject")
	if err != nil {
		t.Fatal(err)
	}
	borrowed, err := rootCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}

	caller := NewChildEnvironment(root)
	ctx.Variables = caller
	proxy, err := indexedMemberCell(ctx, &indexedObjectArgumentHost{}, "Item", []runtime.Variant{borrowed})
	if err != nil {
		t.Fatalf("create caller indexed l-value: %v", err)
	}
	callee := NewChildEnvironment(caller)
	if err := callee.BindReference("item", proxy); err != nil {
		t.Fatalf("bind ByRef alias in callee: %v", err)
	}
	if err := callee.Close(); err != nil {
		t.Fatalf("close callee activation: %v", err)
	}
	if state.releases != 0 {
		t.Fatalf("callee activation released caller-owned l-value snapshot = %d, want 0", state.releases)
	}
	if _, err := proxy.currentValue(); err != nil {
		t.Fatalf("caller proxy became invalid after callee returned: %v", err)
	}
	if _, err := borrowed.Object(); err != nil {
		t.Fatalf("ByRef alias cleanup consumed caller's original object: %v", err)
	}
	if err := caller.Close(); err != nil {
		t.Fatalf("close caller activation: %v", err)
	}
	if state.releases != 1 {
		t.Fatalf("caller activation Release count = %d, want 1", state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close root context: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("total Release count = %d, want 2 (caller snapshot and root Environment owner)", state.releases)
	}
}


type panicCloneOwnershipState struct {
	cloneCalls int
	releaseCalls int
}

type panicCloneOwnershipObject struct {
	state *panicCloneOwnershipState
	closed bool
}

func (o *panicCloneOwnershipObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneCalls++
	panic("simulated COM AddRef panic")
}

func (o *panicCloneOwnershipObject) Close() error {
	if o.closed {
		return nil
	}
	o.closed = true
	o.state.releaseCalls++
	return nil
}

func TestCloneOwnedObjectReferencesSafelyConvertsAddRefPanic(t *testing.T) {
	state := &panicCloneOwnershipState{}
	value := runtime.ObjectValue(&panicCloneOwnershipObject{state: state})

	_, err := cloneOwnedObjectReferencesSafely(value)
	if err == nil || !strings.Contains(err.Error(), "COM object AddRef panicked") {
		t.Fatalf("clone error = %v, want AddRef panic boundary error", err)
	}
	if state.cloneCalls != 1 {
		t.Fatalf("AddRef calls = %d, want 1", state.cloneCalls)
	}
	if state.releaseCalls != 0 {
		t.Fatalf("Release calls = %d, want 0; borrowed input must remain untouched", state.releaseCalls)
	}
}

func TestHostMemberCallCleansRawAndArgumentsWhenAddRefPanics(t *testing.T) {
	state := &panicCloneOwnershipState{}
	object := &panicCloneOwnershipObject{state: state}
	argument := runtime.ObjectValue(object)
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	_, err := ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
		return argument, nil
	})
	if err == nil || !strings.Contains(err.Error(), "COM object AddRef panicked") {
		t.Fatalf("invoke error = %v, want AddRef panic boundary error", err)
	}
	if state.cloneCalls != 1 {
		t.Fatalf("AddRef calls = %d, want 1", state.cloneCalls)
	}
	if state.releaseCalls != 1 {
		t.Fatalf("Release calls = %d, want 1 despite aliased raw result and argument", state.releaseCalls)
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending cleanup entries = %d, want 0", len(ctx.pendingVariantCleanup))
	}
}

func TestHostSetterCleansEarlierSnapshotsWhenLaterAddRefPanics(t *testing.T) {
	firstState := &environmentOwnedObjectState{}
	panicState := &panicCloneOwnershipState{}
	first, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: firstState}))
	if err != nil {
		t.Fatal(err)
	}
	second := runtime.ObjectValue(&panicCloneOwnershipObject{state: panicState})
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	err = ctx.invokeHostMemberSetter([]runtime.Variant{first, second}, func([]runtime.Variant) error {
		t.Fatal("setter callback must not run after snapshot cloning fails")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "COM object AddRef panicked") {
		t.Fatalf("setter error = %v, want AddRef panic boundary error", err)
	}
	if firstState.releases != 1 {
		t.Fatalf("earlier successful snapshot Releases = %d, want 1", firstState.releases)
	}
	if panicState.releaseCalls != 0 {
		t.Fatalf("borrowed object Releases = %d, want 0", panicState.releaseCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


func TestLValueSnapshotCleansEarlierReferencesWhenLaterAddRefPanics(t *testing.T) {
	firstState := &environmentOwnedObjectState{}
	panicState := &panicCloneOwnershipState{}
	values := []runtime.Variant{
		runtime.ObjectValue(&environmentOwnedObject{state: firstState}),
		runtime.ObjectValue(&panicCloneOwnershipObject{state: panicState}),
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	owned, err := ctx.retainLValueVariantSnapshots(values)
	if err == nil || !strings.Contains(err.Error(), "COM object AddRef panicked") {
		t.Fatalf("l-value snapshot error = %v, want AddRef panic boundary error", err)
	}
	if owned != nil {
		t.Fatalf("partial owned snapshots = %#v, want nil", owned)
	}
	if firstState.clones != 1 || firstState.releases != 1 {
		t.Fatalf("earlier reference clone/release = %d/%d, want 1/1", firstState.clones, firstState.releases)
	}
	if panicState.cloneCalls != 1 || panicState.releaseCalls != 0 {
		t.Fatalf("panicking reference clone/release = %d/%d, want 1/0", panicState.cloneCalls, panicState.releaseCalls)
	}
	if len(ctx.pendingLValueCleanup) != 0 {
		t.Fatalf("pending l-value cleanup = %d, want 0", len(ctx.pendingLValueCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


func TestHostSetterReleasePanicRemainsRetryable(t *testing.T) {
	state := &panicReleaseState{panicNext: true}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	borrowed := runtime.ObjectValue(&panicReleaseObject{state: state})

	err := ctx.invokeHostMemberSetter([]runtime.Variant{borrowed}, func(values []runtime.Variant) error {
		if len(values) != 1 {
			t.Fatalf("setter snapshot count = %d, want 1", len(values))
		}
		if _, err := values[0].Object(); err != nil {
			t.Fatalf("setter received invalid object snapshot: %v", err)
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "COM object Release panicked") {
		t.Fatalf("setter cleanup error = %v, want Release panic boundary error", err)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending setter cleanup = %d, want 1", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases before retry = %d, want 0", state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if state.releases != 1 || len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("after retry releases/pending = %d/%d, want 1/0", state.releases, len(ctx.pendingVariantCleanup))
	}
}

func TestLValueReleasePanicRemainsRetryableAcrossContextClose(t *testing.T) {
	state := &panicReleaseState{panicNext: true}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	owned, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&panicReleaseObject{state: state}),
	})
	if err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	if len(owned) != 1 {
		t.Fatalf("retained l-value snapshot count = %d, want 1", len(owned))
	}

	if err := ctx.Close(); err == nil || !strings.Contains(err.Error(), "COM object Release panicked") {
		t.Fatalf("first context Close error = %v, want Release panic boundary error", err)
	}
	if len(ctx.pendingLValueCleanup) != 1 {
		t.Fatalf("pending l-value cleanup after panic = %d, want 1", len(ctx.pendingLValueCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases before retry = %d, want 0", state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if state.releases != 1 || len(ctx.pendingLValueCleanup) != 0 {
		t.Fatalf("after retry releases/pending = %d/%d, want 1/0", state.releases, len(ctx.pendingLValueCleanup))
	}
}


func TestNestedVariantCloneRollsBackEarlierReferencesWhenLaterAddRefPanics(t *testing.T) {
	firstState := &environmentOwnedObjectState{}
	panicState := &panicCloneOwnershipState{}
	value := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(&environmentOwnedObject{state: firstState}),
		runtime.UserDefinedValue("NestedPayload", map[string]runtime.Variant{
			"Reference": runtime.ObjectValue(&panicCloneOwnershipObject{state: panicState}),
		}),
	})
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	_, err := ctx.cloneOwnedObjectReferences(value)
	if err == nil || !strings.Contains(err.Error(), "COM object AddRef panicked") {
		t.Fatalf("nested clone error = %v, want AddRef panic boundary error", err)
	}
	if firstState.clones != 1 || firstState.releases != 1 {
		t.Fatalf("earlier nested reference clone/release = %d/%d, want 1/1", firstState.clones, firstState.releases)
	}
	if panicState.cloneCalls != 1 || panicState.releaseCalls != 0 {
		t.Fatalf("panicking nested reference clone/release = %d/%d, want 1/0", panicState.cloneCalls, panicState.releaseCalls)
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending cleanup entries = %d, want 0 after successful rollback", len(ctx.pendingVariantCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


func TestContextCloseRetriesReleasePanicDuringNestedCloneRollback(t *testing.T) {
	firstState := &panicReleaseState{panicNext:true}
	panicState := &panicCloneOwnershipState{}
	value := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(&panicReleaseObject{state:firstState}),
		runtime.UserDefinedValue("NestedPayload", map[string]runtime.Variant{
			"Reference": runtime.ObjectValue(&panicCloneOwnershipObject{state:panicState}),
		}),
	})
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	_, err := ctx.cloneOwnedObjectReferences(value)
	if err == nil || !strings.Contains(err.Error(), "COM object AddRef panicked") {
		t.Fatalf("nested clone error = %v, want AddRef panic boundary error", err)
	}
	if firstState.clones != 1 || firstState.releases != 0 {
		t.Fatalf("initial reference clone/release = %d/%d, want 1/0 after Release panic", firstState.clones, firstState.releases)
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", len(ctx.pendingCloneCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close did not retry rollback cleanup: %v", err)
	}
	if firstState.releases != 1 {
		t.Fatalf("final Release count = %d, want 1", firstState.releases)
	}
	if len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup handles after Close = %d, want 0", len(ctx.pendingCloneCleanup))
	}
}


func TestHostSetterPreservesCallbackPanicAndRetriesSnapshotRelease(t *testing.T) {
	state := &panicReleaseState{panicNext: true}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	borrowed := runtime.ObjectValue(&panicReleaseObject{state: state})

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_ = ctx.invokeHostMemberSetter([]runtime.Variant{borrowed}, func(values []runtime.Variant) error {
			if len(values) != 1 {
				t.Fatalf("setter snapshot count = %d, want 1", len(values))
			}
			if _, err := values[0].Object(); err != nil {
				t.Fatalf("setter received invalid object snapshot: %v", err)
			}
			panic("original Host setter panic")
		})
	}()
	if recovered != "original Host setter panic" {
		t.Fatalf("recovered panic = %#v, want original Host setter panic", recovered)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending setter snapshots = %d, want 1 after Release panic", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases before retry = %d, want 0", state.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry setter snapshot cleanup: %v", err)
	}
	if len(ctx.pendingVariantCleanup) != 0 || state.releases != 1 {
		t.Fatalf("after retry pending/releases = %d/%d, want 0/1", len(ctx.pendingVariantCleanup), state.releases)
	}
}


type orderedReleaseState struct {
	events []int
	failID int
	failed bool
}

type orderedReleaseObject struct {
	state *orderedReleaseState
	id int
	closed bool
}

func (o *orderedReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &orderedReleaseObject{state: o.state, id: o.id}, nil
}

func (o *orderedReleaseObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.events = append(o.state.events, o.id)
	if o.id == o.state.failID && !o.state.failed {
		o.state.failed = true
		return errors.New("transient Release failure")
	}
	o.closed = true
	return nil
}

func TestHostSetterCleanupContinuesInReverseOrderAndRetriesOnlyFailedSnapshot(t *testing.T) {
	state := &orderedReleaseState{failID: 2}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	arguments := []runtime.Variant{
		runtime.ObjectValue(&orderedReleaseObject{state: state, id: 1}),
		runtime.ObjectValue(&orderedReleaseObject{state: state, id: 2}),
	}

	err := ctx.invokeHostMemberSetter(arguments, func(values []runtime.Variant) error {
		if len(values) != 2 {
			t.Fatalf("setter snapshot count = %d, want 2", len(values))
		}
		for i, value := range values {
			if _, err := value.Object(); err != nil {
				t.Fatalf("setter snapshot %d invalid: %v", i+1, err)
			}
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "transient Release failure") {
		t.Fatalf("setter cleanup error = %v, want transient Release failure", err)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending cleanup entries = %d, want only failed second argument", len(ctx.pendingVariantCleanup))
	}
	if got, want := fmt.Sprint(state.events), "[2 1]"; got != want {
		t.Fatalf("initial Release order = %s, want %s", got, want)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending cleanup after retry = %d, want 0", len(ctx.pendingVariantCleanup))
	}
	if got, want := fmt.Sprint(state.events), "[2 1 2]"; got != want {
		t.Fatalf("Release/retry order = %s, want %s", got, want)
	}
}


func TestHostMemberCallSupportsNestedReentryWithIndependentResultOwnership(t *testing.T) {
	outerState := &environmentOwnedObjectState{}
	innerState := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	outerArgument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: outerState}))
	if err != nil {
		t.Fatalf("clone outer argument: %v", err)
	}
	innerArgument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: innerState}))
	if err != nil {
		t.Fatalf("clone inner argument: %v", err)
	}

	result, err := ctx.invokeHostMemberCall([]runtime.Variant{outerArgument}, func() (runtime.Variant, error) {
		return ctx.invokeHostMemberCall([]runtime.Variant{innerArgument}, func() (runtime.Variant, error) {
			// The inner Host call returns an alias of its borrowed input. Its
			// result must remain valid after both inner and outer cleanup.
			return innerArgument, nil
		})
	})
	if err != nil {
		t.Fatalf("nested Host member call: %v", err)
	}
	if innerState.clones != 3 || innerState.releases != 2 {
		t.Fatalf("inner ownership before consuming result: clones=%d releases=%d, want 3 and 2",
			innerState.clones, innerState.releases)
	}
	if outerState.releases != 1 {
		t.Fatalf("outer argument Releases = %d, want 1", outerState.releases)
	}
	if _, err := result.Object(); err != nil {
		t.Fatalf("nested result invalid after outer cleanup: %v", err)
	}

	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("close nested result: %v", err)
	}
	if innerState.releases != 3 {
		t.Fatalf("inner final Releases = %d, want 3", innerState.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if innerState.releases != 3 || outerState.releases != 1 {
		t.Fatalf("ownership changed after context close: inner=%d outer=%d",
			innerState.releases, outerState.releases)
	}
}


func TestNestedHostMemberPanicPreservesCauseAndRetriesBothArgumentCleanups(t *testing.T) {
	outerState := &panicReleaseState{panicNext: true}
	innerState := &panicReleaseState{panicNext: true}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	outerArgument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&panicReleaseObject{state: outerState}))
	if err != nil {
		t.Fatalf("clone outer argument: %v", err)
	}
	innerArgument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&panicReleaseObject{state: innerState}))
	if err != nil {
		t.Fatalf("clone inner argument: %v", err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.invokeHostMemberCall([]runtime.Variant{outerArgument}, func() (runtime.Variant, error) {
			return ctx.invokeHostMemberCall([]runtime.Variant{innerArgument}, func() (runtime.Variant, error) {
				panic("nested Host callback panic")
			})
		})
	}()
	if recovered != "nested Host callback panic" {
		t.Fatalf("recovered panic = %v, want original nested Host callback panic", recovered)
	}
	if len(ctx.pendingVariantCleanup) != 2 {
		t.Fatalf("pending Variant cleanups = %d, want inner and outer arguments", len(ctx.pendingVariantCleanup))
	}
	if innerState.releases != 0 || outerState.releases != 0 {
		t.Fatalf("successful Releases before retry: inner=%d outer=%d, want 0", innerState.releases, outerState.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retries nested argument cleanup: %v", err)
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending Variant cleanups after retry = %d, want 0", len(ctx.pendingVariantCleanup))
	}
	if innerState.releases != 1 || outerState.releases != 1 {
		t.Fatalf("successful Releases after retry: inner=%d outer=%d, want 1 each", innerState.releases, outerState.releases)
	}
}


func TestNestedHostMemberErrorCleansInnerResultAndBothArgumentScopes(t *testing.T) {
	outerState := &environmentOwnedObjectState{}
	innerState := &environmentOwnedObjectState{}
	resultState := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	outerArgument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: outerState}))
	if err != nil {
		t.Fatalf("clone outer argument: %v", err)
	}
	innerArgument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: innerState}))
	if err != nil {
		t.Fatalf("clone inner argument: %v", err)
	}
	hostErr := errors.New("inner Host invocation failed")

	_, err = ctx.invokeHostMemberCall([]runtime.Variant{outerArgument}, func() (runtime.Variant, error) {
		return ctx.invokeHostMemberCall([]runtime.Variant{innerArgument}, func() (runtime.Variant, error) {
			// A Host adapter may produce a temporary result and still report
			// failure. The boundary must release that result before unwinding.
			return runtime.ObjectValue(&environmentOwnedObject{state: resultState}), hostErr
		})
	})
	if !errors.Is(err, hostErr) {
		t.Fatalf("nested Host error = %v, want original inner error", err)
	}
	if outerState.releases != 1 || innerState.releases != 1 || resultState.releases != 1 {
		t.Fatalf("Release counts after nested error: outer=%d inner=%d result=%d; want 1 each",
			outerState.releases, innerState.releases, resultState.releases)
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending Variant cleanup after successful error-path cleanup = %d, want 0",
			len(ctx.pendingVariantCleanup))
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("context Close after nested Host error: %v", closeErr)
	}
	if outerState.releases != 1 || innerState.releases != 1 || resultState.releases != 1 {
		t.Fatalf("context Close repeated nested error-path Release: outer=%d inner=%d result=%d",
			outerState.releases, innerState.releases, resultState.releases)
	}
}


type failOnCloneCallState struct {
	cloneCalls int
	releases int
	failAt int
}

type failOnCloneCallObject struct {
	state *failOnCloneCallState
	closed bool
}

func (o *failOnCloneCallObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.cloneCalls++
	if o.state.cloneCalls == o.state.failAt {
		return nil, errors.New("simulated outer AddRef failure")
	}
	return &failOnCloneCallObject{state: o.state}, nil
}

func (o *failOnCloneCallObject) Close() error {
	if o.closed {
		return nil
	}
	o.closed = true
	o.state.releases++
	return nil
}

func TestNestedHostMemberOuterResultRetainFailureRollsBackInnerResult(t *testing.T) {
	outerArgumentState := &environmentOwnedObjectState{}
	resultState := &failOnCloneCallState{failAt: 2}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	outerArgument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: outerArgumentState}))
	if err != nil {
		t.Fatalf("clone outer argument: %v", err)
	}
	rawInnerResult := runtime.ObjectValue(&failOnCloneCallObject{state: resultState})

	_, err = ctx.invokeHostMemberCall([]runtime.Variant{outerArgument}, func() (runtime.Variant, error) {
		return ctx.invokeHostMemberCall(nil, func() (runtime.Variant, error) {
			return rawInnerResult, nil
		})
	})
	if err == nil || !strings.Contains(err.Error(), "simulated outer AddRef failure") {
		t.Fatalf("nested Host error = %v, want outer AddRef failure", err)
	}
	if resultState.cloneCalls != 2 {
		t.Fatalf("result AddRef attempts = %d, want inner success plus outer failure", resultState.cloneCalls)
	}
	if resultState.releases != 2 {
		t.Fatalf("result Releases = %d, want raw inner result and retained inner result rollback", resultState.releases)
	}
	if outerArgumentState.releases != 1 {
		t.Fatalf("outer argument Releases = %d, want 1", outerArgumentState.releases)
	}
	if len(ctx.pendingVariantCleanup) != 0 || len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("unexpected pending cleanup: variants=%d clone=%d",
			len(ctx.pendingVariantCleanup), len(ctx.pendingCloneCleanup))
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("context Close after failed outer retain: %v", closeErr)
	}
	if resultState.releases != 2 || outerArgumentState.releases != 1 {
		t.Fatalf("context Close repeated rollback: result=%d outer=%d",
			resultState.releases, outerArgumentState.releases)
	}
}


func TestThreeLevelHostMemberResultRetentionFailureRollsBackEveryOwnershipLayer(t *testing.T) {
	argumentStates := []*environmentOwnedObjectState{
		{}, {}, {},
	}
	resultState := &failOnCloneCallState{failAt: 3}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	arguments := make([]runtime.Variant, len(argumentStates))
	for i, state := range argumentStates {
		argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: state}))
		if err != nil {
			t.Fatalf("clone argument %d: %v", i+1, err)
		}
		arguments[i] = argument
	}

	_, err := ctx.invokeHostMemberCall([]runtime.Variant{arguments[0]}, func() (runtime.Variant, error) {
		return ctx.invokeHostMemberCall([]runtime.Variant{arguments[1]}, func() (runtime.Variant, error) {
			return ctx.invokeHostMemberCall([]runtime.Variant{arguments[2]}, func() (runtime.Variant, error) {
				return runtime.ObjectValue(&failOnCloneCallObject{state: resultState}), nil
			})
		})
	})
	if err == nil || !strings.Contains(err.Error(), "simulated outer AddRef failure") {
		t.Fatalf("three-level nested Host error = %v, want third AddRef failure", err)
	}
	if resultState.cloneCalls != 3 {
		t.Fatalf("result AddRef attempts = %d, want 3 (inner, middle, outer)", resultState.cloneCalls)
	}
	if resultState.releases != 3 {
		t.Fatalf("result Releases = %d, want 3 (raw result and two retained layers rolled back)", resultState.releases)
	}
	for i, state := range argumentStates {
		if state.releases != 1 {
			t.Errorf("argument %d Releases = %d, want 1", i+1, state.releases)
		}
	}
	if len(ctx.pendingVariantCleanup) != 0 || len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending cleanup after three-level rollback: variants=%d clone=%d",
			len(ctx.pendingVariantCleanup), len(ctx.pendingCloneCleanup))
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("context Close after three-level rollback: %v", closeErr)
	}
	if resultState.releases != 3 {
		t.Fatalf("result Releases after Close = %d, want 3", resultState.releases)
	}
	for i, state := range argumentStates {
		if state.releases != 1 {
			t.Errorf("argument %d Releases after Close = %d, want 1", i+1, state.releases)
		}
	}
}
