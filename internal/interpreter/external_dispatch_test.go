package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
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
	bound := &semantic.BoundExternalMember{
		LibraryIdentity: "lib-guid|1.0|0", LibraryName: "Example", TypeName: "Transformer",
		TypeIdentity: typelib.TypeIdentity{
			Library: typelib.Identity{GUID: "{LIB-GUID}", Version: "1.0", LCID: "0"},
			GUID: "{TRANSFORMER}", Name: "Transformer", Kind: typelib.KindDispatch,
		},
		Member: member,
	}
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
	if request.TypeIdentity != bound.TypeIdentity.Key() {
		t.Fatalf("declaring type identity = %q, want %q", request.TypeIdentity, bound.TypeIdentity.Key())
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
		var slots []semantic.BoundExternalArgument
		if tc.source == typelib.InvokePropertyPut || tc.source == typelib.InvokePropertyPutRef {
			parameter := typelib.Parameter{Name: "rhs", Type: "Variant", Direction: typelib.DirectionIn}
			member.Parameters = []typelib.Parameter{parameter}
			slots = []semantic.BoundExternalArgument{{Parameter: parameter, Value: runtime.String("assigned")}}
		}
		request, err := BuildExternalDispatchRequest(&semantic.BoundExternalMember{Member: member}, slots)
		if err != nil {
			t.Fatalf("%s: %v", tc.source, err)
		}
		if request.InvokeKind != tc.want {
			t.Fatalf("%s mapped to %s, want %s", tc.source, request.InvokeKind, tc.want)
		}
	}
}

func TestBuildExternalDispatchRequestPreservesIndexedPropertyPutRefOptionalMiddleSlot(t *testing.T) {
	row := typelib.Parameter{Name: "row", Type: "Long", Direction: typelib.DirectionIn}
	layer := typelib.Parameter{Name: "layer", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int64(17)}
	column := typelib.Parameter{Name: "column", Type: "Long", Direction: typelib.DirectionIn}
	rhs := typelib.Parameter{Name: "value", Type: "IDispatch", Direction: typelib.DirectionIn}
	member := typelib.Member{
		Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
		Parameters: []typelib.Parameter{row, layer, column, rhs},
	}
	assignedObject := runtime.ObjectValue(&testHostObject{})
	request, err := BuildExternalDispatchRequest(&semantic.BoundExternalMember{Member: member}, []semantic.BoundExternalArgument{
		{Parameter: row, Value: runtime.Long(10), Named: true},
		{Parameter: layer, Missing: true, Named: false},
		{Parameter: column, Value: runtime.Long(40), Named: true},
		{Parameter: rhs, Value: assignedObject},
	})
	if err != nil { t.Fatalf("build indexed PropertyPutRef request: %v", err) }
	if request.InvokeKind != runtime.DispatchInvokePropertyPutRef {
		t.Fatalf("invoke kind = %s, want PropertyPutRef", request.InvokeKind)
	}
	if len(request.Arguments) != 4 { t.Fatalf("argument slots = %d, want 4", len(request.Arguments)) }
	for i, name := range []string{"row", "layer", "column", "value"} {
		if request.Arguments[i].Name != name { t.Fatalf("slot %d name = %q, want %q", i, request.Arguments[i].Name, name) }
	}
	optional := request.Arguments[1]
	if !optional.Missing || optional.Value.Kind() != runtime.MissingKind || !optional.Optional || !optional.HasDefault {
		t.Fatalf("middle Optional slot metadata = %+v, want Missing/Optional/HasDefault", optional)
	}
	if got, err := optional.Default.Int64(); err != nil || got != 17 {
		t.Fatalf("middle Optional default = %v (%v), want 17", optional.Default, err)
	}
	if request.Arguments[3].Missing || !request.Arguments[3].IsPropertyValue {
		t.Fatalf("assigned object slot = %+v, want non-Missing DISPID_PROPERTYPUT value slot", request.Arguments[3])
	}
	gotObject, err := request.Arguments[3].Value.Object()
	if err != nil { t.Fatalf("read assigned object: %v", err) }
	wantObject, err := assignedObject.Object()
	if err != nil { t.Fatalf("read expected object: %v", err) }
	if gotObject != wantObject { t.Fatalf("assigned object identity = %p, want %p", gotObject, wantObject) }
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


func TestExternalVariableDispatchReferencesExposeSharedCellIdentity(t *testing.T) {
	sharedCell := &variable{name: "counter", value: runtime.Long(1)}
	first := &externalVariableReference{cell: sharedCell}
	second := &externalVariableReference{cell: sharedCell}
	other := &externalVariableReference{cell: &variable{name: "other", value: runtime.Long(9)}}

	firstIdentity, ok := any(first).(runtime.DispatchReferenceIdentity)
	if !ok {
		t.Fatal("external variable reference does not expose dispatch identity")
	}
	secondIdentity, ok := any(second).(runtime.DispatchReferenceIdentity)
	if !ok {
		t.Fatal("second external variable reference does not expose dispatch identity")
	}
	otherIdentity, ok := any(other).(runtime.DispatchReferenceIdentity)
	if !ok {
		t.Fatal("distinct external variable reference does not expose dispatch identity")
	}
	if firstIdentity.DispatchReferenceIdentity() != secondIdentity.DispatchReferenceIdentity() {
		t.Fatal("separate wrappers for the same VBA variable must expose identical storage identity")
	}
	if firstIdentity.DispatchReferenceIdentity() == otherIdentity.DispatchReferenceIdentity() {
		t.Fatal("different VBA variables must expose different storage identities")
	}
	if err := first.Write(runtime.Long(27)); err != nil {
		t.Fatalf("write through first alias: %v", err)
	}
	value, err := second.Read()
	if err != nil {
		t.Fatalf("read through second alias: %v", err)
	}
	if got, _ := value.Int64(); got != 27 {
		t.Fatalf("second alias read %v after first alias write, want 27", value)
	}
}


func TestBuildExternalDispatchRequestDoesNotExposeOutParameterInputValue(t *testing.T) {
	out := typelib.Parameter{Name: "result", Type: "Long", Direction: typelib.DirectionOut, ByReference: true}
	inout := typelib.Parameter{Name: "counter", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true}
	member := typelib.Member{Name: "Calculate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{out, inout}}
	outReference := &testDispatchReference{value: runtime.Long(123)}
	inoutReference := &testDispatchReference{value: runtime.Long(7)}
	request, err := BuildExternalDispatchRequest(&semantic.BoundExternalMember{Member: member}, []semantic.BoundExternalArgument{
		{Parameter: out, Value: runtime.Long(123), Reference: outReference},
		{Parameter: inout, Value: runtime.Long(7), Reference: inoutReference},
	})
	if err != nil { t.Fatal(err) }
	if request.Arguments[0].Value.Kind() != runtime.EmptyKind {
		t.Fatalf("[out] input value = %v, want Empty", request.Arguments[0].Value)
	}
	if request.Arguments[0].Reference != outReference {
		t.Fatal("[out] caller storage reference was not preserved")
	}
	if got, _ := request.Arguments[1].Value.Int64(); got != 7 {
		t.Fatalf("[in,out] input value = %v, want 7", request.Arguments[1].Value)
	}
	if request.Arguments[1].Reference != inoutReference {
		t.Fatal("[in,out] caller storage reference was not preserved")
	}
}


func TestBuildExternalDispatchRequestRejectsOutParameterWithoutByRef(t *testing.T) {
	parameter := typelib.Parameter{Name: "result", Type: "Long", Direction: typelib.DirectionOut}
	member := typelib.Member{Name: "Calculate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
	_, err := BuildExternalDispatchRequest(&semantic.BoundExternalMember{Member: member}, []semantic.BoundExternalArgument{{Parameter: parameter, Value: runtime.Long(0)}})
	if err == nil {
		t.Fatal("expected [out] parameter without ByRef to be rejected")
	}
}

func TestOptionalExternalOutParameterPreservesOmissionSemantics(t *testing.T) {
	parameter := typelib.Parameter{Name: "result", Type: "Long", Direction: typelib.DirectionOut, ByReference: true, Optional: true}
	member := typelib.Member{Name: "Fill", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
	bound := &semantic.BoundExternalMember{Member: member}
	for _, tc := range []struct {
		name string
		arguments []semantic.ExternalArgument
	}{
		{name: "omitted", arguments: nil},
		{name: "explicit Missing", arguments: []semantic.ExternalArgument{{Name: "result", Missing: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slots, err := bound.BindArguments(tc.arguments)
			if err != nil { t.Fatalf("bind optional [out] argument: %v", err) }
			if len(slots) != 1 || !slots[0].Missing { t.Fatalf("bound slot = %#v, want Missing", slots) }
			request, err := BuildExternalDispatchRequest(bound, slots)
			if err != nil { t.Fatalf("build dispatch request: %v", err) }
			argument := request.Arguments[0]
			if !argument.Missing || argument.Value.Kind() != runtime.MissingKind || argument.Reference != nil || argument.ByReference || argument.Named {
				t.Fatalf("omitted optional [out] slot = %#v, want positional by-value Missing without a caller reference", argument)
			}
			layout, err := runtime.BuildAutomationDispatchParameters(request, nil)
			if err != nil { t.Fatalf("build DISPPARAMS for omitted optional [out]: %v", err) }
			if len(layout.Arguments) != 1 || len(layout.NamedDISPIDs) != 0 || layout.Arguments[0].Value.Kind() != runtime.MissingKind || layout.Arguments[0].ByReference {
				t.Fatalf("omitted optional [out] DISPPARAMS = %#v (named DISPIDs: %v)", layout.Arguments, layout.NamedDISPIDs)
			}
		})
	}
}

func TestSuppliedOptionalExternalOutParameterRetainsWritebackReference(t *testing.T) {
	parameter := typelib.Parameter{Name: "result", Type: "Long", Direction: typelib.DirectionOut, ByReference: true, Optional: true}
	member := typelib.Member{Name: "Fill", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
	bound := &semantic.BoundExternalMember{Member: member}
	reference := &testDispatchReference{value: runtime.Long(9)}
	slots, err := bound.BindArguments([]semantic.ExternalArgument{{Name: "result", Value: runtime.Long(9), Reference: reference}})
	if err != nil { t.Fatalf("bind supplied optional [out] argument: %v", err) }
	request, err := BuildExternalDispatchRequest(bound, slots)
	if err != nil { t.Fatalf("build dispatch request: %v", err) }
	argument := request.Arguments[0]
	if argument.Missing || argument.Value.Kind() != runtime.EmptyKind || argument.Reference != reference {
		t.Fatalf("supplied optional [out] slot = %#v, want Empty with caller reference", argument)
	}
}


func TestBuildExternalDispatchRequestRejectsInvalidParameterDirection(t *testing.T) {
	parameter := typelib.Parameter{Name: "value", Type: "Long", Direction: typelib.ParameterDirection("output"), ByReference: true}
	member := typelib.Member{Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
	_, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{Parameter: parameter, Value: runtime.Long(1), Reference: &testDispatchReference{value: runtime.Long(1)}}},
	)
	if err == nil {
		t.Fatal("expected invalid parameter direction to be rejected at dispatch boundary")
	}
}


func TestBuildExternalDispatchRequestPreservesRawTypeLibraryMetadata(t *testing.T) {
	returnLibrary := &typelib.Identity{GUID: "{RETURN-LIB}", Version: "2.1", LCID: "0"}
	parameterLibrary := &typelib.Identity{GUID: "{PARAM-LIB}", Version: "1.0", LCID: "1033"}
	parameter := typelib.Parameter{
		Name: "value", Type: "ExternalRecord", TypeLibrary: parameterLibrary,
		Direction: typelib.DirectionInOut, ByReference: true,
		ParamFlags: typelib.ParamFlagIn | typelib.ParamFlagOut, HasParamFlags: true,
	}
	member := typelib.Member{
		Name: "Transform", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		ReturnType: "ExternalResult", ReturnTypeLibrary: returnLibrary,
		FunctionFlags: typelib.FuncFlagHidden | typelib.FuncFlagRestricted,
		CallingConvention: typelib.CallConventionStdCall,
		CallingConventionCode: 4, HasCallingConventionCode: true,
		OptionalParameterCount: 2,
		Parameters: []typelib.Parameter{parameter},
	}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{
			Parameter: parameter,
			Value: runtime.Long(12),
			Reference: &testDispatchReference{value: runtime.Long(12)},
		}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if request.ReturnTypeLibraryIdentity != returnLibrary.Key() {
		t.Fatalf("return type library identity = %q, want %q", request.ReturnTypeLibraryIdentity, returnLibrary.Key())
	}
	if request.FunctionFlags != member.FunctionFlags ||
		request.CallingConvention != string(typelib.CallConventionStdCall) ||
		request.CallingConventionCode != 4 || !request.HasCallingConventionCode ||
		request.OptionalParameterCount != 2 {
		t.Fatalf("function metadata not preserved: %#v", request)
	}
	got := request.Arguments[0]
	if got.ParameterTypeLibraryIdentity != parameterLibrary.Key() ||
		!got.HasParamFlags || got.ParamFlags != parameter.ParamFlags {
		t.Fatalf("parameter type qualification/raw flags not preserved: %#v", got)
	}
}

func TestBuildExternalDispatchRequestRejectsConflictingRawParameterFlags(t *testing.T) {
	parameter := typelib.Parameter{
		Name: "value", Type: "Long",
		Direction: typelib.DirectionIn, ByReference: true,
		ParamFlags: typelib.ParamFlagIn | typelib.ParamFlagOut, HasParamFlags: true,
	}
	member := typelib.Member{
		Name: "Transform", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		Parameters: []typelib.Parameter{parameter},
	}
	_, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{
			Parameter: parameter,
			Value: runtime.Long(1),
			Reference: &testDispatchReference{value: runtime.Long(1)},
		}},
	)
	if err == nil {
		t.Fatal("expected conflicting raw PARAMFLAGS to be rejected")
	}
}


func TestBuildExternalDispatchRequestRejectsMissingRequiredParameter(t *testing.T) {
	parameter := typelib.Parameter{Name: "FileName", Type: "BSTR", Direction: typelib.DirectionIn}
	member := typelib.Member{Name: "Open", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
	_, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{Parameter: parameter, Missing: true}},
	)
	if err == nil {
		t.Fatal("expected a required parameter to reject Missing")
	}
}

func TestBuildExternalDispatchRequestRejectsVariadicValuesForNonParamArray(t *testing.T) {
	parameter := typelib.Parameter{Name: "Value", Type: "Variant", Direction: typelib.DirectionIn}
	member := typelib.Member{Name: "SetValue", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
	_, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{Parameter: parameter, Value: runtime.String("one"), Variadic: []any{runtime.String("two")}}},
	)
	if err == nil {
		t.Fatal("expected variadic values on a non-ParamArray parameter to be rejected")
	}
}

func TestBuildExternalDispatchRequestRejectsMissingParamArray(t *testing.T) {
	parameter := typelib.Parameter{Name: "Items", Type: "Variant", Direction: typelib.DirectionIn, IsParamArray: true}
	member := typelib.Member{Name: "Collect", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
	_, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{Parameter: parameter, Missing: true}},
	)
	if err == nil {
		t.Fatal("expected ParamArray to represent no values as an empty variadic list, not Missing")
	}
}

func TestBuildExternalDispatchRequestAllowsMissingOptionalParameter(t *testing.T) {
	parameter := typelib.Parameter{Name: "Format", Type: "Variant", Direction: typelib.DirectionIn, Optional: true}
	member := typelib.Member{Name: "SaveAs", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{Parameter: parameter, Missing: true}},
	)
	if err != nil {
		t.Fatalf("optional Missing argument was rejected: %v", err)
	}
	if !request.Arguments[0].Missing || request.Arguments[0].Value.Kind() != runtime.MissingKind {
		t.Fatalf("optional argument = %#v, want Missing sentinel", request.Arguments[0])
	}
}


func TestBuildExternalDispatchRequestPreservesNamedArgumentOrigin(t *testing.T) {
	parameters := []typelib.Parameter{
		{Name: "FileName", Type: "BSTR", Direction: typelib.DirectionIn},
		{Name: "Format", Type: "Long", Direction: typelib.DirectionIn, Optional: true},
	}
	bound := &semantic.BoundExternalMember{Member: typelib.Member{
		Name: "SaveAs", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: parameters,
	}}
	slots, err := bound.BindArguments([]semantic.ExternalArgument{
		{Name: "Format", Value: runtime.Long(2)},
		{Name: "FileName", Value: runtime.String("report.docx")},
	})
	if err != nil { t.Fatal(err) }
	request, err := BuildExternalDispatchRequest(bound, slots)
	if err != nil { t.Fatal(err) }
	if !request.Arguments[0].Named || !request.Arguments[1].Named {
		t.Fatalf("named argument metadata lost in dispatch projection: %#v", request.Arguments)
	}
}

func TestBuildExternalDispatchRequestMarksPropertyPutValueSlot(t *testing.T) {
	for _, kind := range []typelib.InvokeKind{typelib.InvokePropertyPut, typelib.InvokePropertyPutRef} {
		t.Run(string(kind), func(t *testing.T) {
			index := typelib.Parameter{Name: "Index", Type: "Long", Direction: typelib.DirectionIn}
			value := typelib.Parameter{Name: "rhs", Type: "Variant", Direction: typelib.DirectionIn}
			member := typelib.Member{
				Name: "Item", Kind: typelib.MemberProperty, InvokeKind: kind,
				Parameters: []typelib.Parameter{index, value},
			}
			slots := []semantic.BoundExternalArgument{
				{Parameter: index, Value: runtime.Long(3)},
				{Parameter: value, Value: runtime.String("replacement")},
			}
			request, err := BuildExternalDispatchRequest(&semantic.BoundExternalMember{Member: member}, slots)
			if err != nil { t.Fatal(err) }
			if request.Arguments[0].IsPropertyValue || !request.Arguments[1].IsPropertyValue {
				t.Fatalf("property value slot markers = %#v", request.Arguments)
			}
			if runtime.DispatchPropertyPutDISPID != -3 {
				t.Fatalf("DISPID_PROPERTYPUT = %d, want -3", runtime.DispatchPropertyPutDISPID)
			}
		})
	}
}


func TestExternalParamArrayFlowsIntoAutomationDISPPARAMS(t *testing.T) {
    parameters := []typelib.Parameter{
        {Name:"prefix", Type:"Long", Direction:typelib.DirectionIn},
        {Name:"rest", Type:"Variant", Direction:typelib.DirectionIn, IsParamArray:true},
    }
    bound := &semantic.BoundExternalMember{Member:typelib.Member{
        Name:"Collect", Kind:typelib.MemberMethod, InvokeKind:typelib.InvokeMethod, Parameters:parameters,
    }}
    slots, err := bound.BindArguments([]semantic.ExternalArgument{
        {Value:runtime.Long(10)},
        {Value:runtime.String("first")},
        {Value:runtime.Long(20)},
        {Value:runtime.Boolean(true)},
    })
    if err != nil { t.Fatalf("bind external arguments: %v", err) }
    request, err := BuildExternalDispatchRequest(bound, slots)
    if err != nil { t.Fatalf("build dispatch request: %v", err) }
    parametersLayout, err := runtime.BuildAutomationDispatchParameters(request, nil)
    if err != nil { t.Fatalf("build DISPPARAMS: %v", err) }

    want := []struct{name string; kind runtime.Kind}{
        {"rest", runtime.BooleanKind},
        {"rest", runtime.LongKind},
        {"rest", runtime.StringKind},
        {"prefix", runtime.LongKind},
    }
    if len(parametersLayout.Arguments) != len(want) {
        t.Fatalf("DISPPARAMS has %d arguments, want %d: %#v", len(parametersLayout.Arguments), len(want), parametersLayout.Arguments)
    }
    for i, expected := range want {
        actual := parametersLayout.Arguments[i]
        if actual.Name != expected.name || actual.Value.Kind() != expected.kind {
            t.Fatalf("rgvarg[%d] = %#v, want %s/%s", i, actual, expected.name, expected.kind)
        }
    }
}

func TestExternalEmptyParamArrayContributesNoAutomationArguments(t *testing.T) {
    parameter := typelib.Parameter{Name:"rest", Type:"Variant", Direction:typelib.DirectionIn, IsParamArray:true}
    bound := &semantic.BoundExternalMember{Member:typelib.Member{
        Name:"Collect", Kind:typelib.MemberMethod, InvokeKind:typelib.InvokeMethod, Parameters:[]typelib.Parameter{parameter},
    }}
    slots, err := bound.BindArguments(nil)
    if err != nil { t.Fatalf("bind empty ParamArray: %v", err) }
    request, err := BuildExternalDispatchRequest(bound, slots)
    if err != nil { t.Fatalf("build empty ParamArray request: %v", err) }
    layout, err := runtime.BuildAutomationDispatchParameters(request, nil)
    if err != nil { t.Fatalf("build empty ParamArray DISPPARAMS: %v", err) }
    if len(layout.Arguments) != 0 || len(layout.NamedDISPIDs) != 0 {
        t.Fatalf("empty ParamArray generated Automation arguments: %#v", layout)
    }
}


func TestBuildExternalDispatchRequestMapsIntrinsicAutomationVARTypes(t *testing.T) {
	cases := []struct {
		name string
		want runtime.AutomationVARTYPE
	}{
		{"Variant", runtime.AutomationVTVariant},
		{" Integer ", runtime.AutomationVTI2},
		{"Long", runtime.AutomationVTI4},
		{"LongLong", runtime.AutomationVTI8},
		{"Byte", runtime.AutomationVTUI1},
		{"Boolean", runtime.AutomationVTBool},
		{"Single", runtime.AutomationVTR4},
		{"Double", runtime.AutomationVTR8},
		{"Currency", runtime.AutomationVTCurrency},
		{"Date", runtime.AutomationVTDate},
		{"String", runtime.AutomationVTBSTR},
		{"Object", runtime.AutomationVTDispatch},
		{"IDispatch", runtime.AutomationVTDispatch},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			parameter := typelib.Parameter{Name: "value", Type: test.name}
			member := typelib.Member{Name: "Use", InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
			request, err := BuildExternalDispatchRequest(
				&semantic.BoundExternalMember{Member: member},
				[]semantic.BoundExternalArgument{{Parameter: parameter, Value: runtime.Empty()}},
			)
			if err != nil { t.Fatal(err) }
			if got := request.Arguments[0].AutomationType; got != test.want {
				t.Fatalf("AutomationType = %#x, want %#x", got, test.want)
			}
		})
	}
}

func TestBuildExternalDispatchRequestLeavesUserDefinedVARTYPEUnresolved(t *testing.T) {
	library := &typelib.Identity{GUID: "{12345678-1234-1234-1234-123456789ABC}", Version: "1.0"}
	parameter := typelib.Parameter{Name: "value", Type: "Long", TypeLibrary: library}
	member := typelib.Member{Name: "Use", InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{parameter}}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{Parameter: parameter, Value: runtime.Empty()}},
	)
	if err != nil { t.Fatal(err) }
	if got := request.Arguments[0].AutomationType; got != runtime.AutomationVTEmpty {
		t.Fatalf("qualified user-defined AutomationType = %#x, want unresolved", got)
	}
}


func TestExternalAutomationVARTYPEMapsIntrinsicTypesCaseInsensitively(t *testing.T) {
	tests := []struct {
		name string
		want runtime.AutomationVARTYPE
	}{
		{"Variant", runtime.AutomationVTVariant},
		{"INTEGER", runtime.AutomationVTI2},
		{" Long ", runtime.AutomationVTI4},
		{"LongLong", runtime.AutomationVTI8},
		{"Byte", runtime.AutomationVTUI1},
		{"Boolean", runtime.AutomationVTBool},
		{"Single", runtime.AutomationVTR4},
		{"Double", runtime.AutomationVTR8},
		{"Currency", runtime.AutomationVTCurrency},
		{"Date", runtime.AutomationVTDate},
		{"String", runtime.AutomationVTBSTR},
		{"Object", runtime.AutomationVTDispatch},
		{"IDispatch", runtime.AutomationVTDispatch},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := externalAutomationVARTYPE(typelib.Parameter{Type: tc.name}); got != tc.want {
				t.Fatalf("externalAutomationVARTYPE(%q) = %#x, want %#x", tc.name, got, tc.want)
			}
		})
	}
}

func TestExternalAutomationVARTYPEDoesNotGuessQualifiedTypeByName(t *testing.T) {
	// A user-defined type can have the same spelling as an intrinsic VBA
	// type. The presence of a type-library identity must therefore prevent
	// name-only VARTYPE inference; the resolver owns qualified type mapping.
	parameter := typelib.Parameter{
		Type:        "Long",
		TypeLibrary: &typelib.Identity{},
	}
	if got := externalAutomationVARTYPE(parameter); got != runtime.AutomationVTEmpty {
		t.Fatalf("qualified Long VARTYPE = %#x, want unspecified", got)
	}
}


func TestBuildExternalDispatchRequestRejectsMismatchedDeclaringLibraryIdentity(t *testing.T) {
	member := typelib.Member{Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod}
	bound := &semantic.BoundExternalMember{
		LibraryIdentity: "expected-library",
		TypeIdentity: typelib.TypeIdentity{
			Library: typelib.Identity{GUID: "{OTHER-LIBRARY}", Version: "1.0", LCID: "0"},
			GUID: "{I-RUNNER}", Name: "IRunner", Kind: typelib.KindDispatch,
		},
		Member: member,
	}
	if _, err := BuildExternalDispatchRequest(bound, nil); err == nil {
		t.Fatal("expected mismatched declaring type library identity to be rejected")
	}
}


func TestExternalMixedArgumentsPreserveOptionalDefaultAtDispatchBoundary(t *testing.T) {
	parameters := []typelib.Parameter{
		{Name: "fileName", Type: "String", Direction: typelib.DirectionIn},
		{Name: "mode", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int64(1)},
	}
	bound := &semantic.BoundExternalMember{Member: typelib.Member{
		Name: "Open", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: parameters,
	}}
	slots, err := bound.BindArguments([]semantic.ExternalArgument{{Value: runtime.String("report.xlsx")}})
	if err != nil {
		t.Fatalf("bind omitted Optional argument: %v", err)
	}
	request, err := BuildExternalDispatchRequest(bound, slots)
	if err != nil {
		t.Fatalf("build dispatch request: %v", err)
	}
	if len(request.Arguments) != 2 {
		t.Fatalf("got %d dispatch arguments, want 2", len(request.Arguments))
	}
	if request.Arguments[0].Missing || request.Arguments[0].Value.Kind() != runtime.StringKind {
		t.Fatalf("required positional argument = %#v", request.Arguments[0])
	}
	if !request.Arguments[1].Missing || request.Arguments[1].Value.Kind() != runtime.MissingKind ||
		!request.Arguments[1].Optional || !request.Arguments[1].HasDefault {
		t.Fatalf("omitted Optional default slot = %#v", request.Arguments[1])
	}
	if request.Arguments[1].Default.Kind() != runtime.LongKind {
		t.Fatalf("Optional default value kind = %v, want Long", request.Arguments[1].Default.Kind())
	}
}


func TestBuildExternalDispatchRequestCarriesEnvironmentVariableReference(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(7), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := env.Close(); err != nil { t.Errorf("close environment: %v", err) }
	}()
	reference, err := env.DispatchReference("counter")
	if err != nil { t.Fatal(err) }
	parameter := typelib.Parameter{
		Name: "value", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true,
	}
	member := typelib.Member{
		Name: "Increment", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		Parameters: []typelib.Parameter{parameter},
	}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{
			Parameter: parameter, Value: runtime.Long(7), Reference: reference,
		}},
	)
	if err != nil { t.Fatalf("build dispatch request: %v", err) }
	argument := request.Arguments[0]
	if argument.Reference != reference || !argument.ByReference {
		t.Fatalf("dispatch argument lost caller reference: %+v", argument)
	}
	if err := argument.Reference.Write(runtime.Long(19)); err != nil {
		t.Fatalf("write through dispatch request reference: %v", err)
	}
	stored, err := env.Get("counter")
	if err != nil { t.Fatal(err) }
	if got, _ := stored.Int64(); got != 19 {
		t.Fatalf("environment variable after dispatch-reference write = %d, want 19", got)
	}
}


func TestEnvironmentDispatchReferenceCompletesAutomationByRefWriteBack(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(7), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := env.Close(); err != nil { t.Errorf("close environment: %v", err) }
	}()
	reference, err := env.DispatchReference("counter")
	if err != nil { t.Fatal(err) }
	parameter := typelib.Parameter{
		Name: "value", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true,
	}
	member := typelib.Member{
		Name: "Increment", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		Parameters: []typelib.Parameter{parameter},
	}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{
			Parameter: parameter, Value: runtime.Long(7), Reference: reference,
		}},
	)
	if err != nil { t.Fatalf("build dispatch request: %v", err) }
	argument := request.Arguments[0]
	set, err := runtime.BindAutomationDispatchReferences(
		request.Arguments,
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil { t.Fatalf("bind Automation ByRef references: %v", err) }
	if len(set.Bindings()) != 1 || set.ByArgument[0] == nil {
		t.Fatalf("Automation binding set = %#v, want one ByRef binding", set)
	}
	if set.ByArgument[0].Reference != argument.Reference {
		t.Fatal("Automation binding did not retain the Environment-backed reference")
	}
	// Model the native dispatcher changing its temporary VARIANTARG. The
	// runtime must publish this staged result through the original VBA cell.
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(31),
	}); err != nil {
		t.Fatalf("stage native ByRef result: %v", err)
	}
	if err := set.WriteBack(); err != nil {
		t.Fatalf("write Automation ByRef result back: %v", err)
	}
	stored, err := env.Get("counter")
	if err != nil { t.Fatal(err) }
	if got, _ := stored.Int64(); got != 31 {
		t.Fatalf("VBA variable after Automation write-back = %d, want 31", got)
	}
	if status := set.Status(); status.Outcome != runtime.AutomationDispatchReferenceSetWrittenBack || !status.CompensationComplete {
		t.Fatalf("Automation write-back status = %+v, want successful complete write-back", status)
	}
}

func TestEnvironmentDispatchReferenceRejectsAutomationWriteBackAfterScopeClose(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(7), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	reference, err := env.DispatchReference("counter")
	if err != nil { t.Fatal(err) }
	parameter := typelib.Parameter{
		Name: "value", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true,
	}
	member := typelib.Member{
		Name: "Increment", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		Parameters: []typelib.Parameter{parameter},
	}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{{
			Parameter: parameter, Value: runtime.Long(7), Reference: reference,
		}},
	)
	if err != nil { t.Fatalf("build dispatch request: %v", err) }
	set, err := runtime.BindAutomationDispatchReferences(
		request.Arguments,
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil { t.Fatalf("bind Automation ByRef references: %v", err) }
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(31),
	}); err != nil {
		t.Fatalf("stage native ByRef result: %v", err)
	}
	if err := env.Close(); err != nil { t.Fatalf("close caller scope: %v", err) }
	if err := set.WriteBack(); err == nil {
		t.Fatal("Automation write-back unexpectedly succeeded after caller scope closed")
	}
	if status := set.Status(); status.Outcome != runtime.AutomationDispatchReferenceSetBound {
		t.Fatalf("write-back outcome = %s, want bound after rejected preflight", status.Outcome)
	}
}


func TestEnvironmentDispatchReferencePreservesDuplicateByRefAliasesThroughWriteBack(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(4), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := env.Close(); err != nil { t.Errorf("close environment: %v", err) }
	}()
	first, err := env.DispatchReference("counter")
	if err != nil { t.Fatal(err) }
	second, err := env.DispatchReference("COUNTER")
	if err != nil { t.Fatal(err) }
	parameters := []typelib.Parameter{
		{Name: "left", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
		{Name: "right", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
	}
	member := typelib.Member{
		Name: "Swap", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		Parameters: parameters,
	}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{Member: member},
		[]semantic.BoundExternalArgument{
			{Parameter: parameters[0], Value: runtime.Long(4), Reference: first},
			{Parameter: parameters[1], Value: runtime.Long(4), Reference: second},
		},
	)
	if err != nil { t.Fatalf("build aliased dispatch request: %v", err) }
	set, err := runtime.BindAutomationDispatchReferences(
		request.Arguments,
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4, runtime.AutomationVTI4},
	)
	if err != nil { t.Fatalf("bind aliased Automation references: %v", err) }
	if len(set.Bindings()) != 1 || set.ByArgument[0] != set.ByArgument[1] {
		t.Fatalf("duplicate ByRef arguments did not share one binding: bindings=%d, slots=(%p,%p)",
			len(set.Bindings()), set.ByArgument[0], set.ByArgument[1])
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(88),
	}); err != nil {
		t.Fatalf("stage aliased Automation result: %v", err)
	}
	if err := set.WriteBack(); err != nil { t.Fatalf("write back aliased result: %v", err) }
	stored, err := env.Get("counter")
	if err != nil { t.Fatal(err) }
	if got, _ := stored.Int64(); got != 88 {
		t.Fatalf("aliased caller variable = %d, want 88", got)
	}
}


func TestEnvironmentDispatchReferenceAutomationWriteBackPreflightsConstBeforeAnyMutation(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("first", runtime.Long(1), runtime.LongKind, false); err != nil { t.Fatal(err) }
	if err := env.DeclareTyped("locked", runtime.Long(2), runtime.LongKind, true); err != nil { t.Fatal(err) }
	defer func() { if err := env.Close(); err != nil { t.Errorf("close environment: %v", err) } }()
	first, err := env.DispatchReference("first")
	if err != nil { t.Fatal(err) }
	locked, err := env.DispatchReference("locked")
	if err != nil { t.Fatal(err) }
	parameters := []typelib.Parameter{
		{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
		{Name: "locked", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
	}
	member := typelib.Member{Name: "Update", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: parameters}
	request, err := BuildExternalDispatchRequest(&semantic.BoundExternalMember{Member: member}, []semantic.BoundExternalArgument{
		{Parameter: parameters[0], Value: runtime.Long(1), Reference: first},
		{Parameter: parameters[1], Value: runtime.Long(2), Reference: locked},
	})
	if err != nil { t.Fatalf("build request: %v", err) }
	set, err := runtime.BindAutomationDispatchReferences(request.Arguments, []runtime.AutomationVARTYPE{
		runtime.AutomationVTI4, runtime.AutomationVTI4,
	})
	if err != nil { t.Fatalf("bind Automation references: %v", err) }
	for index, binding := range set.Bindings() {
		if err := binding.Cell.Write(runtime.AutomationValue{
			VARTYPE: runtime.AutomationVTI4, Value: int32(100 + index),
		}); err != nil { t.Fatalf("stage argument %d: %v", index, err) }
	}
	if err := set.WriteBack(); err == nil {
		t.Fatal("write-back unexpectedly succeeded when a later caller variable is Const")
	}
	firstValue, err := env.Get("first")
	if err != nil { t.Fatal(err) }
	if got, _ := firstValue.Int64(); got != 1 {
		t.Fatalf("first variable after rejected preflight = %d, want original value 1", got)
	}
	lockedValue, err := env.Get("locked")
	if err != nil { t.Fatal(err) }
	if got, _ := lockedValue.Int64(); got != 2 {
		t.Fatalf("Const variable after rejected preflight = %d, want original value 2", got)
	}
	if status := set.Status(); status.Outcome != runtime.AutomationDispatchReferenceSetBound || !status.CompensationComplete {
		t.Fatalf("write-back status = %+v, want still bound with no compensation required", status)
	}
}


func TestEnvironmentDispatchReferenceAutomationWriteBackPreflightsTypedAssignmentFailure(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("first", runtime.Long(1), runtime.LongKind, false); err != nil { t.Fatal(err) }
	if err := env.DeclareTyped("second", runtime.Long(2), runtime.LongKind, false); err != nil { t.Fatal(err) }
	defer func() { if err := env.Close(); err != nil { t.Errorf("close environment: %v", err) } }()
	first, err := env.DispatchReference("first")
	if err != nil { t.Fatal(err) }
	second, err := env.DispatchReference("second")
	if err != nil { t.Fatal(err) }
	parameters := []typelib.Parameter{
		{Name: "first", Type: "Variant", Direction: typelib.DirectionInOut, ByReference: true},
		{Name: "second", Type: "Variant", Direction: typelib.DirectionInOut, ByReference: true},
	}
	member := typelib.Member{Name: "Update", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: parameters}
	request, err := BuildExternalDispatchRequest(&semantic.BoundExternalMember{Member: member}, []semantic.BoundExternalArgument{
		{Parameter: parameters[0], Value: runtime.Long(1), Reference: first},
		{Parameter: parameters[1], Value: runtime.Long(2), Reference: second},
	})
	if err != nil { t.Fatalf("build request: %v", err) }
	set, err := runtime.BindAutomationDispatchReferences(request.Arguments, []runtime.AutomationVARTYPE{
		runtime.AutomationVTVariant, runtime.AutomationVTVariant,
	})
	if err != nil { t.Fatalf("bind Automation references: %v", err) }
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTI4, Value: int32(101)}); err != nil {
		t.Fatalf("stage first result: %v", err)
	}
	if err := set.ByArgument[1].Cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTBSTR, Value: "not-a-number"}); err != nil {
		t.Fatalf("stage invalid typed result: %v", err)
	}
	if err := set.WriteBack(); err == nil {
		t.Fatal("write-back unexpectedly accepted a nonnumeric String for a Long variable")
	}
	for name, want := range map[string]int64{"first": 1, "second": 2} {
		value, err := env.Get(name)
		if err != nil { t.Fatalf("read %s after rejected preflight: %v", name, err) }
		if got, _ := value.Int64(); got != want {
			t.Errorf("%s after rejected preflight = %d, want original value %d", name, got, want)
		}
	}
	if status := set.Status(); status.Outcome != runtime.AutomationDispatchReferenceSetBound || !status.CompensationComplete || status.PendingCompensations != 0 {
		t.Fatalf("write-back status = %+v, want Bound with no compensation required", status)
	}
	// A deterministic preflight failure leaves the set repairable. Replace the
	// invalid staged result and retry without rebuilding the native bindings.
	if err := set.ByArgument[1].Cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTI4, Value: int32(202)}); err != nil {
		t.Fatalf("repair staged second result: %v", err)
	}
	if err := set.WriteBack(); err != nil {
		t.Fatalf("retry WriteBack after repairing staged value: %v", err)
	}
	for name, want := range map[string]int64{"first": 101, "second": 202} {
		value, err := env.Get(name)
		if err != nil { t.Fatalf("read %s after retry: %v", name, err) }
		if got, _ := value.Int64(); got != want {
			t.Errorf("%s after retry = %d, want %d", name, got, want)
		}
	}
	if status := set.Status(); status.Outcome != runtime.AutomationDispatchReferenceSetWrittenBack || !status.CompensationComplete {
		t.Fatalf("retry status = %+v, want WrittenBack", status)
	}
}


func TestEnvironmentDispatchReferenceWritePreflightDoesNotInvokeProxyWriter(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("proxy", runtime.Long(1), runtime.LongKind, false); err != nil { t.Fatal(err) }
	defer func() { if err := env.Close(); err != nil { t.Errorf("close environment: %v", err) } }()
	cell, err := env.findVariable("proxy")
	if err != nil { t.Fatal(err) }
	writes := 0
	cell.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
		writes++
		cell.value = value.Clone()
		return nil
	}
	reference, err := env.DispatchReference("proxy")
	if err != nil { t.Fatal(err) }
	validator, ok := reference.(runtime.DispatchReferenceWriteValidator)
	if !ok { t.Fatal("Environment reference does not implement value-aware write validation") }
	if err := validator.ValidateDispatchReferenceWrite(runtime.Long(42)); err != nil {
		t.Fatalf("preflight valid proxy value: %v", err)
	}
	if writes != 0 {
		t.Fatalf("proxy writer calls during preflight = %d, want 0", writes)
	}
	if err := reference.Write(runtime.Long(42)); err != nil { t.Fatalf("write proxy value: %v", err) }
	if writes != 1 { t.Fatalf("proxy writer calls after Write = %d, want 1", writes) }
	got, err := env.Get("proxy")
	if err != nil { t.Fatal(err) }
	if value, _ := got.Int64(); value != 42 {
		t.Fatalf("proxy value = %d, want 42", value)
	}
}

func TestBuildExternalDispatchRequestPreservesFunctionReturnType(t *testing.T) {
	member := typelib.Member{Name: "Convert", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "Long"}
	request, err := BuildExternalDispatchRequest(&semantic.BoundExternalMember{Member: member}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if request.ReturnType != "Long" {
		t.Fatalf("dispatch return type = %q, want Long", request.ReturnType)
	}
}
