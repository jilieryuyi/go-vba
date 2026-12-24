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
	for _, malformed := range []string{
		"{00112233-4455-6677-8899-AABBCCDDEEFF",
		"00112233-4455-6677-8899-AABBCCDDEEFF}",
		"00112233-4455-6677-8899-AABBCCDDEEF-",
		"001122334455-6677-8899-AABBCCDDEEFF",
		"00112233--4455-6677-8899-AABBCCDDEEFF",
	} {
		if _, err := parseNativeAutomationEventIID(malformed); err == nil {
			t.Errorf("malformed GUID %q was accepted", malformed)
		}
	}
	if _, err := parseNativeAutomationEventIID("00112233445566778899AABBCCDDEEFF"); err != nil {
		t.Fatalf("compact 32-digit GUID rejected: %v", err)
	}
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
					// Raw PARAMFLAGS is a supported direction source when Direction is omitted.
					{Name:"RawOutput", Type:"Long", ParamFlags:typelib.ParamFlagOut, HasParamFlags:true, ByReference:true},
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
	if len(parameters) != 3 || parameters[0].DISPID != 0 || parameters[1].DISPID != 1 || parameters[2].DISPID != 2 {
		t.Fatalf("event parameters=%+v", parameters)
	}
	if parameters[1].Direction != "inout" || !parameters[1].ByReference || !parameters[1].Optional {
		t.Fatalf("ByRef/optional metadata not projected: %+v", parameters[1])
	}
	if parameters[2].Direction != "out" || !parameters[2].ByReference {
		t.Fatalf("raw PARAMFLAGS output direction not projected: %+v", parameters[2])
	}
}

func TestResolveNativeAutomationEventInterfacesResolvesMultipleSourcesAndInheritedMembers(t *testing.T) {
	identity := typelib.Identity{GUID: "{10000000-0000-0000-0000-000000000010}", Version: "1.0", LCID: "0"}
	library := &typelib.Library{
		Identity: identity,
		Name: "MultiSourceEvents",
		Types: []typelib.Type{
			{
				Name: "IBaseEvents",
				Kind: typelib.KindDispatch,
				GUID: "{20000000-0000-0000-0000-000000000010}",
				Members: []typelib.Member{
					{Name: "BaseChanged", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, DISPID: 10, HasDISPID: true},
				},
			},
			{
				Name: "IWidgetEvents",
				Kind: typelib.KindDispatch,
				GUID: "{20000000-0000-0000-0000-000000000011}",
				ImplementedInterfaces: []typelib.ImplementedInterface{
					{Reference: typelib.TypeReference{Name: "IBaseEvents"}},
				},
				Members: []typelib.Member{
					{Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, DISPID: 20, HasDISPID: true, Parameters: []typelib.Parameter{
						{Name: "Value", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int16(5)},
						{Name: "Omitted", Type: "Variant", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: typelib.AutomationValue{Kind: typelib.VariantError, ErrorCode: -2147352572}},
						{Name: "OptionalNoDefault", Type: "Variant", Direction: typelib.DirectionIn, ParamFlags: typelib.ParamFlagIn | typelib.ParamFlagOptional, HasParamFlags: true, Optional: true},
					}},
				},
			},
			{
				Name: "WidgetClass",
				Kind: typelib.KindCoClass,
				ImplementedInterfaces: []typelib.ImplementedInterface{
					{Reference: typelib.TypeReference{Name: "IWidgetEvents"}, Source: true, Default: true},
					{Reference: typelib.TypeReference{Name: "IBaseEvents"}, Source: true},
				},
			},
		},
	}
	provider := typelib.NewRegistry()
	if err := provider.Register(library); err != nil {
		t.Fatalf("register fixture: %v", err)
	}
	metadata, err := ResolveNativeAutomationEventInterfaces(context.Background(), library, provider, "WidgetClass")
	if err != nil {
		t.Fatalf("resolve source interfaces: %v", err)
	}
	if len(metadata) != 2 {
		t.Fatalf("source interface count=%d want 2: %+v", len(metadata), metadata)
	}
	byName := make(map[string]NativeAutomationEventInterfaceMetadata, len(metadata))
	for _, source := range metadata {
		byName[source.Identity.Name] = source
	}
	derived, ok := byName["IWidgetEvents"]
	if !ok {
		t.Fatal("derived source interface missing")
	}
	if !derived.DefaultSource {
		t.Fatal("derived default source flag was not preserved")
	}
	if len(derived.Members) != 2 {
		t.Fatalf("derived source should include own and inherited events, got %+v", derived.Members)
	}
	if derived.Members[0].Name != "Changed" || derived.Members[1].Name != "BaseChanged" {
		t.Fatalf("derived/inherited event order = [%s, %s], want [Changed, BaseChanged]", derived.Members[0].Name, derived.Members[1].Name)
	}
	if len(derived.Members[0].Parameters) != 3 {
		t.Fatalf("Changed parameters = %+v", derived.Members[0].Parameters)
	}
	parameter := derived.Members[0].Parameters[0]
	if parameter.DISPID != 0 || !parameter.Optional || !parameter.HasDefault {
		t.Fatalf("optional/default parameter metadata = %+v", parameter)
	}
	if value, err := parameter.Default.Int64(); err != nil || value != 5 {
		t.Fatalf("parameter default = %v, %v; want 5", parameter.Default, err)
	}
	missing := derived.Members[0].Parameters[1]
	if missing.DISPID != 1 || !missing.Optional || !missing.HasDefault || missing.Default.Kind() != MissingKind {
		t.Fatalf("DISP_E_PARAMNOTFOUND default was not preserved as Missing: %+v", missing)
	}
	optionalWithoutDefault := derived.Members[0].Parameters[2]
	if optionalWithoutDefault.DISPID != 2 || !optionalWithoutDefault.Optional || optionalWithoutDefault.HasDefault {
		t.Fatalf("FOPT without FHASDEFAULT was not preserved distinctly: %+v", optionalWithoutDefault)
	}
	base, ok := byName["IBaseEvents"]
	if !ok {
		t.Fatal("second source interface missing")
	}
	if base.DefaultSource {
		t.Fatal("non-default source interface was marked default")
	}
	if len(base.Members) != 1 || base.Members[0].Name != "BaseChanged" {
		t.Fatalf("base source members = %+v", base.Members)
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

func TestNativeAutomationEventDefaultConvertsMissingAutomationSentinel(t *testing.T) {
	const dispEParamNotFound int32 = -2147352572
	cases := []struct {
		name string
		value typelib.AutomationValue
		want Kind
	}{
		{name: "explicit missing", value: typelib.AutomationValue{Kind: typelib.VariantMissing}, want: MissingKind},
		{name: "COM omitted optional sentinel", value: typelib.AutomationValue{Kind: typelib.VariantError, ErrorCode: dispEParamNotFound}, want: MissingKind},
		{name: "ordinary Automation error", value: typelib.AutomationValue{Kind: typelib.VariantError, ErrorCode: 5}, want: ErrorKind},
		{name: "empty remains empty", value: typelib.AutomationValue{Kind: typelib.VariantEmpty}, want: EmptyKind},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, err := nativeAutomationEventDefault(test.value)
			if err != nil {
				t.Fatalf("convert default: %v", err)
			}
			if got.Kind() != test.want {
				t.Fatalf("default kind = %v, want %v", got.Kind(), test.want)
			}
			if test.want == ErrorKind {
				code, err := got.ErrorCode()
				if err != nil || code != 5 {
					t.Fatalf("CVErr code = %d, %v; want 5", code, err)
				}
			}
		})
	}
}

func TestNativeAutomationEventDefaultAcceptsPointerPayloadAndRejectsByRef(t *testing.T) {
	missing := typelib.AutomationValue{Kind: typelib.VariantMissing}
	got, err := nativeAutomationEventDefault(&missing)
	if err != nil || got.Kind() != MissingKind {
		t.Fatalf("pointer-backed Missing default = %v, %v; want Missing", got.Kind(), err)
	}
	if _, err := nativeAutomationEventDefault((*typelib.AutomationValue)(nil)); err == nil {
		t.Fatal("nil AutomationValue pointer accepted as an explicit default")
	}
	byRef := typelib.AutomationValue{
		Kind: typelib.VariantI4, ByRef: true, ReferenceID: "default-ref",
		Referent: &typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 42},
	}
	if _, err := nativeAutomationEventDefault(byRef); err == nil {
		t.Fatal("VT_BYREF accepted as a TypeLib parameter default")
	}
}

func TestNativeAutomationEventDefaultConvertsExtendedScalarKinds(t *testing.T) {
	inner := typelib.AutomationValue{Kind: typelib.VariantMissing}
	cases := []struct {
		name string
		value typelib.AutomationValue
		want Kind
	}{
		{name: "currency", value: typelib.AutomationValue{Kind: typelib.VariantCurrency, Text: "12.3456"}, want: CurrencyKind},
		{name: "decimal", value: typelib.AutomationValue{Kind: typelib.VariantDecimal, Text: "123.456"}, want: DecimalKind},
		{name: "date", value: typelib.AutomationValue{Kind: typelib.VariantDate, Float64: 2.5}, want: DateKind},
		{name: "nested variant", value: typelib.AutomationValue{Kind: typelib.VariantVariant, Inner: &inner}, want: MissingKind},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, err := nativeAutomationEventDefault(test.value)
			if err != nil {
				t.Fatalf("convert default: %v", err)
			}
			if got.Kind() != test.want {
				t.Fatalf("default kind = %v, want %v", got.Kind(), test.want)
			}
			switch test.want {
			case DecimalKind:
				value, err := got.DecimalValue()
				if err != nil || value.RatString() != "15432/125" {
					t.Fatalf("Decimal value = %v, %v; want 15432/125", value, err)
				}
			case DateKind:
				value, err := got.Time()
				if err != nil || value.Format("2006-01-02 15:04:05") != "1900-01-01 12:00:00" {
					t.Fatalf("Date value = %v, %v; want 1900-01-01 12:00:00", value, err)
				}
			}
		})
	}
	if _, err := nativeAutomationEventDefault(typelib.AutomationValue{Kind: typelib.VariantCurrency, Text: "0.00001"}); err == nil {
		t.Fatal("expected Currency value with more than four fractional digits to fail")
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
