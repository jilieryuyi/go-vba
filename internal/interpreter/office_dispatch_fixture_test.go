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
					{Name: "Document", Type: "IDispatch", Direction: typelib.DirectionOut,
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
