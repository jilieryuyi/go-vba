//go:build windows && amd64

package runtime

import (
	"context"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestParseNativeAutomationEventIID(t *testing.T) {
	iid, err := parseNativeAutomationEventIID("{00112233-4455-6677-8899-AABBCCDDEEFF}")
	if err != nil { t.Fatal(err) }
	if iid.Data1 != 0x00112233 || iid.Data2 != 0x4455 || iid.Data3 != 0x6677 ||
		iid.Data4 != [8]byte{0x88,0x99,0xaa,0xbb,0xcc,0xdd,0xee,0xff} {
		t.Fatalf("parsed IID = %#v", iid)
	}
	if _, err := parseNativeAutomationEventIID("not-a-guid"); err == nil { t.Fatal("expected malformed GUID error") }
}

func TestResolveNativeAutomationEventInterfacesFromTypeLibrary(t *testing.T) {
	identity := typelib.Identity{GUID:"{10000000-0000-0000-0000-000000000001}", Version:"1.0", LCID:"0"}
	library := &typelib.Library{
		Identity: identity, Name:"EventFixture",
		Types: []typelib.Type{
			{Name:"IWidgetEvents", Kind:typelib.KindDispatch, GUID:"{20000000-0000-0000-0000-000000000001}", Members:[]typelib.Member{
				{Name:"BeforeSave", Kind:typelib.MemberMethod, InvokeKind:typelib.InvokeMethod, DISPID:42, HasDISPID:true, Parameters:[]typelib.Parameter{
					{Name:"lcid", Type:"Long", Direction:typelib.DirectionIn, IsLCID:true},
					{Name:"SaveAsUI", Type:"Boolean", Direction:typelib.DirectionIn},
					{Name:"Cancel", Type:"Boolean", Direction:typelib.DirectionInOut, ByReference:true, Optional:true},
					{Name:"Result", Type:"Boolean", Direction:typelib.DirectionOut, IsRetval:true},
				}},
			}},
			{Name:"WidgetClass", Kind:typelib.KindCoClass, ImplementedInterfaces:[]typelib.ImplementedInterface{
				{Reference:typelib.TypeReference{Name:"IWidgetEvents"}, Source:true, Default:true},
			}},
		},
	}
	provider := typelib.NewRegistry()
	if err := provider.Register(library); err != nil { t.Fatal(err) }
	metadata, err := ResolveNativeAutomationEventInterfaces(context.Background(), library, provider, "WidgetClass")
	if err != nil { t.Fatal(err) }
	if len(metadata) != 1 { t.Fatalf("source interface count=%d want 1", len(metadata)) }
	got := metadata[0]
	if got.IID.Data1 != 0x20000000 { t.Fatalf("source IID=%#v", got.IID) }
	if !got.DefaultSource { t.Fatal("default source-interface flag was not preserved") }
	if len(got.Members) != 1 || got.Members[0].Name != "BeforeSave" || got.Members[0].DISPID != 42 {
		t.Fatalf("event members=%+v", got.Members)
	}
	parameters := got.Members[0].Parameters
	if len(parameters) != 2 || parameters[0].DISPID != 0 || parameters[1].DISPID != 1 {
		t.Fatalf("event parameters=%+v", parameters)
	}
	if parameters[1].Direction != "inout" || !parameters[1].Optional {
		t.Fatalf("ByRef/optional metadata not projected: %+v", parameters[1])
	}
}

func TestResolveNativeAutomationEventInterfacesRejectsMissingSource(t *testing.T) {
	identity := typelib.Identity{GUID:"{10000000-0000-0000-0000-000000000002}", Version:"1.0", LCID:"0"}
	library := &typelib.Library{Identity:identity, Name:"NoEvents", Types:[]typelib.Type{{Name:"WidgetClass", Kind:typelib.KindCoClass}}}
	provider := typelib.NewRegistry()
	if err := provider.Register(library); err != nil { t.Fatal(err) }
	if _, err := ResolveNativeAutomationEventInterfaces(context.Background(), library, provider, "WidgetClass"); err == nil {
		t.Fatal("expected CoClass without source interface to fail")
	}
}

func TestNativeAutomationEventDefaultConversionChecksRanges(t *testing.T) {
	if _, err := nativeAutomationEventDefault(int64(1)); err != nil { t.Fatal(err) }
	if _, err := nativeAutomationEventDefault(int64(1 << 40)); err != nil { t.Fatal(err) }
	if _, err := nativeAutomationEventDefault(int(1 << 40)); err == nil { t.Fatal("expected overflowing int default to fail") }
	if _, err := nativeAutomationEventDefault(uint32(^uint32(0))); err == nil { t.Fatal("expected overflowing uint32 default to fail") }
	value, err := nativeAutomationEventDefault(float32(1.25))
	if err != nil { t.Fatal(err) }
	if value.Kind() != SingleKind { t.Fatalf("float32 default kind = %v, want Single", value.Kind()) }
}
