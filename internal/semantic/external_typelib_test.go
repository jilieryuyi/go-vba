package semantic

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestSemanticScopeImportsTypeLibraryTypesAndMembers(t *testing.T) {
	model, _ := project.New("Consumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{LIB}", Version: "1.0", LCID: "0"},
		Name: "Automation",
		Types: []typelib.Type{
			{Name: "Color", Kind: typelib.KindEnum, Members: []typelib.Member{
				{Name: "Red", Kind: typelib.MemberConstant, Value: int64(1)},
				{Name: "Blue", Kind: typelib.MemberConstant, Value: int64(2)},
			}},
			{Name: "IWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Open", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "Long",
					Parameters: []typelib.Parameter{{Name: "fileName", Type: "String", Optional: true, ByReference: true}}},
			}},
		},
		Constants: []typelib.Member{{Name: "vbAutomationFlag", Kind: typelib.MemberConstant, Value: int64(7)}},
	}
	if err := library.Validate(); err != nil { t.Fatal(err) }
	model.TypeLibraries = []*typelib.Library{library}
	_, err := model.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "selected", Type: &ast.TypeReference{Name: "Color"}}}},
		},
	}, "Main.bas")
	if err != nil { t.Fatal(err) }

	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	if len(analysis.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", analysis.Diagnostics)
	}
	resolved, err := analysis.Scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: "iwidget"})
	if err != nil || resolved.Kind != ExternalLibraryType || resolved.ExternalLibrary != library || resolved.ExternalType == nil || resolved.ExternalType.Name != "IWidget" {
		t.Fatalf("external type = %#v, %v", resolved, err)
	}
	enumMember, err := analysis.Scopes.ResolveEnumMember("Main", "Color", "red")
	if err != nil || enumMember.Kind != ExternalMemberSymbol || enumMember.ExternalMember == nil || enumMember.ExternalMember.Value != int64(1) {
		t.Fatalf("external enum member = %#v, %v", enumMember, err)
	}
	method, err := analysis.Scopes.ResolveExternalMember("Main", "IWidget", "OPEN")
	if err != nil || method.ExternalMember == nil || method.ExternalMember.ReturnType != "Long" || len(method.ExternalMember.Parameters) != 1 {
		t.Fatalf("external method = %#v, %v", method, err)
	}
	constant, ok := analysis.Scopes.ResolveExternalConstant("Main", "VBAUTOMATIONFLAG")
	if !ok || constant.ExternalMember.Value != int64(7) {
		t.Fatalf("external library constant = %#v, %v", constant, ok)
	}
}

func TestSemanticTypeLibraryReferenceOrderAndLocalShadowing(t *testing.T) {
	model, _ := project.New("Consumer")
	first := &typelib.Library{
		Identity: typelib.Identity{GUID: "{FIRST}"}, Name: "First",
		Types: []typelib.Type{{Name: "SharedType", Kind: typelib.KindInterface}},
	}
	second := &typelib.Library{
		Identity: typelib.Identity{GUID: "{SECOND}"}, Name: "Second",
		Types: []typelib.Type{{Name: "sharedtype", Kind: typelib.KindDispatch}},
	}
	model.TypeLibraries = []*typelib.Library{first, second}
	_, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	resolved, err := scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: "SHAREDTYPE"})
	if err != nil || resolved.ExternalLibrary != first || resolved.ExternalType.Kind != typelib.KindInterface {
		t.Fatalf("reference priority = %#v, %v", resolved, err)
	}
}

 
func TestExternalEnumMembersAreIndexedAndEvaluatedAsConstants(t *testing.T) {
	model, _ := project.New("Consumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{ENUM-EVAL}", Version: "1.0", LCID: "0"},
		Name: "EnumAutomation",
		Types: []typelib.Type{{
			Name: "WidgetMode", Kind: typelib.KindEnum,
			Members: []typelib.Member{
				{Name: "WidgetFast", Kind: typelib.MemberConstant, Value: int32(3)},
				{Name: "WidgetSafe", Kind: typelib.MemberConstant, Value: int64(9)},
			},
		}},
	}
	model.TypeLibraries = []*typelib.Library{library}
	_, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	moduleScope, _ := scopes.ModuleScope("Main")

	unqualified, ok := moduleScope.Lookup("widgetfast")
	if !ok || unqualified.Kind != ExternalMemberSymbol || unqualified.ContainerName != "WidgetMode" {
		t.Fatalf("unqualified enum member = %#v, %v", unqualified, ok)
	}
	value, err := EvaluateConstantExpression(&ast.IdentifierExpression{Name: "WidgetFast"}, moduleScope)
	if err != nil || value.Kind != ConstantInteger || value.Int != 3 {
		t.Fatalf("unqualified enum constant = %#v, %v", value, err)
	}

	qualified := &ast.MemberExpression{
		Receiver: &ast.IdentifierExpression{Name: "WidgetMode"},
		Name: "WidgetSafe",
	}
	value, err = EvaluateConstantExpression(qualified, moduleScope)
	if err != nil || value.Kind != ConstantInteger || value.Int != 9 {
		t.Fatalf("qualified enum constant = %#v, %v", value, err)
	}
	if !isConstantDefaultExpressionWithReferences(qualified, moduleScope, make(map[*Symbol]bool), nil) {
		t.Fatal("qualified external enum member should be a valid constant default")
	}
	value, err = evaluateConstantExpressionWithReferences(qualified, moduleScope, nil)
	if err != nil || value.Kind != ConstantInteger || value.Int != 9 {
		t.Fatalf("qualified enum default constant = %#v, %v", value, err)
	}
}

func TestExternalEnumConstantRejectsUnsupportedPayload(t *testing.T) {
	if _, err := externalConstantValue(struct{ Value int }{Value: 1}); err == nil {
		t.Fatal("unsupported external constant payload must not be guessed")
	}
}


func TestResolveExternalPropertyAccessorsByInvokeKind(t *testing.T) {
	model, _ := project.New("Consumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{PROPERTY-ACCESSORS}", Version: "1.0", LCID: "0"},
		Name: "PropertyAutomation",
		Types: []typelib.Type{{
			Name: "IWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{
				{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Long", DISPID: 7, HasDISPID: true},
				{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, DISPID: 7, HasDISPID: true,
					Parameters: []typelib.Parameter{{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn}}},
				{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef, DISPID: 7, HasDISPID: true,
					Parameters: []typelib.Parameter{{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn}}},
			},
		}},
	}
	if err := library.Validate(); err != nil {
		t.Fatal(err)
	}
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}

	all, err := scopes.ResolveExternalMembers("Main", "iwidget", "VALUE")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("got %d property accessors, want 3", len(all))
	}
	for _, tc := range []struct {
		kind typelib.InvokeKind
		want string
	}{
		{typelib.InvokePropertyGet, "Long"},
		{typelib.InvokePropertyPut, "Long"},
		{typelib.InvokePropertyPutRef, "Object"},
	} {
		got, err := scopes.ResolveExternalMemberForInvokeKind("Main", "IWidget", "value", tc.kind)
		if err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if got.ExternalMember.InvokeKind != tc.kind {
			t.Fatalf("%s resolved as %s", tc.kind, got.ExternalMember.InvokeKind)
		}
		if tc.kind != typelib.InvokePropertyGet && got.ExternalMember.Parameters[0].Type != tc.want {
			t.Fatalf("%s value parameter type = %s, want %s", tc.kind, got.ExternalMember.Parameters[0].Type, tc.want)
		}
	}
	if _, err := scopes.ResolveExternalMember("Main", "IWidget", "Value"); err == nil {
		t.Fatal("unqualified lookup must reject a property with multiple invocation forms")
	}
	if _, err := scopes.ResolveExternalMemberForInvokeKind("Main", "IWidget", "Value", typelib.InvokeMethod); err == nil {
		t.Fatal("lookup must not substitute a property accessor for a method")
	}
}


func TestResolveExternalDefaultMemberUsesCoClassDefaultInterface(t *testing.T) {
	model, _ := project.New("Consumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-INTERFACE}", Version: "1.0", LCID: "0"},
		Name: "DefaultInterfaceAutomation",
		Types: []typelib.Type{
			{
				Name: "ICollection", Kind: typelib.KindDispatch,
				Members: []typelib.Member{
					{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, DefaultMember: true, DISPID: 0, HasDISPID: true, ReturnType: "Variant",
						Parameters: []typelib.Parameter{{Name: "index", Type: "Long"}}},
					{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, DefaultMember: true, DISPID: 0, HasDISPID: true,
						Parameters: []typelib.Parameter{{Name: "index", Type: "Long"}, {Name: "rhs", Type: "Variant"}}},
				},
			},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	if err := library.Validate(); err != nil {
		t.Fatal(err)
	}
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind typelib.InvokeKind
		want string
	}{
		{typelib.InvokePropertyGet, "Item"},
		{typelib.InvokePropertyPut, "Item"},
	} {
		got, err := scopes.ResolveExternalDefaultMember("Main", "Collection", tc.kind)
		if err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if got.ExternalType.Name != "ICollection" || got.ExternalMember.Name != tc.want || got.ExternalMember.InvokeKind != tc.kind {
			t.Fatalf("resolved default accessor = %#v", got)
		}
	}
	if _, err := scopes.ResolveExternalDefaultMember("Main", "Collection", typelib.InvokeMethod); err == nil {
		t.Fatal("must not substitute a property accessor for a method default")
	}
}


func TestResolveExternalDefaultMemberUsesQualifiedCrossLibraryInterface(t *testing.T) {
	model, _ := project.New("Consumer")
	interfaceLibraryID := typelib.Identity{GUID: "{DEFAULT-IFACE-LIB}", Version: "2.0", LCID: "0"}
	classLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-CLASS-LIB}", Version: "1.0", LCID: "0"},
		Name: "ClassLibrary",
		References: []typelib.Identity{interfaceLibraryID},
		Types: []typelib.Type{
			{
				Name: "WidgetClass", Kind: typelib.KindCoClass,
				DefaultInterface: "ICollection",
				DefaultInterfaceRef: &typelib.TypeReference{Name: "ICollection", Library: &interfaceLibraryID},
			},
			// A same-named local interface must not shadow the explicitly
			// qualified interface from the referenced library.
			{
				Name: "ICollection", Kind: typelib.KindDispatch,
				Members: []typelib.Member{{
					Name: "LocalItem", Kind: typelib.MemberProperty,
					InvokeKind: typelib.InvokePropertyGet, DefaultMember: true,
				}},
			},
		},
	}
	interfaceLibrary := &typelib.Library{
		Identity: interfaceLibraryID,
		Name: "InterfaceLibrary",
		Types: []typelib.Type{{
			Name: "ICollection", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Item", Kind: typelib.MemberProperty,
				InvokeKind: typelib.InvokePropertyGet, DefaultMember: true,
				DISPID: 0, HasDISPID: true, ReturnType: "Variant",
			}},
		}},
	}
	if err := classLibrary.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := interfaceLibrary.Validate(); err != nil {
		t.Fatal(err)
	}
	model.TypeLibraries = []*typelib.Library{classLibrary, interfaceLibrary}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	got, err := scopes.ResolveExternalDefaultMember("Main", "WidgetClass", typelib.InvokePropertyGet)
	if err != nil {
		t.Fatalf("resolve cross-library default member: %v", err)
	}
	if got.ExternalType == nil || got.ExternalType.Name != "ICollection" ||
		got.ExternalLibrary == nil || got.ExternalLibrary.Identity.Key() != interfaceLibraryID.Key() ||
		got.ExternalMember == nil || got.ExternalMember.Name != "Item" {
		t.Fatalf("resolved default member = %#v, want ICollection.Item from referenced library", got)
	}
}


func TestResolveExternalDefaultMemberUsesImplementedInterfaceDefaultFlag(t *testing.T) {
	model, _ := project.New("DefaultFlagConsumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-FLAG-ONLY}", Version: "1.0", LCID: "0"},
		Name: "DefaultFlagOnly",
		Types: []typelib.Type{
			{
				Name: "ICollection", Kind: typelib.KindDispatch,
				Members: []typelib.Member{{
					Name: "Item", Kind: typelib.MemberProperty,
					InvokeKind: typelib.InvokePropertyGet, DefaultMember: true,
					DISPID: 0, HasDISPID: true, ReturnType: "Variant",
				}},
			},
			{
				Name: "WidgetClass", Kind: typelib.KindCoClass,
				// Deliberately leave DefaultInterface and DefaultInterfaceRef
				// unset: IMPLTYPEFLAG_FDEFAULT is the only source of truth.
				ImplementedInterfaces: []typelib.ImplementedInterface{{
					Reference: typelib.TypeReference{Name: "ICollection"},
					Default: true,
				}},
			},
		},
	}
	if err := library.Validate(); err != nil {
		t.Fatal(err)
	}
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	got, err := scopes.ResolveExternalDefaultMember("Main", "WidgetClass", typelib.InvokePropertyGet)
	if err != nil {
		t.Fatalf("resolve default member from implemented-interface flags: %v", err)
	}
	if got.ExternalType == nil || got.ExternalType.Name != "ICollection" ||
		got.ExternalMember == nil || got.ExternalMember.Name != "Item" {
		t.Fatalf("resolved default member = %#v, want ICollection.Item", got)
	}
}


func TestResolveExternalDefaultMemberFollowsInterfaceInheritance(t *testing.T) {
	model, _ := project.New("InheritedDefaultConsumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INHERITED-DEFAULT}", Version: "1.0", LCID: "0"},
		Name: "InheritedDefault",
		Types: []typelib.Type{
			{
				Name: "IBaseCollection", Kind: typelib.KindDispatch,
				Members: []typelib.Member{{
					Name: "BaseItem", Kind: typelib.MemberProperty,
					InvokeKind: typelib.InvokePropertyGet, DefaultMember: true,
					DISPID: 0, HasDISPID: true, ReturnType: "Variant",
				}},
			},
			{
				Name: "ICollection", Kind: typelib.KindDispatch,
				ImplementedInterfaces: []typelib.ImplementedInterface{{
					Reference: typelib.TypeReference{Name: "IBaseCollection"},
				}},
			},
			{
				Name: "Collection", Kind: typelib.KindCoClass,
				DefaultInterface: "ICollection",
			},
		},
	}
	if err := library.Validate(); err != nil {
		t.Fatal(err)
	}
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	got, err := scopes.ResolveExternalDefaultMember("Main", "Collection", typelib.InvokePropertyGet)
	if err != nil {
		t.Fatalf("resolve inherited default member: %v", err)
	}
	if got.ExternalType == nil || got.ExternalType.Name != "IBaseCollection" ||
		got.ExternalMember == nil || got.ExternalMember.Name != "BaseItem" {
		t.Fatalf("resolved member = %#v, want IBaseCollection.BaseItem", got)
	}
}

func TestResolveExternalDefaultMemberPrefersDerivedInterfaceDeclaration(t *testing.T) {
	model, _ := project.New("DerivedDefaultConsumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DERIVED-DEFAULT}", Version: "1.0", LCID: "0"},
		Name: "DerivedDefault",
		Types: []typelib.Type{
			{
				Name: "IBaseCollection", Kind: typelib.KindDispatch,
				Members: []typelib.Member{{
					Name: "BaseItem", Kind: typelib.MemberProperty,
					InvokeKind: typelib.InvokePropertyGet, DefaultMember: true,
					DISPID: 0, HasDISPID: true, ReturnType: "Variant",
				}},
			},
			{
				Name: "ICollection", Kind: typelib.KindDispatch,
				ImplementedInterfaces: []typelib.ImplementedInterface{{
					Reference: typelib.TypeReference{Name: "IBaseCollection"},
				}},
				Members: []typelib.Member{{
					Name: "DerivedItem", Kind: typelib.MemberProperty,
					InvokeKind: typelib.InvokePropertyGet, DefaultMember: true,
					DISPID: 0, HasDISPID: true, ReturnType: "Variant",
				}},
			},
			{
				Name: "Collection", Kind: typelib.KindCoClass,
				DefaultInterface: "ICollection",
			},
		},
	}
	if err := library.Validate(); err != nil {
		t.Fatal(err)
	}
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	got, err := scopes.ResolveExternalDefaultMember("Main", "Collection", typelib.InvokePropertyGet)
	if err != nil {
		t.Fatalf("resolve derived default member: %v", err)
	}
	if got.ExternalType == nil || got.ExternalType.Name != "ICollection" ||
		got.ExternalMember == nil || got.ExternalMember.Name != "DerivedItem" {
		t.Fatalf("resolved member = %#v, want ICollection.DerivedItem", got)
	}
}


func TestResolveExternalDefaultMemberDoesNotMixInheritedPropertyAccessors(t *testing.T) {
	model, _ := project.New("DefaultAccessorCoherence")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-ACCESSOR-COHERENCE}", Version: "1.0", LCID: "0"},
		Name: "DefaultAccessorCoherence",
		Types: []typelib.Type{
			{
				Name: "IBase", Kind: typelib.KindDispatch,
				Members: []typelib.Member{
					{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, DefaultMember: true, DISPID: 0, HasDISPID: true},
					{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, DefaultMember: true, DISPID: 0, HasDISPID: true, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Variant"}}},
				},
			},
			{
				Name: "IDerived", Kind: typelib.KindDispatch,
				ImplementedInterfaces: []typelib.ImplementedInterface{{Reference: typelib.TypeReference{Name: "IBase"}}},
				// The derived interface replaces the default member family but
				// only exposes its getter. Its setter must not be borrowed from IBase.
				Members: []typelib.Member{{
					Name: "CurrentItem", Kind: typelib.MemberProperty,
					InvokeKind: typelib.InvokePropertyGet, DefaultMember: true,
					DISPID: 0, HasDISPID: true,
				}},
			},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "IDerived"},
		},
	}
	if err := library.Validate(); err != nil {
		t.Fatal(err)
	}
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scopes.ResolveExternalDefaultMember("Main", "Collection", typelib.InvokePropertyGet); err != nil {
		t.Fatalf("derived default getter should resolve: %v", err)
	}
	if _, err := scopes.ResolveExternalDefaultMember("Main", "Collection", typelib.InvokePropertyPut); err == nil {
		t.Fatal("must not combine a derived default getter with an inherited base setter")
	}
}


func TestResolveExternalMemberFindsInheritedInterfaceMember(t *testing.T) {
	model, _ := project.New("InheritedMemberConsumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INHERITED-MEMBER}", Version: "1.0", LCID: "0"},
		Name: "InheritedMember",
		Types: []typelib.Type{
			{Name: "IBaseCollection", Kind: typelib.KindDispatch, Members: []typelib.Member{{
				Name: "Count", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet,
				DISPID: 5, HasDISPID: true, ReturnType: "Long",
			}}},
			{Name: "ICollection", Kind: typelib.KindDispatch, ImplementedInterfaces: []typelib.ImplementedInterface{{
				Reference: typelib.TypeReference{Name: "IBaseCollection"},
			}}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	if err := library.Validate(); err != nil { t.Fatal(err) }
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	got, err := scopes.ResolveExternalMemberForInvokeKind("Main", "Collection", "Count", typelib.InvokePropertyGet)
	if err != nil { t.Fatalf("resolve inherited Count: %v", err) }
	if got.ExternalType.Name != "IBaseCollection" || got.ExternalMember.Name != "Count" ||
		got.ExternalMember.DISPID != 5 {
		t.Fatalf("resolved inherited member = %#v, want IBaseCollection.Count DISPID 5", got)
	}
}

func TestResolveExternalMemberPrefersDerivedRedeclaration(t *testing.T) {
	model, _ := project.New("DerivedMemberConsumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DERIVED-MEMBER}", Version: "1.0", LCID: "0"},
		Name: "DerivedMember",
		Types: []typelib.Type{
			{Name: "IBase", Kind: typelib.KindDispatch, Members: []typelib.Member{{
				Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				DISPID: 1, HasDISPID: true,
			}}},
			{Name: "IDerived", Kind: typelib.KindDispatch,
				ImplementedInterfaces: []typelib.ImplementedInterface{{Reference: typelib.TypeReference{Name: "IBase"}}},
				Members: []typelib.Member{{
					Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
					DISPID: 9, HasDISPID: true,
				}},
			},
			{Name: "Widget", Kind: typelib.KindCoClass, DefaultInterface: "IDerived"},
		},
	}
	if err := library.Validate(); err != nil { t.Fatal(err) }
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	got, err := scopes.ResolveExternalMemberForInvokeKind("Main", "Widget", "Run", typelib.InvokeMethod)
	if err != nil { t.Fatalf("resolve derived Run: %v", err) }
	if got.ExternalType.Name != "IDerived" || got.ExternalMember.DISPID != 9 {
		t.Fatalf("resolved member = %#v, want IDerived.Run DISPID 9", got)
	}
}

func TestResolveExternalMemberDoesNotMixInheritedAccessors(t *testing.T) {
	model, _ := project.New("InheritedAccessorConsumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INHERITED-ACCESSOR}", Version: "1.0", LCID: "0"},
		Name: "InheritedAccessor",
		Types: []typelib.Type{
			{Name: "IBase", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, DISPID: 0, HasDISPID: true},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, DISPID: 0, HasDISPID: true, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Variant"}}},
			}},
			{Name: "IDerived", Kind: typelib.KindDispatch,
				ImplementedInterfaces: []typelib.ImplementedInterface{{Reference: typelib.TypeReference{Name: "IBase"}}},
				Members: []typelib.Member{{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, DISPID: 0, HasDISPID: true}},
			},
			{Name: "Widget", Kind: typelib.KindCoClass, DefaultInterface: "IDerived"},
		},
	}
	if err := library.Validate(); err != nil { t.Fatal(err) }
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	if _, err := scopes.ResolveExternalMemberForInvokeKind("Main", "Widget", "Item", typelib.InvokePropertyGet); err != nil {
		t.Fatalf("derived getter should resolve: %v", err)
	}
	if _, err := scopes.ResolveExternalMemberForInvokeKind("Main", "Widget", "Item", typelib.InvokePropertyPut); err == nil {
		t.Fatal("must not borrow Property Put from base interface after derived redeclaration")
	}
}


func TestResolveExternalMemberByDISPIDFindsInheritedDeclaration(t *testing.T) {
	model, _ := project.New("DISPIDConsumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DISPID-INHERITED}", Version: "1.0", LCID: "0"},
		Name: "DISPIDAutomation",
		Types: []typelib.Type{
			{Name: "IBase", Kind: typelib.KindDispatch, Members: []typelib.Member{{
				Name: "Count", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet,
				DISPID: 17, HasDISPID: true, ReturnType: "Long",
			}}},
			{Name: "IDerived", Kind: typelib.KindDispatch, ImplementedInterfaces: []typelib.ImplementedInterface{{
				Reference: typelib.TypeReference{Name: "IBase"},
			}}},
			{Name: "Widget", Kind: typelib.KindCoClass, DefaultInterface: "IDerived"},
		},
	}
	if err := library.Validate(); err != nil { t.Fatal(err) }
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }

	got, err := scopes.ResolveExternalMemberByDISPID("Main", "Widget", 17, typelib.InvokePropertyGet)
	if err != nil { t.Fatalf("resolve inherited DISPID: %v", err) }
	if got.ExternalType.Name != "IBase" || got.ExternalMember.Name != "Count" {
		t.Fatalf("resolved declaration = %s.%s, want IBase.Count", got.ExternalType.Name, got.ExternalMember.Name)
	}
}

func TestResolveExternalMemberByDISPIDRejectsDuplicateAcrossInheritance(t *testing.T) {
	model, _ := project.New("DISPIDAmbiguityConsumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DISPID-AMBIGUOUS}", Version: "1.0", LCID: "0"},
		Name: "DISPIDAmbiguous",
		Types: []typelib.Type{
			{Name: "IBase", Kind: typelib.KindDispatch, Members: []typelib.Member{{
				Name: "BaseRun", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				DISPID: 23, HasDISPID: true,
			}}},
			{Name: "IDerived", Kind: typelib.KindDispatch,
				ImplementedInterfaces: []typelib.ImplementedInterface{{Reference: typelib.TypeReference{Name: "IBase"}}},
				Members: []typelib.Member{{
					Name: "DerivedRun", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
					DISPID: 23, HasDISPID: true,
				}},
			},
			{Name: "Widget", Kind: typelib.KindCoClass, DefaultInterface: "IDerived"},
		},
	}
	if err := library.Validate(); err != nil { t.Fatal(err) }
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }

	if _, err := scopes.ResolveExternalMemberByDISPID("Main", "Widget", 23, typelib.InvokeMethod); err == nil {
		t.Fatal("same DISPID declared on base and derived interfaces must be ambiguous")
	}
}

func TestResolveExternalMemberByQueryCombinesNameDISPIDAndInvokeKind(t *testing.T) {
	model, _ := project.New("DISPIDQueryConsumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DISPID-QUERY}", Version: "1.0", LCID: "0"},
		Name: "DISPIDQuery",
		Types: []typelib.Type{{
			Name: "IWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{
				{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, DISPID: 31, HasDISPID: true},
				{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, DISPID: 31, HasDISPID: true,
					Parameters: []typelib.Parameter{{Name: "rhs", Type: "Variant"}}},
				{Name: "Other", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, DISPID: 31, HasDISPID: true},
			},
		}},
	}
	if err := library.Validate(); err != nil { t.Fatal(err) }
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }

	dispid := int32(31)
	got, err := scopes.ResolveExternalMemberByQuery("Main", "IWidget", typelib.InterfaceMemberQuery{
		Name: "value", DISPID: &dispid, InvokeKind: typelib.InvokePropertyPut,
	})
	if err != nil { t.Fatalf("resolve combined query: %v", err) }
	if got.ExternalMember.Name != "Value" || got.ExternalMember.InvokeKind != typelib.InvokePropertyPut {
		t.Fatalf("combined query returned %#v", got.ExternalMember)
	}
	if _, err := scopes.ResolveExternalMemberByQuery("Main", "IWidget", typelib.InterfaceMemberQuery{
		Name: "Value", DISPID: &dispid,
	}); err == nil {
		t.Fatal("name + DISPID without invocation kind should remain ambiguous across accessors/method")
	}
}


func TestResolveExternalMemberByDISPIDHandlesReservedAndMissingIDs(t *testing.T) {
	model, _ := project.New("ReservedDISPIDConsumer")
	members := make([]typelib.Member, 0, 6)
	for index, dispid := range []int32{-1, -2, -3, -4, 0} {
		members = append(members, typelib.Member{
			Name: "Reserved" + string(rune('A'+index)),
			Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			DISPID: dispid, HasDISPID: true,
		})
	}
	// A zero-valued field without HasDISPID is not a real DISPID declaration.
	members = append(members, typelib.Member{
		Name: "Unassigned", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		DISPID: 99, HasDISPID: false,
	})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DISPID-RESERVED}", Version: "1.0", LCID: "0"},
		Name: "ReservedDISPID",
		Types: []typelib.Type{{Name: "IWidget", Kind: typelib.KindDispatch, Members: members}},
	}
	if err := library.Validate(); err != nil {
		t.Fatal(err)
	}
	model.TypeLibraries = []*typelib.Library{library}
	if _, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, dispid := range []int32{-1, -2, -3, -4, 0} {
		got, err := scopes.ResolveExternalMemberByDISPID("Main", "IWidget", dispid, typelib.InvokeMethod)
		if err != nil {
			t.Fatalf("resolve reserved DISPID %d: %v", dispid, err)
		}
		if !got.ExternalMember.HasDISPID || got.ExternalMember.DISPID != dispid {
			t.Fatalf("resolved member for DISPID %d = %#v", dispid, got.ExternalMember)
		}
	}
	if _, err := scopes.ResolveExternalMemberByDISPID("Main", "IWidget", 99, typelib.InvokeMethod); err == nil ||
		!strings.Contains(err.Error(), "DISPID=99") {
		t.Fatalf("missing DISPID diagnostic = %v, want selector DISPID=99", err)
	}
}
