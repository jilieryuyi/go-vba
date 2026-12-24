package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// These fixtures model the Automation signatures exposed by Office-style
// dual interfaces. They stay host-neutral: no Windows COM activation is needed
// to verify the metadata projected to an adapter.

func TestOfficeDispatchFixtureProjectsLCIDAndRetvalSlots(t *testing.T) {
	lcid := typelib.Parameter{
		Name: "LocaleID", Type: "Long", Direction: typelib.DirectionIn,
		IsLCID: true, ParamFlags: typelib.ParamFlagIn | typelib.ParamFlagLCID,
		HasParamFlags: true,
	}
	retval := typelib.Parameter{
		Name: "Document", Type: "IDispatch", Direction: typelib.DirectionOut,
		IsRetval: true, ParamFlags: typelib.ParamFlagOut | typelib.ParamFlagRetval,
		HasParamFlags: true,
	}
	fileName := typelib.Parameter{Name: "FileName", Type: "BSTR", Direction: typelib.DirectionIn}
	member := typelib.Member{
		Name: "OpenDocument", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		DISPID: 0x100, HasDISPID: true, ReturnType: "IDispatch",
		Parameters: []typelib.Parameter{fileName, lcid, retval},
	}
	bound := &semantic.BoundExternalMember{
		LibraryIdentity: "{OFFICE-FIXTURE}|1.0|0", LibraryName: "OfficeFixture",
		TypeName: "Documents", Member: member,
	}

	request, err := BuildExternalDispatchRequest(bound, []semantic.BoundExternalArgument{
		{Parameter: fileName, Value: runtime.String("report.docx")},
		{Parameter: lcid, Missing: true},
		{Parameter: retval, Missing: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if request.DISPID != 0x100 || !request.HasDISPID || request.ReturnType != "IDispatch" {
		t.Fatalf("method metadata = %#v", request)
	}
	if got := request.Arguments[0].Value; got.Kind() != runtime.StringKind {
		t.Fatalf("FileName kind = %v, want String", got.Kind())
	}
	lcidArg := request.Arguments[1]
	if !lcidArg.IsLCID || !lcidArg.Missing || lcidArg.Value.Kind() != runtime.MissingKind ||
		!lcidArg.HasParamFlags || lcidArg.ParamFlags != typelib.ParamFlagIn|typelib.ParamFlagLCID {
		t.Fatalf("LCID projection = %#v", lcidArg)
	}
	retvalArg := request.Arguments[2]
	if !retvalArg.IsRetval || !retvalArg.Missing || retvalArg.Value.Kind() != runtime.MissingKind ||
		!retvalArg.HasParamFlags || retvalArg.ParamFlags != typelib.ParamFlagOut|typelib.ParamFlagRetval {
		t.Fatalf("retval projection = %#v", retvalArg)
	}
}

func TestOfficeDispatchFixtureKeepsPropertyPutAndPutRefDistinct(t *testing.T) {
	value := typelib.Parameter{Name: "Value", Type: "Variant", Direction: typelib.DirectionIn}
	for _, tc := range []struct {
		name string
		kind typelib.InvokeKind
		want runtime.DispatchInvokeKind
		value runtime.Variant
	}{
		{name: "scalar property put", kind: typelib.InvokePropertyPut, want: runtime.DispatchInvokePropertyPut, value: runtime.String("plain text")},
		{name: "object property put ref", kind: typelib.InvokePropertyPutRef, want: runtime.DispatchInvokePropertyPutRef, value: runtime.String("object-token")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			member := typelib.Member{
				Name: "Content", Kind: typelib.MemberProperty, InvokeKind: tc.kind,
				DISPID: 0x20, HasDISPID: true, Parameters: []typelib.Parameter{value},
			}
			request, err := BuildExternalDispatchRequest(
				&semantic.BoundExternalMember{LibraryName: "OfficeFixture", TypeName: "Range", Member: member},
				[]semantic.BoundExternalArgument{{Parameter: value, Value: tc.value}},
			)
			if err != nil {
				t.Fatal(err)
			}
			if request.InvokeKind != tc.want {
				t.Fatalf("invoke kind = %q, want %q", request.InvokeKind, tc.want)
			}
			if got := request.Arguments[0].Value; got.Kind() != tc.value.Kind() {
				t.Fatalf("property value kind = %v, want %v", got.Kind(), tc.value.Kind())
			}
		})
	}
}

func TestOfficeDispatchFixtureRejectsInconsistentLCIDAndRetvalFlags(t *testing.T) {
	cases := []struct {
		name string
		parameter typelib.Parameter
	}{
		{
			name: "LCID flag without normalized LCID",
			parameter: typelib.Parameter{
				Name: "LocaleID", Type: "Long", Direction: typelib.DirectionIn,
				ParamFlags: typelib.ParamFlagIn | typelib.ParamFlagLCID, HasParamFlags: true,
			},
		},
		{
			name: "retval flag without normalized retval",
			parameter: typelib.Parameter{
				Name: "Result", Type: "Variant", Direction: typelib.DirectionOut,
				ParamFlags: typelib.ParamFlagOut | typelib.ParamFlagRetval, HasParamFlags: true,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			member := typelib.Member{
				Name: "Invoke", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{tc.parameter},
			}
			_, err := BuildExternalDispatchRequest(
				&semantic.BoundExternalMember{Member: member},
				[]semantic.BoundExternalArgument{{Parameter: tc.parameter, Missing: true}},
			)
			if err == nil {
				t.Fatal("expected normalized metadata / raw PARAMFLAGS mismatch")
			}
		})
	}
}


func TestOfficeDispatchFixtureFlowsFromImportedTypeLibraryToRuntimeRequest(t *testing.T) {
	descriptor := typelib.LibraryDescriptor{
		Identity: typelib.Identity{GUID: "{OFFICE-FIXTURE}", Version: "1.0", LCID: "0"},
		Name: "OfficeFixture",
		Types: []typelib.TypeDescriptor{{
			Name: "Documents", Kind: typelib.KindDispatch,
			Members: []typelib.FunctionDescriptor{{
				Name: "OpenDocument", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				DISPID: 0x100, HasDISPID: true, ReturnType: "IDispatch",
				Parameters: []typelib.ParameterDescriptor{
					{Name: "FileName", Type: "BSTR", Direction: typelib.DirectionIn},
					{Name: "LocaleID", Type: "Long", Direction: typelib.DirectionIn,
						ParamFlags: typelib.ParamFlagIn | typelib.ParamFlagLCID, HasParamFlags: true},
					{Name: "Document", Type: "IDispatch", Direction: typelib.DirectionOut, ByReference: true,
						ParamFlags: typelib.ParamFlagOut | typelib.ParamFlagRetval, HasParamFlags: true},
				},
			}},
		}},
	}
	library, err := typelib.ImportLibrary(descriptor)
	if err != nil {
		t.Fatalf("import Office-style Type Library descriptor: %v", err)
	}
	if len(library.Types) != 1 || len(library.Types[0].Members) != 1 {
		t.Fatalf("unexpected imported Type Library shape: %#v", library.Types)
	}
	member := library.Types[0].Members[0]
	bound := &semantic.BoundExternalMember{
		LibraryIdentity: library.Identity.Key(), LibraryName: library.Name,
		TypeName: library.Types[0].Name, Member: member,
	}
	slots := []semantic.BoundExternalArgument{
		{Parameter: member.Parameters[0], Value: runtime.String("report.docx")},
		{Parameter: member.Parameters[1], Missing: true},
		{Parameter: member.Parameters[2], Missing: true},
	}
	request, err := BuildExternalDispatchRequest(bound, slots)
	if err != nil {
		t.Fatalf("build runtime request from imported metadata: %v", err)
	}
	if request.LibraryIdentity != library.Identity.Key() || request.TypeName != "Documents" ||
		request.MemberName != "OpenDocument" || request.DISPID != 0x100 {
		t.Fatalf("imported member identity was not preserved: %#v", request)
	}
	if !request.Arguments[1].IsLCID || !request.Arguments[1].Missing ||
		!request.Arguments[2].IsRetval || !request.Arguments[2].Missing {
		t.Fatalf("imported LCID/retval metadata was not projected: %#v", request.Arguments)
	}
}

// Indexed object-property assignment must preserve typelib declaration order
// across an omitted Optional index and the final DISPID_PROPERTYPUT value.
func TestOfficeDispatchFixtureImportsIndexedPropertyPutRefWithOptionalMiddleIndex(t *testing.T) {
	descriptor := typelib.LibraryDescriptor{
		Identity: typelib.Identity{GUID: "{OFFICE-INDEXED-FIXTURE}", Version: "1.0", LCID: "0"},
		Name: "OfficeIndexedFixture",
		Types: []typelib.TypeDescriptor{{
			Name: "Range", Kind: typelib.KindDispatch,
			Members: []typelib.FunctionDescriptor{{
				Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
				DISPID: 0x2A, HasDISPID: true,
				Parameters: []typelib.ParameterDescriptor{
					{Name: "Row", Type: "Long", Direction: typelib.DirectionIn},
					{Name: "Layer", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int64(17)},
					{Name: "Column", Type: "Long", Direction: typelib.DirectionIn},
					{Name: "Value", Type: "IDispatch", Direction: typelib.DirectionIn},
				},
			}},
		}},
	}
	library, err := typelib.ImportLibrary(descriptor)
	if err != nil { t.Fatalf("import indexed Office typelib fixture: %v", err) }
	member := library.Types[0].Members[0]
	bound := &semantic.BoundExternalMember{
		LibraryIdentity: library.Identity.Key(), LibraryName: library.Name,
		TypeName: library.Types[0].Name, Member: member,
	}
	assigned := runtime.ObjectValue(&testHostObject{})
	request, err := BuildExternalDispatchRequest(bound, []semantic.BoundExternalArgument{
		{Parameter: member.Parameters[0], Value: runtime.Long(3), Named: true},
		{Parameter: member.Parameters[1], Missing: true},
		{Parameter: member.Parameters[2], Value: runtime.Long(8), Named: true},
		{Parameter: member.Parameters[3], Value: assigned},
	})
	if err != nil { t.Fatalf("build imported indexed PropertyPutRef request: %v", err) }
	if request.LibraryIdentity != library.Identity.Key() || request.TypeName != "Range" ||
		request.MemberName != "Item" || request.DISPID != 0x2A || !request.HasDISPID {
		t.Fatalf("imported dispatch identity not preserved: %+v", request)
	}
	if request.InvokeKind != runtime.DispatchInvokePropertyPutRef {
		t.Fatalf("invoke kind = %s, want PropertyPutRef", request.InvokeKind)
	}
	if len(request.Arguments) != 4 { t.Fatalf("argument count = %d, want 4", len(request.Arguments)) }
	for i, name := range []string{"Row", "Layer", "Column", "Value"} {
		if request.Arguments[i].Name != name { t.Errorf("slot %d name = %q, want %q", i, request.Arguments[i].Name, name) }
	}
	middle := request.Arguments[1]
	if !middle.Missing || middle.Value.Kind() != runtime.MissingKind || !middle.Optional || !middle.HasDefault {
		t.Fatalf("imported Optional slot = %+v; want Missing with default metadata", middle)
	}
	if got, valueErr := middle.Default.Int64(); valueErr != nil || got != 17 {
		t.Fatalf("imported Optional default = %v (%v), want 17", middle.Default, valueErr)
	}
	propertyValue := request.Arguments[3]
	if !propertyValue.IsPropertyValue || propertyValue.Missing {
		t.Fatalf("final assignment slot = %+v; want non-Missing property value", propertyValue)
	}
	gotObject, valueErr := propertyValue.Value.Object()
	if valueErr != nil { t.Fatalf("read assigned object: %v", valueErr) }
	wantObject, valueErr := assigned.Object()
	if valueErr != nil { t.Fatalf("read expected object: %v", valueErr) }
	if gotObject != wantObject { t.Fatalf("object identity = %p, want %p", gotObject, wantObject) }
}
