package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestEnvironmentBackedExternalByRefCompletesAutomationWriteBack(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(10), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := env.Close(); err != nil {
			t.Errorf("close environment: %v", err)
		}
	}()

	reference, err := env.DispatchReference("counter")
	if err != nil {
		t.Fatal(err)
	}
	parameter := typelib.Parameter{
		Name: "counter", Type: "Long",
		Direction: typelib.DirectionInOut, ByReference: true,
	}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{
			Member: typelib.Member{
				Name: "Increment", Kind: typelib.MemberMethod,
				InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{parameter},
			},
		},
		[]semantic.BoundExternalArgument{{
			Parameter: parameter, Value: runtime.Long(10), Reference: reference,
		}},
	)
	if err != nil {
		t.Fatalf("build external dispatch request: %v", err)
	}

	set, err := runtime.BindAutomationDispatchReferences(
		request.Arguments,
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatalf("bind Automation ByRef references: %v", err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(41),
	}); err != nil {
		t.Fatalf("write Automation result cell: %v", err)
	}
	if err := set.WriteBack(); err != nil {
		t.Fatalf("write Automation result back to Environment: %v", err)
	}

	got, err := env.Get("counter")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 41 {
		t.Fatalf("Environment counter = %v, want 41", got)
	}
}

func TestEnvironmentBackedExternalByRefPreflightsAllDestinations(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("first", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	if err := env.Declare("fixed", runtime.Long(2), true); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := env.Close(); err != nil {
			t.Errorf("close environment: %v", err)
		}
	}()

	firstReference, err := env.DispatchReference("first")
	if err != nil {
		t.Fatal(err)
	}
	fixedReference, err := env.DispatchReference("fixed")
	if err != nil {
		t.Fatal(err)
	}
	first := typelib.Parameter{
		Name: "first", Type: "Long",
		Direction: typelib.DirectionInOut, ByReference: true,
	}
	fixed := typelib.Parameter{
		Name: "fixed", Type: "Long",
		Direction: typelib.DirectionInOut, ByReference: true,
	}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{
			Member: typelib.Member{
				Name: "UpdateBoth", Kind: typelib.MemberMethod,
				InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{first, fixed},
			},
		},
		[]semantic.BoundExternalArgument{
			{Parameter: first, Value: runtime.Long(1), Reference: firstReference},
			{Parameter: fixed, Value: runtime.Long(2), Reference: fixedReference},
		},
	)
	if err != nil {
		t.Fatalf("build external dispatch request: %v", err)
	}

	set, err := runtime.BindAutomationDispatchReferences(
		request.Arguments,
		[]runtime.AutomationVARTYPE{
			runtime.AutomationVTI4,
			runtime.AutomationVTI4,
		},
	)
	if err != nil {
		t.Fatalf("bind Automation ByRef references: %v", err)
	}
	for index, value := range []int32{11, 22} {
		if err := set.ByArgument[index].Cell.Write(runtime.AutomationValue{
			VARTYPE: runtime.AutomationVTI4, Value: value,
		}); err != nil {
			t.Fatalf("write Automation result cell %d: %v", index, err)
		}
	}

	if err := set.WriteBack(); !errors.Is(err, ErrConstantAssignment) {
		t.Fatalf("WriteBack error = %v, want ErrConstantAssignment", err)
	}
	for name, want := range map[string]int64{"first": 1, "fixed": 2} {
		got, err := env.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if value, _ := got.Int64(); value != want {
			t.Fatalf("%s = %v after rejected write-back, want unchanged %d", name, got, want)
		}
	}
}


func TestEnvironmentAutomationByRefRejectsWriteBackAfterOwnerScopeCloses(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(7), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	reference, err := env.DispatchReference("counter")
	if err != nil {
		t.Fatal(err)
	}
	set, err := runtime.BindAutomationDispatchReferences(
		[]runtime.DispatchArgument{{Name: "counter", ByReference: true, Reference: reference}},
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(99),
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("close declaring Environment: %v", err)
	}

	if err := set.WriteBack(); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("WriteBack after owner close = %v, want ErrEnvironmentClosed", err)
	}
	if status := set.Status(); status.PendingCompensations != 0 {
		t.Fatalf("expired-scope write-back created compensation: %+v", status)
	}
}

func TestChildEnvironmentAutomationByRefSurvivesChildCloseWhileParentOwnsCell(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.DeclareTyped("counter", runtime.Long(7), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	child := NewChildEnvironment(parent)
	reference, err := child.DispatchReference("counter")
	if err != nil {
		t.Fatal(err)
	}
	set, err := runtime.BindAutomationDispatchReferences(
		[]runtime.DispatchArgument{{Name: "counter", ByReference: true, Reference: reference}},
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(19),
	}); err != nil {
		t.Fatal(err)
	}
	if err := child.Close(); err != nil {
		t.Fatalf("close child Environment: %v", err)
	}
	if err := set.WriteBack(); err != nil {
		t.Fatalf("write back through parent-owned reference after child close: %v", err)
	}
	got, err := parent.Get("counter")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 19 {
		t.Fatalf("parent counter = %v, want 19", got)
	}
	if err := parent.Close(); err != nil {
		t.Fatal(err)
	}
}
