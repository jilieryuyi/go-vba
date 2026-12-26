package interpreter

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestRegisterExternalTypeLibraryRegistersPropertyAccessorFamily(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BATCH-REGISTRATION}", Version: "1.0", LCID: "0"},
		Name: "BatchAutomation",
		Types: []typelib.Type{{
			Name: "IBatchWidget",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{
				{Name: "Caption", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, DISPID: 10, HasDISPID: true},
				{Name: "Caption", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, DISPID: 10, HasDISPID: true, Parameters: []typelib.Parameter{{Name: "rhs", Type: "String"}}},
				{Name: "Caption", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef, DISPID: 10, HasDISPID: true, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Variant"}}},
				{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, DISPID: 11, HasDISPID: true},
			},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("batch registration rejected valid accessor family: %v", err)
	}
	if got := ctx.declaredObjectType(&ast.TypeReference{Name: "IBatchWidget"}); got != "IBatchWidget" {
		t.Fatalf("registered dispatch type resolution = %q, want IBatchWidget", got)
	}
	initial, kind, typed, err := ctx.variableDefault(&ast.TypeReference{Name: "IBatchWidget"})
	if err != nil || typed || kind != runtime.NothingKind || initial.Kind() != runtime.NothingKind {
		t.Fatalf("registered dispatch type default = %v, %v, %v, %v; want untyped Nothing object", initial, kind, typed, err)
	}
	for _, invoke := range []typelib.InvokeKind{typelib.InvokePropertyGet, typelib.InvokePropertyPut, typelib.InvokePropertyPutRef} {
		if ctx.registeredExternalMember(&batchRegistrationHost{}, "Caption", invoke) == nil {
			t.Fatalf("Caption %s accessor was not registered", invoke)
		}
	}
	if ctx.registeredExternalMember(&batchRegistrationHost{}, "Refresh", typelib.InvokeMethod) == nil {
		t.Fatal("Refresh method was not registered")
	}
}

type batchRegistrationHost struct{}
func (*batchRegistrationHost) VBATypeName() string { return "IBatchWidget" }
func (*batchRegistrationHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func TestRegisterExternalTypeLibraryIsAtomicOnInvalidSignature(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BATCH-ATOMIC}", Version: "1.0", LCID: "0"},
		Name: "BatchAtomic",
		Types: []typelib.Type{{
			Name: "IAtomicWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{
				{Name: "Valid", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
				{Name: "Invalid", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokePropertyGet},
			},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err == nil {
		t.Fatal("expected invalid method invocation kind to be rejected")
	}
	if ctx.registeredExternalMember(&batchRegistrationHostForAtomic{}, "Valid", typelib.InvokeMethod) != nil {
		t.Fatal("partial registration occurred before validation completed")
	}
}

type batchRegistrationHostForAtomic struct{}
func (*batchRegistrationHostForAtomic) VBATypeName() string { return "IAtomicWidget" }

func TestRegisterExternalTypeLibraryRejectsExistingCollisionWithoutPartialWrites(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BATCH-COLLISION}", Version: "1.0", LCID: "0"},
		Name: "BatchCollision",
		Types: []typelib.Type{{Name: "ICollisionWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "First", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			{Name: "Second", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
		}}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := &semantic.Symbol{Name: "First", Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: &library.Types[0].Members[0]}
	if err := ctx.RegisterExternalMemberBinding(first); err != nil { t.Fatal(err) }
	if err := ctx.RegisterExternalTypeLibrary(library); err == nil {
		t.Fatal("expected existing member collision")
	}
	if ctx.registeredExternalMember(&batchRegistrationHostForCollision{}, "Second", typelib.InvokeMethod) != nil {
		t.Fatal("batch registration partially committed before detecting collision")
	}
}
type batchRegistrationHostForCollision struct{}
func (*batchRegistrationHostForCollision) VBATypeName() string { return "ICollisionWidget" }

func TestTypeLibraryValidationAllowsDistinctPropertyAccessors(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{ACCESSOR-VALIDATION}", Version: "1.0", LCID: "0"},
		Name: "AccessorValidation",
		Types: []typelib.Type{{Name: "IProperties", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Variant"}}},
		}}},
	}
	if err := library.Validate(); err != nil {
		t.Fatalf("valid property accessor family rejected: %v", err)
	}
}

func TestTypeLibraryValidationRejectsDuplicateSameInvokeKind(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{ACCESSOR-DUPLICATE}", Version: "1.0", LCID: "0"},
		Name: "AccessorDuplicate",
		Types: []typelib.Type{{Name: "IProperties", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
		}}},
	}
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "more than one Property Get") {
		t.Fatalf("expected duplicate Property Get diagnostic, got %v", err)
	}
}

func TestRegisterExternalTypeLibraryPropagatesAcrossProjectReferenceGraph(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{PROJECT-GRAPH-LIBRARY}", Version: "1.0", LCID: "0"},
		Name: "ProjectGraphAutomation",
		Types: []typelib.Type{{Name: "IGraphWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
		}}},
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{})
	target := NewEvaluationContext(semantic.ModuleOptions{})
	if err := caller.RegisterProjectReference("AutomationLib", target); err != nil {
		t.Fatalf("register project reference: %v", err)
	}
	if err := caller.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register type library on project graph: %v", err)
	}
	if caller.registeredExternalMember(&graphRegistrationHost{}, "Refresh", typelib.InvokeMethod) == nil {
		t.Fatal("caller context did not receive external member binding")
	}
	if target.registeredExternalMember(&graphRegistrationHost{}, "Refresh", typelib.InvokeMethod) == nil {
		t.Fatal("referenced project context did not receive external member binding")
	}
}

type graphRegistrationHost struct{}
func (*graphRegistrationHost) VBATypeName() string { return "IGraphWidget" }

func TestRegisterExternalTypeLibraryRejectsFrozenProjectGraph(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{FROZEN-GRAPH-LIBRARY}", Version: "1.0", LCID: "0"},
		Name: "FrozenGraphAutomation",
		Types: []typelib.Type{{Name: "IFrozenWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
		}}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	projectFrame, enterErr := ctx.projectExecution.enter(runtime.ErrorFrame{Module: "Client", Procedure: "Run"}, nil)
	if enterErr != nil {
		t.Fatalf("freeze project execution graph: %v", enterErr)
	}
	defer ctx.projectExecution.leave(projectFrame)
	if err := ctx.RegisterExternalTypeLibrary(library); err == nil {
		t.Fatal("expected type library registration to fail after project graph freeze")
	}
	if ctx.registeredExternalMember(&frozenRegistrationHost{}, "Refresh", typelib.InvokeMethod) != nil {
		t.Fatal("frozen graph received a partial external member registration")
	}
}

type frozenRegistrationHost struct{}
func (*frozenRegistrationHost) VBATypeName() string { return "IFrozenWidget" }

func TestRegisterExternalTypeLibraryIsAtomicAcrossProjectReferenceGraph(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{PROJECT-GRAPH-ATOMIC}", Version: "1.0", LCID: "0"},
		Name: "ProjectGraphAtomic",
		Types: []typelib.Type{{Name: "IAtomicGraphWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "First", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			{Name: "Second", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
		}}},
	}
	caller := NewEvaluationContext(semantic.ModuleOptions{})
	target := NewEvaluationContext(semantic.ModuleOptions{})
	if err := caller.RegisterProjectReference("AutomationLib", target); err != nil {
		t.Fatal(err)
	}
	second := &semantic.Symbol{
		Name: "Second", Kind: semantic.ExternalMemberSymbol,
		ExternalLibrary: library, ExternalType: &library.Types[0],
		ExternalMember: &library.Types[0].Members[1],
	}
	if err := target.RegisterExternalMemberBinding(second); err != nil {
		t.Fatal(err)
	}
	if err := caller.RegisterExternalTypeLibrary(library); err == nil {
		t.Fatal("expected collision in referenced context")
	}
	if caller.registeredExternalMember(&atomicGraphRegistrationHost{}, "First", typelib.InvokeMethod) != nil {
		t.Fatal("caller context was partially mutated before referenced-context collision")
	}
	if target.registeredExternalMember(&atomicGraphRegistrationHost{}, "First", typelib.InvokeMethod) != nil {
		t.Fatal("referenced context was partially mutated before collision")
	}
}

type atomicGraphRegistrationHost struct{}
func (*atomicGraphRegistrationHost) VBATypeName() string { return "IAtomicGraphWidget" }

func TestRegisterProjectTypeLibrariesLoadsResolvedLibrariesFromProjectGraph(t *testing.T) {
	root, err := project.New("RootProject")
	if err != nil { t.Fatal(err) }
	referenced, err := project.New("ReferencedProject")
	if err != nil { t.Fatal(err) }
	rootLibrary := &typelib.Library{Identity: typelib.Identity{GUID: "{ROOT-TYPELIB}", Version: "1.0", LCID: "0"}, Name: "RootLibrary", Types: []typelib.Type{{
		Name: "IRootAutomation", Kind: typelib.KindDispatch, Members: []typelib.Member{{Name: "RootCall", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod}},
	}}}
	referencedLibrary := &typelib.Library{Identity: typelib.Identity{GUID: "{REFERENCED-TYPELIB}", Version: "1.0", LCID: "0"}, Name: "ReferencedLibrary", Types: []typelib.Type{{
		Name: "IReferencedAutomation", Kind: typelib.KindDispatch, Members: []typelib.Member{{Name: "ReferencedCall", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod}},
	}}}
	root.TypeLibraries = []*typelib.Library{rootLibrary, referencedLibrary}
	referenced.TypeLibraries = []*typelib.Library{referencedLibrary}
	if err := root.AddProjectReference("Lib", referenced); err != nil { t.Fatal(err) }
	if err := referenced.AddProjectReference("Root", root); err != nil { t.Fatal(err) }

	caller := NewEvaluationContext(semantic.ModuleOptions{})
	target := NewEvaluationContext(semantic.ModuleOptions{})
	if err := caller.RegisterProjectReference("Lib", target); err != nil { t.Fatal(err) }
	if err := caller.RegisterProjectTypeLibraries(root); err != nil {
		t.Fatalf("register project graph type libraries: %v", err)
	}
	for _, check := range []struct {
		ctx *EvaluationContext
		host runtime.Object
		member string
	}{
		{caller, &rootProjectLibraryHost{}, "RootCall"},
		{caller, &referencedProjectLibraryHost{}, "ReferencedCall"},
		{target, &rootProjectLibraryHost{}, "RootCall"},
		{target, &referencedProjectLibraryHost{}, "ReferencedCall"},
	} {
		if check.ctx.registeredExternalMember(check.host, check.member, typelib.InvokeMethod) == nil {
			t.Errorf("%s was not registered in project context", check.member)
		}
	}
}

type rootProjectLibraryHost struct{}
func (*rootProjectLibraryHost) VBATypeName() string { return "IRootAutomation" }
type referencedProjectLibraryHost struct{}
func (*referencedProjectLibraryHost) VBATypeName() string { return "IReferencedAutomation" }

func TestRegisterExternalMemberBindingRejectsFrozenProjectGraph(t *testing.T) {
	library := &typelib.Library{Identity: typelib.Identity{GUID: "{FROZEN-SINGLE-BINDING}", Version: "1.0", LCID: "0"}, Name: "FrozenSingleBinding",
		Types: []typelib.Type{{Name: "IFrozenSingle", Kind: typelib.KindDispatch, Members: []typelib.Member{{Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod}}}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	projectFrame, enterErr := ctx.projectExecution.enter(runtime.ErrorFrame{Module: "Client", Procedure: "Run"}, nil)
	if enterErr != nil { t.Fatal(enterErr) }
	defer ctx.projectExecution.leave(projectFrame)
	symbol := &semantic.Symbol{Name: "Run", Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: &library.Types[0].Members[0]}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != ErrProjectReferencesFrozen {
		t.Fatalf("single member registration error = %v, want ErrProjectReferencesFrozen", err)
	}
}

 
func TestRegisterExternalTypeLibraryPublishesRuntimeConstantsAndEnums(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{RUNTIME-CONSTANTS}", Version: "1.0", LCID: "0"},
		Name: "RuntimeConstants",
		Types: []typelib.Type{{
			Name: "WidgetColor", Kind: typelib.KindEnum,
			Members: []typelib.Member{
				{Name: "WidgetRed", Kind: typelib.MemberConstant, Value: int32(4)},
				{Name: "WidgetBlue", Kind: typelib.MemberConstant, Value: int32(8)},
			},
		}},
		Constants: []typelib.Member{
			{Name: "WidgetDefaultWidth", Kind: typelib.MemberConstant, Value: int32(640)},
			{Name: "WidgetFeatureEnabled", Kind: typelib.MemberConstant, Value: true},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register type library: %v", err)
	}

	for name, want := range map[string]int64{"WidgetRed": 4, "WidgetBlue": 8, "WidgetDefaultWidth": 640} {
		value, err := ctx.Resolve(name)
		if err != nil { t.Fatalf("resolve %s: %v", name, err) }
		got, err := value.Int64()
		if err != nil || got != want { t.Fatalf("%s = %v, %v; want %d", name, got, err, want) }
	}
	enabled, err := ctx.Resolve("WidgetFeatureEnabled")
	if err != nil { t.Fatal(err) }
	if got, err := enabled.Bool(); err != nil || !got { t.Fatalf("boolean constant = %v, %v", got, err) }

	qualified, err := ctx.Evaluate(parseExpressionForContext("WidgetColor.WidgetBlue"))
	if err != nil { t.Fatalf("evaluate qualified Enum member: %v", err) }
	if got, err := qualified.Int64(); err != nil || got != 8 { t.Fatalf("qualified Enum value = %v, %v", got, err) }
	enumName, identity, ok := qualified.EnumType()
	if !ok || enumName != "WidgetColor" || identity != library.Identity.Key() {
		t.Fatalf("qualified Enum identity = %q, %q, %v", enumName, identity, ok)
	}
	if err := ctx.Variables.Assign("WidgetDefaultWidth", runtime.Long(1), ast.LetAssignment); err == nil {
		t.Fatal("registered type library constant must be immutable")
	}
}

func TestRegisterProjectTypeLibrariesPublishesConstantsToReferencedContexts(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{GRAPH-RUNTIME-CONSTANTS}", Version: "1.0", LCID: "0"},
		Name: "GraphRuntimeConstants",
		Constants: []typelib.Member{{Name: "GraphAnswer", Kind: typelib.MemberConstant, Value: int32(42)}},
	}
	model, err := project.New("Root")
	if err != nil { t.Fatal(err) }
	model.TypeLibraries = []*typelib.Library{library}
	caller := NewEvaluationContext(semantic.ModuleOptions{})
	target := NewEvaluationContext(semantic.ModuleOptions{})
	if err := caller.RegisterProjectReference("AutomationLib", target); err != nil { t.Fatal(err) }
	if err := caller.RegisterProjectTypeLibraries(model); err != nil { t.Fatal(err) }
	for label, context := range map[string]*EvaluationContext{"caller": caller, "target": target} {
		value, err := context.Resolve("GraphAnswer")
		if err != nil { t.Fatalf("%s resolve constant: %v", label, err) }
		got, err := value.Int64()
		if err != nil || got != 42 { t.Fatalf("%s constant = %v, %v", label, got, err) }
	}
}

func TestRegisterExternalTypeLibraryRejectsUnsupportedConstantAtomically(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{UNSUPPORTED-RUNTIME-CONSTANT}", Version: "1.0", LCID: "0"},
		Name: "UnsupportedRuntimeConstant",
		Types: []typelib.Type{{Name: "IUnsupported", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
		}}},
		Constants: []typelib.Member{{Name: "UnsupportedPayload", Kind: typelib.MemberConstant, Value: struct{ N int }{N: 1}}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err == nil {
		t.Fatal("expected unsupported runtime constant payload to fail")
	}
	if ctx.registeredExternalMember(&batchRegistrationHost{}, "Ping", typelib.InvokeMethod) != nil {
		t.Fatal("callable bindings were partially committed before constant conversion failed")
	}
	if _, err := ctx.Resolve("UnsupportedPayload"); err == nil {
		t.Fatal("unsupported constant must not be visible in the runtime")
	}
}

type coclassFactoryTestObject struct {
	typeName string
}
func (o *coclassFactoryTestObject) VBATypeName() string { return o.typeName }
func (o *coclassFactoryTestObject) ImplementsVBAType(name string) bool { return strings.EqualFold(name, o.typeName) }

type multiInterfaceCoclassFactoryTestObject struct {
	typeName string
	interfaces map[string]bool
}

func (o *multiInterfaceCoclassFactoryTestObject) VBATypeName() string { return o.typeName }
func (o *multiInterfaceCoclassFactoryTestObject) ImplementsVBAType(name string) bool {
	return o.interfaces[normalizeIdentifier(name)]
}

func TestRegisterTypeLibraryCoClassFactorySupportsNameCLSIDAndProgID(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-FACTORY-LIB}", Version: "1.0", LCID: "0"},
		Name: "WidgetAutomation",
		Types: []typelib.Type{
			{Name: "IWidget", Kind: typelib.KindDispatch},
			{Name: "Widget", Kind: typelib.KindCoClass, GUID: "{WIDGET-CLSID}", DefaultInterface: "IWidget"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	calls := 0
	if err := ctx.RegisterTypeLibraryCoClassFactory(library, "Widget", "Vendor.Widget", func(activation CoClassActivation) (runtime.Object, error) {
		calls++
		wantCoClassIdentity := (typelib.TypeIdentity{
			Library: library.Identity, GUID: "{WIDGET-CLSID}", Name: "Widget", Kind: typelib.KindCoClass,
		}).Key()
		wantDefaultIdentity := (typelib.TypeIdentity{
			Library: library.Identity, Name: "IWidget", Kind: typelib.KindDispatch,
		}).Key()
		if activation.LibraryIdentity != library.Identity.Key() ||
			activation.CoClassName != "Widget" ||
			activation.CLSID != "{WIDGET-CLSID}" ||
			activation.CoClassIdentity != wantCoClassIdentity ||
			activation.DefaultInterface != "IWidget" ||
			activation.DefaultInterfaceIdentity != wantDefaultIdentity ||
			len(activation.ImplementedInterfaces) != 1 ||
			activation.ImplementedInterfaces[0].Identity != wantDefaultIdentity ||
			!activation.ImplementedInterfaces[0].Default {
			t.Fatalf("unexpected activation metadata: %#v", activation)
		}
		return &coclassFactoryTestObject{typeName: "IWidget"}, nil
	}); err != nil {
		t.Fatalf("register CoClass factory: %v", err)
	}

	newExpression, err := ctx.Evaluate(parseExpressionForContext("New Widget"))
	if err != nil {
		t.Fatalf("New CoClass activation: %v", err)
	}
	newObject, err := newExpression.Object()
	if err != nil || newObject.(runtime.ObjectTypeProvider).VBATypeName() != "IWidget" {
		t.Fatalf("New returned %T, %v", newObject, err)
	}
	for _, alias := range []string{"Widget", "{WIDGET-CLSID}", "Vendor.Widget"} {
		value, err := ctx.Resolve("__new_class__:" + alias)
		if err != nil {
			t.Fatalf("activate through %s: %v", alias, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("activation %s did not return an object: %v", alias, err)
		}
		if got := object.(runtime.ObjectTypeProvider).VBATypeName(); got != "IWidget" {
			t.Fatalf("activation %s returned type %q", alias, got)
		}
	}
	created, err := ctx.Evaluate(parseExpressionForContext(`CreateObject("Vendor.Widget")`))
	if err != nil {
		t.Fatalf("CreateObject activation: %v", err)
	}
	createdObject, err := created.Object()
	if err != nil || createdObject.(runtime.ObjectTypeProvider).VBATypeName() != "IWidget" {
		t.Fatalf("CreateObject returned %T, %v", createdObject, err)
	}
	if calls != 5 {
		t.Fatalf("factory called %d times, want one call per activation", calls)
	}
}

func TestRegisterTypeLibraryCoClassFactoryValidatesBeforePublishingAliases(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-INVALID-LIB}", Version: "1.0", LCID: "0"},
		Name: "InvalidWidgetAutomation",
		Types: []typelib.Type{
			{Name: "Widget", Kind: typelib.KindCoClass, GUID: "{INVALID-WIDGET-CLSID}", DefaultInterface: "IMissing"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.RegisterTypeLibraryCoClassFactory(library, "Widget", "Vendor.InvalidWidget", func(CoClassActivation) (runtime.Object, error) {
		return &coclassFactoryTestObject{typeName: "IMissing"}, nil
	})
	if err == nil {
		t.Fatal("expected missing default interface to be rejected")
	}
	for _, alias := range []string{"Widget", "{INVALID-WIDGET-CLSID}", "Vendor.InvalidWidget"} {
		if _, exists := ctx.objectFactories[normalizeIdentifier(alias)]; exists {
			t.Fatalf("invalid CoClass partially published factory alias %q", alias)
		}
	}
}

func TestTypeLibraryCoClassFactoryRejectsObjectWithoutDefaultInterface(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-WRONG-INTERFACE-LIB}", Version: "1.0", LCID: "0"},
		Name: "WrongInterfaceAutomation",
		Types: []typelib.Type{
			{Name: "IWidget", Kind: typelib.KindDispatch},
			{Name: "Widget", Kind: typelib.KindCoClass, GUID: "{WRONG-INTERFACE-CLSID}", DefaultInterface: "IWidget"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterTypeLibraryCoClassFactory(library, "Widget", "Vendor.WrongWidget", func(CoClassActivation) (runtime.Object, error) {
		return &coclassFactoryTestObject{typeName: "IOther"}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Resolve("__new_class__:Vendor.WrongWidget"); err == nil {
		t.Fatal("expected activation to reject object that does not expose the CoClass default interface")
	}
}

func TestGetObjectUsesHostReferenceResolverWithoutCreating(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	existing := &coclassFactoryTestObject{typeName: "IWidget"}
	calls := 0
	if err := ctx.RegisterObjectReferenceResolver(func(pathname, className runtime.Variant) (runtime.Variant, error) {
		calls++
		path, pathErr := pathname.Text()
		class, classErr := className.Text()
		if pathErr != nil || classErr != nil || path != "C:\\Docs\\Book.xlsx" || class != "Excel.Application" {
			t.Fatalf("unexpected GetObject arguments: pathname=%v (%v), class=%v (%v)", pathname, pathErr, className, classErr)
		}
		return runtime.ObjectValue(existing), nil
	}); err != nil {
		t.Fatalf("register GetObject resolver: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext(`GetObject("C:\Docs\Book.xlsx", "Excel.Application")`))
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	object, err := value.Object()
	if err != nil || object != existing {
		t.Fatalf("GetObject returned %T, %v; want existing object", object, err)
	}
	if calls != 1 {
		t.Fatalf("resolver called %d times, want 1", calls)
	}
}

func TestGetObjectPreservesMissingArgumentsAndRejectsInvalidResults(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if _, err := ctx.Evaluate(parseExpressionForContext(`GetObject()`)); err == nil {
		t.Fatal("GetObject without arguments must fail")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`GetObject("Book.xlsx")`)); err == nil {
		t.Fatal("GetObject without host resolver must fail")
	}
	missingObserved := false
	if err := ctx.RegisterObjectReferenceResolver(func(pathname, className runtime.Variant) (runtime.Variant, error) {
		missingObserved = pathname.Kind() == runtime.StringKind && className.Kind() == runtime.MissingKind
		return runtime.Long(1), nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`GetObject("Book.xlsx")`)); err == nil {
		t.Fatal("GetObject resolver returning a scalar must fail")
	}
	if !missingObserved {
		t.Fatal("omitted class argument must be passed as Missing")
	}
}

func TestGetObjectResolverCanBeRegisteredOnlyOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	resolver := ObjectReferenceResolver(func(runtime.Variant, runtime.Variant) (runtime.Variant, error) {
		return runtime.ObjectValue(&coclassFactoryTestObject{typeName: "IWidget"}), nil
	})
	if err := ctx.RegisterObjectReferenceResolver(resolver); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterObjectReferenceResolver(resolver); err == nil {
		t.Fatal("second GetObject resolver registration must fail")
	}
}

type externalInterfaceQueryTestObject struct {
	typeName string
	interfaces []string
	lastRequest runtime.DispatchRequest
}

func (o *externalInterfaceQueryTestObject) VBATypeName() string { return o.typeName }
func (o *externalInterfaceQueryTestObject) ImplementsVBAType(name string) bool {
	for _, candidate := range o.interfaces {
		if strings.EqualFold(candidate, name) { return true }
	}
	return strings.EqualFold(o.typeName, name)
}
func (o *externalInterfaceQueryTestObject) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	o.lastRequest = request
	return runtime.String("dispatched:" + request.MemberName), nil
}

func TestQueryExternalInterfacePreservesIdentityAndDispatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	host := &externalInterfaceQueryTestObject{
		typeName: "IWidgetDefault",
		interfaces: []string{"IWidgetDefault", "IWidgetAdvanced"},
	}
	original := runtime.ObjectValue(host)
	view, err := ctx.QueryExternalInterface(original, "IWidgetAdvanced")
	if err != nil { t.Fatalf("query interface: %v", err) }
	object, err := view.Object()
	if err != nil { t.Fatal(err) }
	provider, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("view %T does not expose VBATypeName", object)
	}
	if got := provider.VBATypeName(); got != "IWidgetAdvanced" {
		t.Fatalf("view static type = %q, want IWidgetAdvanced", got)
	}
	identity, ok := object.(runtime.ObjectIdentityProvider)
	if !ok || identity.VBAObjectIdentity() != host {
		t.Fatalf("view did not preserve host object identity")
	}
	invoker, ok := object.(runtime.DispatchMemberInvoker)
	if !ok { t.Fatal("interface view does not expose metadata-aware dispatch") }
	request := runtime.DispatchRequest{TypeName:"IWidgetAdvanced", MemberName:"Refresh", DISPID:17, HasDISPID:true, InvokeKind:runtime.DispatchInvokeMethod}
	result, err := invoker.InvokeDispatch(request)
	if err != nil { t.Fatalf("dispatch through interface view: %v", err) }
	text, err := result.Text()
	if err != nil || text != "dispatched:Refresh" { t.Fatalf("dispatch result = %q, %v", text, err) }
	if host.lastRequest.TypeName != request.TypeName || host.lastRequest.DISPID != 17 {
		t.Fatalf("dispatch metadata was not forwarded: %#v", host.lastRequest)
	}
}

func TestQueryExternalInterfaceRejectsUnsupportedAndPreservesNothing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	nothing, err := ctx.QueryExternalInterface(runtime.Nothing(), "IWidget")
	if err != nil || nothing.Kind() != runtime.NothingKind {
		t.Fatalf("Nothing query = %v, %v; want Nothing", nothing, err)
	}
	host := &externalInterfaceQueryTestObject{typeName:"IWidget", interfaces:[]string{"IWidget"}}
	if _, err := ctx.QueryExternalInterface(runtime.ObjectValue(host), "IUnknownLike"); err == nil {
		t.Fatal("query for unsupported interface must fail")
	}
	if _, err := ctx.QueryExternalInterface(runtime.Long(1), "IWidget"); err == nil {
		t.Fatal("query on scalar must fail")
	}
	if _, err := ctx.QueryExternalInterface(runtime.ObjectValue(host), " "); err == nil {
		t.Fatal("empty interface name must fail")
	}
}

func TestTypedObjectAssignmentAutomaticallyCreatesExternalInterfaceView(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("target", runtime.Nothing(), false); err != nil {
		t.Fatal(err)
	}
	cell, err := env.findVariable("target")
	if err != nil {
		t.Fatal(err)
	}
	cell.declaredObjectType = "IWidgetAdvanced"
	host := &externalInterfaceQueryTestObject{
		typeName:   "IWidgetDefault",
		interfaces: []string{"IWidgetDefault", "IWidgetAdvanced"},
	}
	if err := cell.assignValue(runtime.ObjectValue(host), ast.SetAssignment); err != nil {
		t.Fatalf("Set typed interface variable: %v", err)
	}
	value, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	view, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	typeProvider, ok := view.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("stored object %T has no type provider", view)
	}
	if got := typeProvider.VBATypeName(); got != "IWidgetAdvanced" {
		t.Fatalf("stored interface type = %q, want IWidgetAdvanced", got)
	}
	identity, ok := view.(runtime.ObjectIdentityProvider)
	if !ok || identity.VBAObjectIdentity() != host {
		t.Fatal("typed assignment did not preserve host object identity")
	}
	invoker, ok := view.(runtime.DispatchMemberInvoker)
	if !ok {
		t.Fatal("stored interface view does not expose dispatch")
	}
	if _, err := invoker.InvokeDispatch(runtime.DispatchRequest{
		TypeName:   "IWidgetAdvanced",
		MemberName: "Refresh",
		InvokeKind: runtime.DispatchInvokeMethod,
	}); err != nil {
		t.Fatalf("invoke through typed variable: %v", err)
	}
}

func TestTypedObjectAssignmentRetargetsExternalInterfaceView(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("target", runtime.Nothing(), false); err != nil {
		t.Fatal(err)
	}
	cell, err := env.findVariable("target")
	if err != nil {
		t.Fatal(err)
	}
	cell.declaredObjectType = "IWidgetDefault"
	host := &externalInterfaceQueryTestObject{
		typeName:   "IWidgetDefault",
		interfaces: []string{"IWidgetDefault", "IWidgetAdvanced"},
	}
	advanced, err := (&EvaluationContext{}).QueryExternalInterface(runtime.ObjectValue(host), "IWidgetAdvanced")
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.assignValue(advanced, ast.SetAssignment); err != nil {
		t.Fatalf("assign interface view to another interface variable: %v", err)
	}
	value, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("retargeted object %T does not expose VBATypeName", object)
	}
	if got := typed.VBATypeName(); got != "IWidgetDefault" {
		t.Fatalf("retargeted view type = %q, want IWidgetDefault", got)
	}
}

func TestForcedByValExternalInterfaceArgumentCreatesTypedView(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "IWidgetAdvanced", Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register interface type: %v", err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("EchoInterface", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "IWidgetAdvanced"}}},
			&ast.TypeReference{Name: "Object", IsObject: true},
			"Set EchoInterface = target"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedure: %v", err)
	}
	host := &externalInterfaceQueryTestObject{
		typeName: "IWidgetDefault",
		interfaces: []string{"IWidgetDefault", "IWidgetAdvanced"},
	}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil {
		t.Fatalf("declare host object: %v", err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("EchoInterface((widget))"))
	if err != nil {
		t.Fatalf("invoke with parenthesized ByRef argument: %v", err)
	}
	object, err := result.Object()
	if err != nil {
		t.Fatalf("read returned object: %v", err)
	}
	typeProvider, ok := object.(runtime.ObjectTypeProvider)
	if !ok || typeProvider.VBATypeName() != "IWidgetAdvanced" {
		t.Fatalf("forced ByVal argument view = %T (%v), want IWidgetAdvanced", object, typeProvider)
	}
	identity, ok := object.(runtime.ObjectIdentityProvider)
	if !ok || identity.VBAObjectIdentity() != host {
		t.Fatal("forced ByVal interface argument did not preserve host object identity")
	}
}

func TestRegisterExternalTypeLibraryRejectsCollisionWithVBAClassAtomically(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{TYPE-COLLISION}", Version: "1.0", LCID: "0"},
		Name: "TypeCollision",
		Types: []typelib.Type{{
			Name: "IExistingClass", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "IExistingClass", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterExternalTypeLibrary(library); err == nil {
		t.Fatal("expected external object type to conflict with existing VBA class")
	}
	if _, exists := ctx.externalObjectTypes[normalizeIdentifier("IExistingClass")]; exists {
		t.Fatal("failed type-library registration partially committed object type")
	}
	if ctx.registeredExternalMember(&collisionRegistrationHost{}, "Refresh", typelib.InvokeMethod) != nil {
		t.Fatal("failed type-library registration partially committed member binding")
	}
}

type collisionRegistrationHost struct{}
func (*collisionRegistrationHost) VBATypeName() string { return "IExistingClass" }

type conflictingNameRegistrationHost struct{}
func (*conflictingNameRegistrationHost) VBATypeName() string { return "IConflictingName" }

func TestTypeLibraryInterfaceTypeSupportsTypedByRefProcedureParameter(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{TYPED-BYREF-INTERFACE}", Version: "1.0", LCID: "0"},
		Name: "TypedByRefInterface",
		Types: []typelib.Type{{Name: "IWidgetAdvanced", Kind: typelib.KindDispatch}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register external type library: %v", err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("EchoExternalInterface", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "IWidgetAdvanced"}}},
			&ast.TypeReference{Name: "Object", IsObject: true},
			"Set EchoExternalInterface = target"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedure with external interface parameter: %v", err)
	}
	host := &externalInterfaceQueryTestObject{
		typeName: "IWidgetDefault",
		interfaces: []string{"IWidgetDefault", "IWidgetAdvanced"},
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim widget As IWidgetAdvanced\nSet widget = host")); err != nil {
		t.Fatalf("declare and assign external interface variable: %v", err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("EchoExternalInterface(widget)"))
	if err != nil {
		t.Fatalf("invoke ByRef external interface parameter: %v", err)
	}
	object, err := result.Object()
	if err != nil {
		t.Fatalf("read returned interface object: %v", err)
	}
	typeProvider, ok := object.(runtime.ObjectTypeProvider)
	if !ok || typeProvider.VBATypeName() != "IWidgetAdvanced" {
		t.Fatalf("ByRef external interface result = %T, want IWidgetAdvanced view", object)
	}
	identity, ok := object.(runtime.ObjectIdentityProvider)
	if !ok || identity.VBAObjectIdentity() != host {
		t.Fatal("ByRef external interface parameter did not preserve host identity")
	}
}

func TestRegisterExternalObjectTypeRejectsRegisteredEnumCollisionAtomically(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	enumLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{OBJECT-ENUM-COLLISION-A}", Version: "1.0", LCID: "0"},
		Name: "ObjectEnumCollisionA",
		Types: []typelib.Type{{Name: "IConflictingName", Kind: typelib.KindEnum, Members: []typelib.Member{
			{Name: "ConflictValue", Kind: typelib.MemberConstant, Value: int32(1)},
		}}},
	}
	if err := ctx.RegisterExternalTypeLibrary(enumLibrary); err != nil {
		t.Fatalf("register existing Enum: %v", err)
	}
	objectLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{OBJECT-ENUM-COLLISION-B}", Version: "1.0", LCID: "0"},
		Name: "ObjectEnumCollisionB",
		Types: []typelib.Type{{Name: "IConflictingName", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
		}}},
	}
	if err := ctx.RegisterExternalTypeLibrary(objectLibrary); err == nil {
		t.Fatal("expected object type registration to reject existing Enum name")
	}
	if _, exists := ctx.externalObjectTypes[normalizeIdentifier("IConflictingName")]; exists {
		t.Fatal("Enum collision partially committed external object type")
	}
	if ctx.registeredExternalMember(&conflictingNameRegistrationHost{}, "Refresh", typelib.InvokeMethod) != nil {
		t.Fatal("Enum collision partially committed external member")
	}
	// Registration is a single publication transaction: rejecting the
	// conflicting object library must leave every canonical and compatibility
	// index untouched, not merely the two lookup paths exercised above.
	objectIdentity := (typelib.TypeIdentity{
		Library: objectLibrary.Identity, Name: "IConflictingName", Kind: typelib.KindDispatch,
	}).Key()
	if _, exists := ctx.externalTypeDefinitions[normalizeIdentifier("IConflictingName")]; exists {
		t.Fatal("Enum collision partially committed external type definition")
	}
	if _, exists := ctx.externalTypeDefinitionsByIdentity[objectIdentity]; exists {
		t.Fatal("Enum collision partially committed canonical external type definition")
	}
	if _, exists := ctx.externalTypeReferencesByIdentity[objectIdentity]; exists {
		t.Fatal("Enum collision partially committed external type reference")
	}
	if _, exists := ctx.externalTypeNamesByLibrary[objectLibrary.Identity.Key()]; exists {
		t.Fatal("Enum collision partially committed per-library type-name index")
	}
	if _, exists := ctx.externalMembers[normalizeIdentifier("IConflictingName")]; exists {
		t.Fatal("Enum collision partially committed compatibility member index")
	}
	if _, exists := ctx.externalMembersByIdentity[objectIdentity]; exists {
		t.Fatal("Enum collision partially committed canonical member index")
	}
	if _, exists := ctx.externalEnums[normalizeIdentifier("IConflictingName")]; !exists {
		t.Fatal("rejected object registration damaged the previously registered Enum")
	}
}

type derivedInterfaceRegistrationHost struct{}
func (*derivedInterfaceRegistrationHost) VBATypeName() string { return "IDerivedWidget" }
func (*derivedInterfaceRegistrationHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func TestExternalInterfaceInheritsBaseInterfaceMembers(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INTERFACE-INHERITANCE}", Version: "1.0", LCID: "0"},
		Name: "InterfaceInheritance",
		Types: []typelib.Type{
			{Name: "IBaseWidget", Kind: typelib.KindInterface, Members: []typelib.Member{
				{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, DISPID: 17, HasDISPID: true},
			}},
			{Name: "IDerivedWidget", Kind: typelib.KindInterface, BaseType: "IBaseWidget"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register interface inheritance library: %v", err)
	}
	bound := ctx.registeredExternalMember(&derivedInterfaceRegistrationHost{}, "Refresh", typelib.InvokeMethod)
	if bound == nil {
		t.Fatal("derived interface did not inherit base interface member")
	}
	if bound.TypeName != "IBaseWidget" {
		t.Fatalf("inherited member owner = %q, want IBaseWidget", bound.TypeName)
	}
}

func TestRegisterExternalTypeLibraryRejectsCyclicInterfaceInheritanceAtomically(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INTERFACE-INHERITANCE-CYCLE}", Version: "1.0", LCID: "0"},
		Name: "InterfaceInheritanceCycle",
		Types: []typelib.Type{
			{Name: "IFirst", Kind: typelib.KindInterface, BaseType: "ISecond"},
			{Name: "ISecond", Kind: typelib.KindInterface, BaseType: "IFirst"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err == nil || !strings.Contains(err.Error(), "cyclic external object type inheritance") {
		t.Fatalf("expected cyclic inheritance error, got %v", err)
	}
	if _, exists := ctx.externalObjectTypes[normalizeIdentifier("IFirst")]; exists {
		t.Fatal("cyclic inheritance registration partially committed object types")
	}
	if _, exists := ctx.externalObjectBases[normalizeIdentifier("IFirst")]; exists {
		t.Fatal("cyclic inheritance registration partially committed base type metadata")
	}
}

type defaultInterfaceCoClassHost struct{}
func (*defaultInterfaceCoClassHost) VBATypeName() string { return "WidgetClass" }
func (*defaultInterfaceCoClassHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func TestExternalCoClassUsesDefaultInterfaceMembers(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-DEFAULT-INTERFACE}", Version: "1.0", LCID: "0"},
		Name: "CoClassDefaultInterface",
		Types: []typelib.Type{
			{Name: "IWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, DISPID: 21, HasDISPID: true},
			}},
			{Name: "WidgetClass", Kind: typelib.KindCoClass, DefaultInterface: "IWidget"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register CoClass library: %v", err)
	}
	bound := ctx.registeredExternalMember(&defaultInterfaceCoClassHost{}, "Refresh", typelib.InvokeMethod)
	if bound == nil || bound.TypeName != "IWidget" {
		t.Fatalf("CoClass default interface member = %#v, want IWidget.Refresh", bound)
	}
}

func TestExternalCoClassRegistersSourceInterfaces(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-SOURCE-INTERFACES}", Version: "1.0", LCID: "0"},
		Name: "CoClassSourceInterfaces",
		Types: []typelib.Type{
			{Name: "IWidget", Kind: typelib.KindDispatch},
			{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true, Members: []typelib.Member{
				{Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, DISPID: 31, HasDISPID: true},
			}},
			{Name: "WidgetClass", Kind: typelib.KindCoClass, DefaultInterface: "IWidget", SourceInterfaces: []string{"IWidgetEvents"}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register source interface library: %v", err)
	}
	sources := ctx.ExternalSourceInterfaces("WidgetClass")
	if len(sources) != 1 || sources[0] != "IWidgetEvents" {
		t.Fatalf("CoClass source interfaces = %#v, want [IWidgetEvents]", sources)
	}
	sources[0] = "corrupted"
	if got := ctx.ExternalSourceInterfaces("WidgetClass")[0]; got != "IWidgetEvents" {
		t.Fatalf("source interface query exposed registry storage: %q", got)
	}
}

func TestExternalCoClassRejectsInvalidSourceInterfaceAtomically(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-INVALID-SOURCE}", Version: "1.0", LCID: "0"},
		Name: "CoClassInvalidSource",
		Types: []typelib.Type{
			{Name: "IWidget", Kind: typelib.KindDispatch},
			{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: false},
			{Name: "WidgetClass", Kind: typelib.KindCoClass, DefaultInterface: "IWidget", SourceInterfaces: []string{"IWidgetEvents"}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err == nil {
		t.Fatal("expected non-source interface to be rejected")
	}
	if _, exists := ctx.externalObjectTypes[normalizeIdentifier("WidgetClass")]; exists {
		t.Fatal("invalid source interface registration partially committed CoClass")
	}
	if _, exists := ctx.externalSourceInterfaces[normalizeIdentifier("WidgetClass")]; exists {
		t.Fatal("invalid source interface registration partially committed event metadata")
	}
}

func TestExternalTypeDefinitionReturnsSourceInterfaceSignatureSnapshot(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{SOURCE-INTERFACE-SIGNATURE}", Version: "1.0", LCID: "0"},
		Name: "SourceInterfaceSignature",
		Types: []typelib.Type{
			{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true, Members: []typelib.Member{
				{
					Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
					DISPID: 42, HasDISPID: true, ReturnType: "HRESULT",
					Parameters: []typelib.Parameter{
						{Name: "value", Type: "LONG", Direction: typelib.DirectionIn, ByReference: true},
					},
				},
			}},
			{Name: "WidgetClass", Kind: typelib.KindCoClass, SourceInterfaces: []string{"IWidgetEvents"}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register type library: %v", err)
	}
	definition, ok := ctx.ExternalTypeDefinition("iwidgetevents")
	if !ok {
		t.Fatal("source interface definition was not registered")
	}
	if !definition.SourceInterface || len(definition.Members) != 1 {
		t.Fatalf("source interface definition = %#v", definition)
	}
	member := definition.Members[0]
	if member.Name != "Changed" || member.DISPID != 42 || !member.HasDISPID ||
		len(member.Parameters) != 1 || member.Parameters[0].Direction != typelib.DirectionIn ||
		!member.Parameters[0].ByReference {
		t.Fatalf("source interface member signature = %#v", member)
	}
	definition.Members[0].Name = "Corrupted"
	definition.Members[0].Parameters[0].Name = "Corrupted"
	if got, _ := ctx.ExternalTypeDefinition("IWidgetEvents"); got.Members[0].Name != "Changed" ||
		got.Members[0].Parameters[0].Name != "value" {
		t.Fatal("mutating returned definition changed the registered signature")
	}
}

func TestExternalWithEventsHandlerSignatureValidation(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{WITHEVENTS-SIGNATURE-CHECK}", Version: "1.0", LCID: "0"},
		Name: "WithEventsSignatureCheck",
		Types: []typelib.Type{
			{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true, Members: []typelib.Member{
				{Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
					{Name: "value", Type: "LONG", Direction: typelib.DirectionIn},
					{Name: "label", Type: "BSTR", Direction: typelib.DirectionIn, Optional: true},
				}},
			}},
			{Name: "WidgetClass", Kind: typelib.KindCoClass, SourceInterfaces: []string{"IWidgetEvents"}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register Type Library: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{withEventsTypes: map[string]string{"widget": "WidgetClass"}},
	}
	valid := &ast.ProcedureDeclaration{Parameters: []*ast.Parameter{
		{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
	}}
	if err := instance.validateExternalWithEventsHandler("widget", "Changed", valid); err != nil {
		t.Fatalf("valid handler signature rejected: %v", err)
	}
	validOptional := &ast.ProcedureDeclaration{Parameters: []*ast.Parameter{
		{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
		{Name: "label", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByVal},
	}}
	if err := instance.validateExternalWithEventsHandler("widget", "Changed", validOptional); err != nil {
		t.Fatalf("valid full handler signature rejected: %v", err)
	}
	wrongType := &ast.ProcedureDeclaration{Parameters: []*ast.Parameter{
		{Name: "value", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByVal},
	}}
	if err := instance.validateExternalWithEventsHandler("widget", "Changed", wrongType); err == nil {
		t.Fatal("expected incompatible event parameter type to be rejected")
	}
	tooMany := &ast.ProcedureDeclaration{Parameters: []*ast.Parameter{
		{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
		{Name: "label", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByVal},
		{Name: "extra", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
	}}
	if err := instance.validateExternalWithEventsHandler("widget", "Changed", tooMany); err == nil {
		t.Fatal("expected excessive handler parameter count to be rejected")
	}
	if err := instance.validateExternalWithEventsHandler("widget", "Missing", valid); err == nil {
		t.Fatal("expected handler for undeclared source event to be rejected")
	}
}

type defaultAutomationCollection struct {
	requests []runtime.DispatchRequest
}

func (*defaultAutomationCollection) VBATypeName() string { return "Collection" }
func (collection *defaultAutomationCollection) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	collection.requests = append(collection.requests, request)
	if request.InvokeKind == runtime.DispatchInvokePropertyGet {
		return runtime.Long(42), nil
	}
	return runtime.Empty(), nil
}

func TestExternalDefaultMemberCallAndIndexedAssignment(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{RUNTIME-DEFAULT-MEMBER}", Version: "1.0", LCID: "0"},
		Name: "RuntimeDefaultMember",
		Types: []typelib.Type{{
			Name: "ICollection", Kind: typelib.KindDispatch,
			Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet,
					DefaultMember: true, DISPID: 0, HasDISPID: true, ReturnType: "Long",
					Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn},
					}},
			},
		}, {
			Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection",
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	host := &defaultAutomationCollection{}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("items(2)"))
	if err != nil {
		t.Fatalf("implicit default Property Get: %v", err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("default Property Get = %v, want 42", value)
	}
	if len(host.requests) != 1 || host.requests[0].MemberName != "Item" ||
		host.requests[0].InvokeKind != runtime.DispatchInvokePropertyGet ||
		len(host.requests[0].Arguments) != 1 {
		t.Fatalf("default getter dispatch = %#v", host.requests)
	}
	if got, _ := host.requests[0].Arguments[0].Value.Int64(); got != 2 {
		t.Fatalf("default getter index = %v, want 2", host.requests[0].Arguments[0].Value)
	}

	defaultCall, ok := parseExpressionForContext("items(2)").(*ast.CallExpression)
	if !ok {
		t.Fatal("default indexed expression did not parse as CallExpression")
	}
	firstCell, handled, err := ctx.registeredExternalDefaultPropertyCell(host, defaultCall.Arguments)
	if err != nil || !handled {
		t.Fatalf("resolve first default property proxy: handled=%v err=%v", handled, err)
	}
	secondCell, handled, err := ctx.registeredExternalDefaultPropertyCell(host, defaultCall.Arguments)
	if err != nil || !handled {
		t.Fatalf("resolve second default property proxy: handled=%v err=%v", handled, err)
	}
	if firstCell.referenceIdentity == nil || firstCell.referenceIdentity != secondCell.referenceIdentity {
		t.Fatalf("equivalent default indexed property proxies should share ByRef identity: %#v / %#v",
			firstCell.referenceIdentity, secondCell.referenceIdentity)
	}

	if err := ctx.Execute(parseStatementsForContext("items(3) = 99")); err != nil {
		t.Fatalf("implicit default Property Let: %v", err)
	}
	if len(host.requests) != 2 {
		t.Fatalf("got %d dispatches, want getter + setter", len(host.requests))
	}
	setter := host.requests[1]
	if setter.MemberName != "Item" || setter.InvokeKind != runtime.DispatchInvokePropertyPut || len(setter.Arguments) != 2 {
		t.Fatalf("default setter dispatch = %#v", setter)
	}
	if got, _ := setter.Arguments[0].Value.Int64(); got != 3 {
		t.Fatalf("default setter index = %v, want 3", setter.Arguments[0].Value)
	}
	if got, _ := setter.Arguments[1].Value.Int64(); got != 99 {
		t.Fatalf("default setter value = %v, want 99", setter.Arguments[1].Value)
	}
}

type defaultAutomationItem struct{ id string }

func (*defaultAutomationItem) VBATypeName() string { return "IItem" }

func TestExternalDefaultMemberPropertySetPreservesObjectIdentity(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-PUTREF}", Version: "1.0", LCID: "0"},
		Name: "DefaultPutRefAutomation",
		Types: []typelib.Type{
			{Name: "IItem", Kind: typelib.KindDispatch},
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet,
					DefaultMember: true, DISPID: 0, HasDISPID: true, ReturnType: "Object",
					Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	host := &defaultAutomationCollection{}
	item := &defaultAutomationItem{id: "same-object"}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(item)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set items(4) = child")); err != nil {
		t.Fatalf("default Property Set: %v", err)
	}
	if len(host.requests) != 1 {
		t.Fatalf("got %d dispatch requests, want 1", len(host.requests))
	}
	request := host.requests[0]
	if request.MemberName != "Item" || request.InvokeKind != runtime.DispatchInvokePropertyPutRef || len(request.Arguments) != 2 {
		t.Fatalf("default Property Set dispatch = %#v", request)
	}
	if got, _ := request.Arguments[0].Value.Int64(); got != 4 {
		t.Fatalf("default Property Set index = %v, want 4", request.Arguments[0].Value)
	}
	gotObject, err := request.Arguments[1].Value.Object()
	if err != nil {
		t.Fatalf("default Property Set value is not an object: %v", err)
	}
	if gotObject != item {
		t.Fatalf("default Property Set changed object identity: got %p, want %p", gotObject, item)
	}

	if err := ctx.Execute(parseStatementsForContext("Set items(5) = Nothing")); err != nil {
		t.Fatalf("default Property Set Nothing: %v", err)
	}
	if len(host.requests) != 2 || host.requests[1].InvokeKind != runtime.DispatchInvokePropertyPutRef {
		t.Fatalf("Nothing assignment did not use Property PutRef: %#v", host.requests)
	}
	nothing := host.requests[1].Arguments[1].Value
	if nothing.Kind() != runtime.NothingKind {
		t.Fatalf("Property Set Nothing value kind = %s, want Nothing", nothing.Kind())
	}
}

func TestExternalWriteOnlyDefaultPropertyCanBeAssigned(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-WRITE-ONLY}", Version: "1.0", LCID: "0"},
		Name: "WriteOnlyDefaultAutomation",
		Types: []typelib.Type{
			{Name: "IItem", Kind: typelib.KindDispatch},
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	host := &defaultAutomationCollection{}
	item := &defaultAutomationItem{id: "write-only"}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(item)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set items(7) = child")); err != nil {
		t.Fatalf("assign write-only default property: %v", err)
	}
	if len(host.requests) != 1 || host.requests[0].InvokeKind != runtime.DispatchInvokePropertyPutRef {
		t.Fatalf("write-only default setter dispatch = %#v", host.requests)
	}
	if got, _ := host.requests[0].Arguments[0].Value.Int64(); got != 7 {
		t.Fatalf("write-only default index = %v, want 7", host.requests[0].Arguments[0].Value)
	}
	got, err := host.requests[0].Arguments[1].Value.Object()
	if err != nil || got != item {
		t.Fatalf("write-only default rhs identity = %p, err=%v; want %p", got, err, item)
	}

	expression := parseExpressionForContext("items(8)")
	call, ok := expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("parsed expression has type %T, want CallExpression", expression)
	}
	cell, handled, err := ctx.registeredExternalDefaultPropertyCell(host, call.Arguments)
	if err != nil || !handled {
		t.Fatalf("resolve write-only default property cell: handled=%v err=%v", handled, err)
	}
	if _, err := cell.currentValue(); err == nil || !strings.Contains(err.Error(), "no Property Get accessor") {
		t.Fatalf("reading write-only default property error = %v, want missing Property Get", err)
	}
}

func TestExternalWriteOnlyDefaultPropertyLetAssignment(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-WRITE-ONLY-PUT}", Version: "1.0", LCID: "0"},
		Name: "WriteOnlyDefaultPutAutomation",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &defaultAutomationCollection{}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("items(9) = 11")); err != nil {
		t.Fatalf("assign write-only default Property Put: %v", err)
	}
	if len(host.requests) != 1 { t.Fatalf("got %d dispatches, want 1", len(host.requests)) }
	request := host.requests[0]
	if request.MemberName != "Item" || request.InvokeKind != runtime.DispatchInvokePropertyPut || len(request.Arguments) != 2 {
		t.Fatalf("write-only default Property Put dispatch = %#v", request)
	}
	if got, _ := request.Arguments[0].Value.Int64(); got != 9 { t.Fatalf("index = %v, want 9", request.Arguments[0].Value) }
	if got, _ := request.Arguments[1].Value.Int64(); got != 11 { t.Fatalf("value = %v, want 11", request.Arguments[1].Value) }
}

func TestExternalDefaultPropertyNamedIndexAndOptionalParameter(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-NAMED-OPTIONAL}", Version: "1.0", LCID: "0"},
		Name: "DefaultNamedOptionalAutomation",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "locale", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &defaultAutomationCollection{}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("items(index:=9) = 11")); err != nil {
		t.Fatalf("named-index default Property Put with omitted Optional parameter: %v", err)
	}
	if len(host.requests) != 1 { t.Fatalf("got %d dispatches, want 1", len(host.requests)) }
	request := host.requests[0]
	if request.InvokeKind != runtime.DispatchInvokePropertyPut || len(request.Arguments) != 3 {
		t.Fatalf("named/optional default setter dispatch = %#v", request)
	}
	if got, _ := request.Arguments[0].Value.Int64(); got != 9 {
		t.Fatalf("index = %v, want 9", request.Arguments[0].Value)
	}
	if request.Arguments[1].Value.Kind() != runtime.MissingKind {
		t.Fatalf("omitted Optional locale kind = %s, want Missing", request.Arguments[1].Value.Kind())
	}
	if got, _ := request.Arguments[2].Value.Int64(); got != 11 {
		t.Fatalf("rhs = %v, want 11", request.Arguments[2].Value)
	}
}

type byRefDefaultPropertyHost struct {
	requests []runtime.DispatchRequest
}

func (*byRefDefaultPropertyHost) VBATypeName() string { return "Collection" }
func (host *byRefDefaultPropertyHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	if len(request.Arguments) > 0 && request.Arguments[0].Reference != nil {
		if err := request.Arguments[0].Reference.Write(runtime.Long(27)); err != nil {
			return runtime.Variant{}, err
		}
	}
	return runtime.Empty(), nil
}

func TestExternalDefaultPropertyByRefIndexWritesBack(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-BYREF-INDEX}", Version: "1.0", LCID: "0"},
		Name: "DefaultByRefIndexAutomation",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &byRefDefaultPropertyHost{}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("index", runtime.Long(9)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("items(index) = 11")); err != nil {
		t.Fatalf("assign default property with ByRef index: %v", err)
	}
	if len(host.requests) != 1 { t.Fatalf("got %d dispatches, want 1", len(host.requests)) }
	request := host.requests[0]
	if request.InvokeKind != runtime.DispatchInvokePropertyPut || len(request.Arguments) != 2 {
		t.Fatalf("ByRef default setter dispatch = %#v", request)
	}
	if !request.Arguments[0].ByReference || request.Arguments[0].Reference == nil {
		t.Fatalf("index dispatch argument did not preserve ByRef reference: %#v", request.Arguments[0])
	}
	if got, _ := request.Arguments[0].Value.Int64(); got != 9 {
		t.Fatalf("initial ByRef index = %v, want 9", request.Arguments[0].Value)
	}
	value, err := ctx.Variables.Get("index")
	if err != nil { t.Fatal(err) }
	if got, _ := value.Int64(); got != 27 {
		t.Fatalf("ByRef index after host write-back = %v, want 27", value)
	}
}

func TestExternalDefaultPropertyExplicitMissingOptionalIndex(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-EXPLICIT-MISSING}", Version: "1.0", LCID: "0"},
		Name: "DefaultExplicitMissingAutomation",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "locale", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &defaultAutomationCollection{}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("items(9, ) = 11")); err != nil {
		t.Fatalf("assign default property with explicit Missing Optional argument: %v", err)
	}
	if len(host.requests) != 1 { t.Fatalf("got %d dispatches, want 1", len(host.requests)) }
	request := host.requests[0]
	if request.InvokeKind != runtime.DispatchInvokePropertyPut || len(request.Arguments) != 3 {
		t.Fatalf("explicit Missing default setter dispatch = %#v", request)
	}
	if got, _ := request.Arguments[0].Value.Int64(); got != 9 {
		t.Fatalf("index = %v, want 9", request.Arguments[0].Value)
	}
	if request.Arguments[1].Value.Kind() != runtime.MissingKind || !request.Arguments[1].Missing {
		t.Fatalf("explicit Optional placeholder = %#v, want Missing", request.Arguments[1])
	}
	if got, _ := request.Arguments[2].Value.Int64(); got != 11 {
		t.Fatalf("rhs = %v, want 11", request.Arguments[2].Value)
	}
}

func TestExternalDefaultPropertyPutRejectsParamArrayAsValueSlot(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-PUT-PARAMARRAY}", Version: "1.0", LCID: "0"},
		Name: "DefaultPutParamArrayAutomation",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "values", Type: "Variant", Direction: typelib.DirectionIn, IsParamArray: true},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	err := ctx.RegisterExternalTypeLibrary(library)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("ParamArray Property Put registration error = %v, want ErrUnsupportedArgument", err)
	}
	if !strings.Contains(err.Error(), "cannot use its final ParamArray") {
		t.Fatalf("ParamArray Property Put error = %v, want explicit value-slot diagnostic", err)
	}
	host := &defaultAutomationCollection{}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("items(9) = 11")); err == nil {
		t.Fatal("expected unregistered ParamArray setter to be rejected")
	}
	if len(host.requests) != 0 {
		t.Fatalf("unsupported ParamArray setter dispatched %d times", len(host.requests))
	}
}

func TestExternalArgumentSlotsAreEvaluatedIntoFinalParameterOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	bound := &semantic.BoundExternalMember{
		TypeName: "IExternal",
		Member: typelib.Member{
			Name: "Combine", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long"},
				{Name: "second", Type: "Long"},
			},
		},
	}
	call, ok := parseExpressionForContext("Combine(second:=NextValue(), first:=NextValue())").(*ast.CallExpression)
	if !ok {
		t.Fatal("expected CallExpression")
	}
	slots, err := ctx.evaluateExternalArgumentSlots(call.Arguments, bound)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 2 {
		t.Fatalf("got %d parameter slots, want 2", len(slots))
	}
	first, err := slots[0].Value.(runtime.Variant).Int64()
	if err != nil || first != 2 {
		t.Fatalf("first parameter = %v, %v; want second source expression value 2", first, err)
	}
	second, err := slots[1].Value.(runtime.Variant).Int64()
	if err != nil || second != 1 {
		t.Fatalf("second parameter = %v, %v; want first source expression value 1", second, err)
	}
	if len(slots[0].SourceIndices) != 1 || slots[0].SourceIndices[0] != 1 ||
		len(slots[1].SourceIndices) != 1 || slots[1].SourceIndices[0] != 0 {
		t.Fatalf("unexpected final slot mapping: %#v / %#v", slots[0].SourceIndices, slots[1].SourceIndices)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := sequence.Int64(); err != nil || got != 2 {
		t.Fatalf("source expressions were not evaluated exactly once in order: sequence=%v, err=%v", sequence, err)
	}
}

func TestExternalArgumentPreflightRejectsMalformedCallsBeforeEvaluation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	bound := &semantic.BoundExternalMember{
		TypeName: "IExternal",
		Member: typelib.Member{
			Name: "Combine", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long"},
				{Name: "second", Type: "Long", Optional: true},
			},
		},
	}

	for _, source := range []string{
		"Combine(NextValue(), unknown:=1)",
		"Combine(first:=1, NextValue())",
		"Combine(first:=1, FIRST:=2)",
	} {
		t.Run(source, func(t *testing.T) {
			call, ok := parseExpressionForContext(source).(*ast.CallExpression)
			if !ok {
				t.Fatalf("expected CallExpression for %q", source)
			}
			if _, err := ctx.evaluateExternalArguments(call.Arguments, bound); err == nil {
				t.Fatalf("%s: expected structural argument error", source)
			}
			sequence, err := ctx.Resolve("sequence")
			if err != nil {
				t.Fatal(err)
			}
			got, err := sequence.Int64()
			if err != nil || got != 0 {
				t.Fatalf("%s evaluated a prior argument: sequence = %v, %v; want 0", source, sequence, err)
			}
		})
	}
}

func TestExternalIndexedSetterEvaluatesIndicesBeforeRHS(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-SETTER-EVAL-ORDER}", Version: "1.0", LCID: "0"},
		Name: "ExternalSetterEvaluationOrder",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &defaultAutomationCollection{}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextIndex", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextIndex = sequence"),
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("items(NextIndex()) = NextValue()")); err != nil {
		t.Fatalf("indexed external assignment: %v", err)
	}
	if len(host.requests) != 1 || len(host.requests[0].Arguments) != 2 {
		t.Fatalf("setter requests = %#v", host.requests)
	}
	index, _ := host.requests[0].Arguments[0].Value.Int64()
	value, _ := host.requests[0].Arguments[1].Value.Int64()
	if index != 1 || value != 2 {
		t.Fatalf("setter evaluation order: index=%d rhs=%d, want index=1 rhs=2", index, value)
	}
}

func TestExternalIndexedSetterPreflightRejectsBeforeIndexAndRHS(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-SETTER-PREFLIGHT}", Version: "1.0", LCID: "0"},
		Name: "ExternalSetterPreflight",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	for _, source := range []string{
		"items(unknown:=NextIndex()) = NextValue()",
		"items.Item(unknown:=NextIndex()) = NextValue()",
		"items(index:=NextIndex(), NextValue()) = 0",
		"items.Item(index:=NextIndex(), NextValue()) = 0",
		"items(index:=NextIndex(), INDEX:=NextValue()) = 0",
		"items.Item(index:=NextIndex(), INDEX:=NextValue()) = 0",
	} {
		t.Run(source, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
			host := &defaultAutomationCollection{}
			if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
			if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
			module := &ast.Module{Declarations: []ast.Declaration{
				procedure("NextIndex", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
					"sequence = sequence + 1\nNextIndex = sequence"),
				procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
					"sequence = sequence + 1\nNextValue = sequence"),
			}}
			if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
			if err := ctx.Execute(parseStatementsForContext(source)); err == nil {
				t.Fatal("expected unknown setter argument to be rejected")
			}
			sequence, err := ctx.Resolve("sequence")
			if err != nil { t.Fatal(err) }
			if got, _ := sequence.Int64(); got != 0 {
				t.Fatalf("index or RHS expression ran before preflight rejection: sequence=%v", sequence)
			}
			if len(host.requests) != 0 {
				t.Fatalf("invalid setter dispatched: %#v", host.requests)
			}
		})
	}
}

type failingDispatchHost struct {
	cause error
}

func (*failingDispatchHost) VBATypeName() string { return "IFailingDispatchWidget" }
func (host *failingDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if request.MemberName != "Refresh" || request.InvokeKind != runtime.DispatchInvokeMethod {
		return runtime.Variant{}, errors.New("unexpected dispatch request")
	}
	return runtime.Variant{}, host.cause
}

func TestExternalDispatchHostErrorFlowsThroughResumeNextAndErrObject(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{HOST-ERROR-RESUME-NEXT}", Version: "1.0", LCID: "0"},
		Name: "HostErrorResumeNext",
		Types: []typelib.Type{{
			Name: "IFailingDispatchWidget",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Refresh", Kind: typelib.MemberMethod,
				InvokeKind: typelib.InvokeMethod, DISPID: 27, HasDISPID: true,
			}},
		}},
	}
	diagnostic := errors.New("provider diagnostic detail")
	hostCause := runtime.NewHostError(
		0,
		"Office provider denied refresh",
		"Office.Widget.Refresh",
		"office-help.chm",
		270,
		errors.Join(fs.ErrPermission, diagnostic),
	)
	host := &failingDispatchHost{cause: hostCause}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register external type library: %v", err)
	}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil {
		t.Fatalf("declare host object: %v", err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error Resume Next\nwidget.Refresh\ncontinued = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should handle external dispatch HostError: %v", err)
	}
	if value, err := ctx.Evaluate(parseExpressionForContext("continued")); err != nil {
		t.Fatal(err)
	} else if got, _ := value.Int64(); got != 1 {
		t.Fatalf("continued = %v, want 1", value)
	}

	assertErrMetadata(t, ctx, 70, "Office provider denied refresh", "Office.Widget.Refresh")
	for member, want := range map[string]string{
		"HelpFile": "office-help.chm",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + member))
		if err != nil {
			t.Fatalf("read Err.%s: %v", member, err)
		}
		if got, _ := value.Text(); got != want {
			t.Errorf("Err.%s = %q, want %q", member, got, want)
		}
	}
	helpContext, err := ctx.Evaluate(parseExpressionForContext("Err.HelpContext"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := helpContext.Int64(); got != 270 {
		t.Errorf("Err.HelpContext = %v, want 270", helpContext)
	}
	if err := ctx.Execute(parseStatementsForContext("Err.Clear")); err != nil {
		t.Fatalf("Err.Clear: %v", err)
	}
	assertErrMetadata(t, ctx, 0, "", "")
}

type failingPropertyDispatchHost struct {
	requests []runtime.DispatchRequest
	cause error
}

func (*failingPropertyDispatchHost) VBATypeName() string { return "IFailingPropertyWidget" }
func (host *failingPropertyDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	return runtime.Variant{}, host.cause
}

func TestExternalPropertyGetAndPutErrorsFlowThroughResumeNext(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{HOST-PROPERTY-ERRORS}", Version: "1.0", LCID: "0"},
		Name: "HostPropertyErrors",
		Types: []typelib.Type{{
			Name: "IFailingPropertyWidget",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{
				{Name: "Caption", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, DISPID: 41, HasDISPID: true},
				{Name: "Caption", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, DISPID: 41, HasDISPID: true,
					Parameters: []typelib.Parameter{{Name: "rhs", Type: "String", Direction: typelib.DirectionIn}}},
				{Name: "Caption", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef, DISPID: 41, HasDISPID: true,
					Parameters: []typelib.Parameter{{Name: "rhs", Type: "Variant", Direction: typelib.DirectionIn}}},
			},
		}},
	}
	for _, tc := range []struct {
		name string
		source string
		kind runtime.DispatchInvokeKind
	}{
		{name: "property get", source: "On Error Resume Next\nobserved = widget.Caption\ncontinued = 1", kind: runtime.DispatchInvokePropertyGet},
		{name: "property let", source: "On Error Resume Next\nwidget.Caption = \"new caption\"\ncontinued = 1", kind: runtime.DispatchInvokePropertyPut},
		{name: "property set", source: "On Error Resume Next\nSet widget.Caption = target\ncontinued = 1", kind: runtime.DispatchInvokePropertyPutRef},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hostCause := runtime.NewHostError(
				438, "Property provider rejected operation", "Office.Widget.Caption", "widget-help.chm", 410,
				errors.New("property provider diagnostic"),
			)
			host := &failingPropertyDispatchHost{cause: hostCause}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
				t.Fatalf("register type library: %v", err)
			}
			if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("target", runtime.ObjectValue(&batchRegistrationHost{})); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("observed", runtime.String("")); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(tc.source)); err != nil {
				t.Fatalf("Resume Next should handle %s failure: %v", tc.name, err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("continued"))
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != 1 {
				t.Fatalf("continued = %v, want 1", value)
			}
			assertErrMetadata(t, ctx, 438, "Property provider rejected operation", "Office.Widget.Caption")
			if len(host.requests) != 1 {
				t.Fatalf("host received %d dispatch requests, want 1", len(host.requests))
			}
			if host.requests[0].InvokeKind != tc.kind || host.requests[0].MemberName != "Caption" ||
				host.requests[0].DISPID != 41 || !host.requests[0].HasDISPID {
				t.Fatalf("unexpected property dispatch request: %#v", host.requests[0])
			}
			helpFile, err := ctx.Evaluate(parseExpressionForContext("Err.HelpFile"))
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := helpFile.Text(); got != "widget-help.chm" {
				t.Errorf("Err.HelpFile = %q, want widget-help.chm", got)
			}
			helpContext, err := ctx.Evaluate(parseExpressionForContext("Err.HelpContext"))
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := helpContext.Int64(); got != 410 {
				t.Errorf("Err.HelpContext = %v, want 410", helpContext)
			}
		})
	}
}

// A HostError raised by an external dispatch call in a nested procedure must
// unwind an active middle-procedure handler and reach the inactive caller
// handler, preserving the original HostError metadata.
func TestNestedExternalDispatchErrorSkipsActiveMiddleHandler(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{NESTED-HOST-ERROR}", Version: "1.0", LCID: "0"},
		Name: "NestedHostError",
		Types: []typelib.Type{{Name: "IFailingDispatchWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, DISPID: 52, HasDISPID: true},
		}}},
	}
	host := &failingDispatchHost{cause: runtime.NewHostError(
		438, "Nested provider failure", "Office.Widget.Refresh", "nested-help.chm", 520,
		errors.New("nested provider diagnostic"),
	)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register type library: %v", err)
	}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	for name, initial := range map[string]runtime.Variant{
		"middleHandled": runtime.Long(0),
		"outerNumber": runtime.Long(0),
		"outerSource": runtime.String(""),
		"outerDescription": runtime.String(""),
		"outerHelpFile": runtime.String(""),
		"outerHelpContext": runtime.Long(0),
		"afterNestedCall": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "NestedExternalDispatchError", Declarations: []ast.Declaration{
		procedure("NestedDispatchLeaf", ast.SubProcedure, nil, nil, "widget.Refresh"),
		procedure("NestedDispatchMiddle", ast.SubProcedure, nil, nil,
			"On Error GoTo MiddleFailed\nErr.Raise 715, \"middle.initial\", \"middle initial failure\"\nExit Sub\nMiddleFailed:\nmiddleHandled = 1\nNestedDispatchLeaf\nResume Next"),
		procedure("NestedDispatchOuter", ast.SubProcedure, nil, nil,
			"On Error GoTo OuterFailed\nNestedDispatchMiddle\nafterNestedCall = 1\nExit Sub\nOuterFailed:\nouterNumber = Err.Number\nouterSource = Err.Source\nouterDescription = Err.Description\nouterHelpFile = Err.HelpFile\nouterHelpContext = Err.HelpContext\nResume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedures: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("NestedDispatchOuter")); err != nil {
		t.Fatalf("outer inactive handler should catch external HostError: %v", err)
	}
	for name, want := range map[string]int64{
		"middleHandled": 1,
		"outerNumber": 438,
		"afterNestedCall": 1,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Errorf("%s = %v, want %d", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"outerSource": "Office.Widget.Refresh",
		"outerDescription": "Nested provider failure",
		"outerHelpFile": "nested-help.chm",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Text(); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	helpContext, err := ctx.Evaluate(parseExpressionForContext("outerHelpContext"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := helpContext.Int64(); got != 520 {
		t.Errorf("outerHelpContext = %v, want 520", helpContext)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// When every caller handler is already active, a nested HostError must escape
// Execute instead of being consumed by a handler that cannot be re-entered.
func TestNestedExternalDispatchErrorWithoutAvailableCallerHandlerReturnsError(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{NESTED-UNHANDLED-HOST-ERROR}", Version: "1.0", LCID: "0"},
		Name: "NestedUnhandledHostError",
		Types: []typelib.Type{{Name: "IFailingDispatchWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, DISPID: 53, HasDISPID: true},
		}}},
	}
	providerSentinel := errors.New("unhandled nested provider diagnostic")
	hostCause := runtime.NewHostError(
		438, "Unhandled nested provider failure", "Office.Widget.Refresh", "unhandled-help.chm", 530,
		providerSentinel,
	)
	host := &failingDispatchHost{cause: hostCause}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register type library: %v", err)
	}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "NestedUnhandledExternalDispatchError", Declarations: []ast.Declaration{
		procedure("UnhandledDispatchLeaf", ast.SubProcedure, nil, nil, "widget.Refresh"),
		procedure("UnhandledDispatchMiddle", ast.SubProcedure, nil, nil,
			"On Error GoTo MiddleFailed\nErr.Raise 715, \"middle.initial\", \"middle initial failure\"\nExit Sub\nMiddleFailed:\nUnhandledDispatchLeaf\nResume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedures: %v", err)
	}
	err := ctx.Execute(parseStatementsForContext("UnhandledDispatchMiddle"))
	if err == nil {
		t.Fatal("expected nested HostError to escape when the only caller handler is active")
	}
	if !strings.Contains(err.Error(), "Unhandled nested provider failure") {
		t.Errorf("returned error = %v, want original HostError description", err)
	}
	var returnedHost *runtime.HostError
	if !errors.As(err, &returnedHost) {
		t.Fatalf("returned error chain does not expose original *runtime.HostError: %T %v", err, err)
	}
	if returnedHost.Number != 438 || returnedHost.Source != "Office.Widget.Refresh" ||
		returnedHost.HelpFile != "unhandled-help.chm" || returnedHost.HelpContext != 530 {
		t.Errorf("returned HostError metadata = %#v", returnedHost)
	}
	if !errors.Is(err, providerSentinel) {
		t.Error("returned error chain does not preserve the original provider diagnostic")
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// On Error GoTo 0 in a callee handler disables only that procedure's handler.
// A later external HostError must therefore continue to the caller's handler.
func TestNestedExternalDispatchAfterCalleeGoToZeroReachesCallerHandler(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{NESTED-GOTO-ZERO-HOST-ERROR}", Version: "1.0", LCID: "0"},
		Name: "NestedGoToZeroHostError",
		Types: []typelib.Type{{Name: "IFailingDispatchWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, DISPID: 54, HasDISPID: true},
		}}},
	}
	host := &failingDispatchHost{cause: runtime.NewHostError(
		438, "Host failure after GoTo 0", "Office.Widget.Refresh", "goto-zero-help.chm", 540,
		errors.New("provider failure after GoTo 0"),
	)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register type library: %v", err)
	}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	for name, initial := range map[string]runtime.Variant{
		"middleHandled": runtime.Long(0),
		"outerNumber": runtime.Long(0),
		"outerDescription": runtime.String(""),
		"outerHelpFile": runtime.String(""),
		"outerHelpContext": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "NestedGoToZeroExternalError", Declarations: []ast.Declaration{
		procedure("GoToZeroDispatchMiddle", ast.SubProcedure, nil, nil,
			"On Error GoTo MiddleFailed\nErr.Raise 715, \"middle.initial\", \"middle initial failure\"\nExit Sub\nMiddleFailed:\nmiddleHandled = 1\nOn Error GoTo 0\nwidget.Refresh\nResume Next"),
		procedure("GoToZeroDispatchOuter", ast.SubProcedure, nil, nil,
			"On Error GoTo OuterFailed\nGoToZeroDispatchMiddle\ncontinued = 1\nExit Sub\nOuterFailed:\nouterNumber = Err.Number\nouterDescription = Err.Description\nouterHelpFile = Err.HelpFile\nouterHelpContext = Err.HelpContext\nResume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedures: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("GoToZeroDispatchOuter")); err != nil {
		t.Fatalf("caller handler should receive HostError after callee GoTo 0: %v", err)
	}
	for name, want := range map[string]int64{
		"middleHandled": 1,
		"outerNumber": 438,
		"outerHelpContext": 540,
		"continued": 1,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Errorf("%s = %v, want %d", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"outerDescription": "Host failure after GoTo 0",
		"outerHelpFile": "goto-zero-help.chm",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Text(); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

type stableIndexedPropertyHost struct {
	value    runtime.Variant
	requests []runtime.DispatchRequest
}

func (*stableIndexedPropertyHost) VBATypeName() string { return "IStableIndexedWidget" }
func (host *stableIndexedPropertyHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	switch request.InvokeKind {
	case runtime.DispatchInvokePropertyGet:
		return host.value.Clone(), nil
	case runtime.DispatchInvokePropertyPut:
		if len(request.Arguments) < 2 {
			return runtime.Variant{}, errors.New("indexed Property Put is missing its index or value")
		}
		host.value = request.Arguments[len(request.Arguments)-1].Value.Clone()
		return runtime.Empty(), nil
	default:
		return runtime.Variant{}, errors.New("unexpected indexed property invocation")
	}
}

func stableIndexedPropertyLibrary() *typelib.Library {
	return &typelib.Library{
		Identity: typelib.Identity{GUID: "{STABLE-INDEXED-BYREF}", Version: "1.0", LCID: "0"},
		Name: "StableIndexedByRef",
		Types: []typelib.Type{{
			Name: "IStableIndexedWidget",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet,
					DefaultMember: true, DISPID: 0, HasDISPID: true, ReturnType: "Long",
					Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			},
		}},
	}
}

func TestExternalIndexedPropertyByRefFreezesNamedIndexAtResolution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(stableIndexedPropertyLibrary()); err != nil {
		t.Fatal(err)
	}
	host := &stableIndexedPropertyHost{value: runtime.Long(4)}
	if err := ctx.DeclareVariable("counter", runtime.Long(2)); err != nil {
		t.Fatal(err)
	}
	expression := parseExpressionForContext("widget.Item(counter)")
	call, ok := expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expression type = %T, want CallExpression", expression)
	}
	cell, handled, err := ctx.registeredExternalPropertyCell(host, "Item", call.Arguments)
	if err != nil || !handled {
		t.Fatalf("resolve named indexed property cell: handled=%v err=%v", handled, err)
	}
	if err := ctx.Execute(parseStatementsForContext("counter = 9")); err != nil {
		t.Fatal(err)
	}
	if _, err := cell.currentValue(); err != nil {
		t.Fatalf("read named indexed property: %v", err)
	}
	if err := cell.assignValue(runtime.Long(12), ast.LetAssignment); err != nil {
		t.Fatalf("write named indexed property: %v", err)
	}
	if len(host.requests) != 2 {
		t.Fatalf("dispatch count = %d, want getter and setter", len(host.requests))
	}
	for i, request := range host.requests {
		if got, _ := request.Arguments[0].Value.Int64(); got != 2 {
			t.Errorf("dispatch %d index = %v, want frozen index 2", i, request.Arguments[0].Value)
		}
	}
	if got, _ := host.value.Int64(); got != 12 {
		t.Fatalf("host property value = %v, want 12", host.value)
	}
}

func TestExternalIndexedDefaultPropertyByRefFreezesIndexAtResolution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(stableIndexedPropertyLibrary()); err != nil {
		t.Fatal(err)
	}
	host := &stableIndexedPropertyHost{value: runtime.Long(4)}
	if err := ctx.DeclareVariable("counter", runtime.Long(2)); err != nil {
		t.Fatal(err)
	}
	expression := parseExpressionForContext("widget(counter)")
	call, ok := expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expression type = %T, want CallExpression", expression)
	}
	cell, handled, err := ctx.registeredExternalDefaultPropertyCell(host, call.Arguments)
	if err != nil || !handled {
		t.Fatalf("resolve default indexed property cell: handled=%v err=%v", handled, err)
	}
	if err := ctx.Execute(parseStatementsForContext("counter = 9")); err != nil {
		t.Fatal(err)
	}
	if _, err := cell.currentValue(); err != nil {
		t.Fatalf("read default indexed property: %v", err)
	}
	if err := cell.assignValue(runtime.Long(15), ast.LetAssignment); err != nil {
		t.Fatalf("write default indexed property: %v", err)
	}
	if len(host.requests) != 2 {
		t.Fatalf("dispatch count = %d, want getter and setter", len(host.requests))
	}
	for i, request := range host.requests {
		if got, _ := request.Arguments[0].Value.Int64(); got != 2 {
			t.Errorf("dispatch %d index = %v, want frozen index 2", i, request.Arguments[0].Value)
		}
	}
	if got, _ := host.value.Int64(); got != 15 {
		t.Fatalf("host property value = %v, want 15", host.value)
	}
}

// panicExternalDispatchObject simulates a host automation object whose
// dispatch implementation panics instead of returning an error.
type panicExternalDispatchObject struct {
	panicValue any
}

func (*panicExternalDispatchObject) VBATypeName() string { return "IPanicDispatch" }
func (object *panicExternalDispatchObject) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	panic(object.panicValue)
}

// panicExternalPropertyObject provides the type name of the property-panic
// Type Library declarations so member lookup reaches the panicking dispatch.
type panicExternalPropertyObject struct {
	panicValue any
}

func (*panicExternalPropertyObject) VBATypeName() string { return "IPanicProperty" }
func (object *panicExternalPropertyObject) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	panic(object.panicValue)
}

func TestExternalDispatchContainsHostPanicAndPreservesErrorIdentity(t *testing.T) {
	panicCause := errors.New("host dispatch exploded")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-DISPATCH-PANIC}", Version: "1.0", LCID: "0"},
		Name: "ExternalDispatchPanic",
		Types: []typelib.Type{{
			Name: "IPanicDispatch",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	object := &panicExternalDispatchObject{panicValue: panicCause}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}

	_, err := ctx.Evaluate(parseExpressionForContext("widget.Ping()"))
	if !errors.Is(err, ErrExternalDispatchPanic) {
		t.Fatalf("dispatch error = %v, want ErrExternalDispatchPanic", err)
	}
	if !errors.Is(err, panicCause) {
		t.Fatalf("dispatch error = %v, want original panic cause to remain discoverable", err)
	}
	if !strings.Contains(err.Error(), "IPanicDispatch.Ping") || !strings.Contains(err.Error(), "method") {
		t.Fatalf("dispatch error = %v, want type/member and invocation context", err)
	}
}

func TestExternalDispatchContainsNonErrorHostPanic(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-DISPATCH-PANIC-VALUE}", Version: "1.0", LCID: "0"},
		Name: "ExternalDispatchPanicValue",
		Types: []typelib.Type{{
			Name: "IPanicDispatch",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	object := &panicExternalDispatchObject{panicValue: "host panic value"}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}

	_, err := ctx.Evaluate(parseExpressionForContext("widget.Ping()"))
	if !errors.Is(err, ErrExternalDispatchPanic) {
		t.Fatalf("dispatch error = %v, want ErrExternalDispatchPanic", err)
	}
	if !strings.Contains(err.Error(), "host panic value") {
		t.Fatalf("dispatch error = %v, want panic payload in diagnostic", err)
	}
	if !strings.Contains(err.Error(), "IPanicDispatch.Ping") || !strings.Contains(err.Error(), "method") {
		t.Fatalf("dispatch error = %v, want type/member and invocation context", err)
	}
}

func TestExternalPropertyGetContainsHostPanic(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-PROPERTY-GET-PANIC}", Version: "1.0", LCID: "0"},
		Name: "ExternalPropertyGetPanic",
		Types: []typelib.Type{{
			Name: "IPanicProperty",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Caption", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet,
				Parameters: []typelib.Parameter{},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(&panicExternalPropertyObject{panicValue: "getter panic"})); err != nil {
		t.Fatal(err)
	}

	_, err := ctx.Evaluate(parseExpressionForContext("widget.Caption"))
	if !errors.Is(err, ErrExternalDispatchPanic) {
		t.Fatalf("property getter error = %v, want ErrExternalDispatchPanic", err)
	}
	if !strings.Contains(err.Error(), "getter panic") {
		t.Fatalf("property getter error = %v, want panic payload", err)
	}
	if !strings.Contains(err.Error(), "IPanicProperty.Caption") || !strings.Contains(err.Error(), "property-get") {
		t.Fatalf("property getter error = %v, want type/member and invocation context", err)
	}
}

func TestExternalPropertyPutContainsHostPanic(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-PROPERTY-PUT-PANIC}", Version: "1.0", LCID: "0"},
		Name: "ExternalPropertyPutPanic",
		Types: []typelib.Type{{
			Name: "IPanicProperty",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Caption", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
				Parameters: []typelib.Parameter{{Name: "rhs", Type: "String"}},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(&panicExternalPropertyObject{panicValue: "setter panic"})); err != nil {
		t.Fatal(err)
	}

	err := ctx.Execute(parseStatementsForContext(`widget.Caption = "updated"`))
	if !errors.Is(err, ErrExternalDispatchPanic) {
		t.Fatalf("property setter error = %v, want ErrExternalDispatchPanic", err)
	}
	if !strings.Contains(err.Error(), "setter panic") {
		t.Fatalf("property setter error = %v, want panic payload", err)
	}
	if !strings.Contains(err.Error(), "IPanicProperty.Caption") || !strings.Contains(err.Error(), "property-put") {
		t.Fatalf("property setter error = %v, want type/member and invocation context", err)
	}
}

func TestExternalDispatchPanicFlowsIntoVBAErrState(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-DISPATCH-PANIC-ERR-STATE}", Version: "1.0", LCID: "0"},
		Name: "ExternalDispatchPanicErrState",
		Types: []typelib.Type{{
			Name: "IPanicDispatch",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(&panicExternalDispatchObject{panicValue: errors.New("host dispatch exploded")})); err != nil {
		t.Fatal(err)
	}
	for name, initial := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"widget.Ping\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"capturedNumber = Err.Number\n" +
			"capturedDescription = Err.Description\n" +
			"capturedSource = Err.Source\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("VBA handler should receive and handle external dispatch panic: %v", err)
	}

	number, err := ctx.Variables.Get("capturedNumber")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := number.Int64(); got == 0 {
		t.Fatalf("Err.Number captured as %v, want a non-zero VBA runtime error number", number)
	}
	description, err := ctx.Variables.Get("capturedDescription")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := description.Text(); !strings.Contains(got, "host dispatch exploded") || !strings.Contains(got, "IPanicDispatch.Ping") {
		t.Fatalf("Err.Description = %q, want host panic and external member context", got)
	}
	source, err := ctx.Variables.Get("capturedSource")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := source.Text(); got != "GoVBA" {
		t.Fatalf("Err.Source = %q, want default source GoVBA", got)
	}
}

type errorExternalDispatchObject struct {
	dispatchErr error
}

func (*errorExternalDispatchObject) VBATypeName() string { return "IErrorDispatch" }
func (object *errorExternalDispatchObject) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Variant{}, object.dispatchErr
}

func externalErrorDispatchLibrary() *typelib.Library {
	return &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-DISPATCH-ERROR-METADATA}", Version: "1.0", LCID: "0"},
		Name: "ExternalDispatchErrorMetadata",
		Types: []typelib.Type{{
			Name: "IErrorDispatch",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{},
			}},
		}},
	}
}

func TestExternalDispatchPreservesHostErrorMetadataInVBAErrState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(externalErrorDispatchLibrary()); err != nil {
		t.Fatal(err)
	}
	hostErr := runtime.NewHostError(
		4605, "Document is locked", "Office.Document.Save", "office-help.chm", 88,
		errors.New("backing document is locked"),
	)
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(&errorExternalDispatchObject{dispatchErr: hostErr})); err != nil {
		t.Fatal(err)
	}
	for name, initial := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource": runtime.String(""),
		"capturedHelpFile": runtime.String(""),
		"capturedHelpContext": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\nwidget.Ping\nGoTo Done\nHandler:\n" +
			"capturedNumber = Err.Number\n" +
			"capturedDescription = Err.Description\n" +
			"capturedSource = Err.Source\n" +
			"capturedHelpFile = Err.HelpFile\n" +
			"capturedHelpContext = Err.HelpContext\n" +
			"Resume Next\nDone:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("VBA handler should receive HostError: %v", err)
	}

	for name, want := range map[string]int64{
		"capturedNumber": 4605,
		"capturedHelpContext": 88,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Errorf("%s = %v, want %d", name, value, want)
		}
	}
	for name, want := range map[string]string{
		"capturedDescription": "Document is locked",
		"capturedSource": "Office.Document.Save",
		"capturedHelpFile": "office-help.chm",
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Text(); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestExternalDispatchMapsHRESULTIntoVBAErrState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(externalErrorDispatchLibrary()); err != nil {
		t.Fatal(err)
	}
	cause := errors.New("unknown Automation member")
	hresultErr := runtime.NewHRESULTError(int32(-2147352570), cause)
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(&errorExternalDispatchObject{dispatchErr: hresultErr})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedNumber", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedDescription", runtime.String("")); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\nwidget.Ping\nGoTo Done\nHandler:\n" +
			"capturedNumber = Err.Number\n" +
			"capturedDescription = Err.Description\n" +
			"Resume Next\nDone:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("VBA handler should receive HRESULT-mapped error: %v", err)
	}
	number, err := ctx.Variables.Get("capturedNumber")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := number.Int64(); got != 438 {
		t.Fatalf("Err.Number = %v, want 438 for DISP_E_UNKNOWNNAME", number)
	}
	// Err.Description is the canonical VBA text for 438, matching every other
	// HRESULT classification test (including TestExternalHRESULTErrorMapsIntoVBAHandler,
	// which routes the same bare-HRESULT shape through external dispatch). The
	// native Automation cause stays discoverable through the mapped error chain.
	description, err := ctx.Variables.Get("capturedDescription")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := description.Text(); got != "Object doesn't support this property or method" {
		t.Fatalf("Err.Description = %q, want canonical text for 438", got)
	}
	if mapped := MapExecutionError(hresultErr); !errors.Is(mapped, cause) {
		t.Fatalf("mapped HRESULT cause = %v, want original Automation cause retained", mapped)
	}
}

func TestExternalDispatchMapsAdditionalAutomationHRESULTsIntoVBAErrState(t *testing.T) {
	tests := []struct {
		name   string
		value  int32
		number int64
	}{
		{name: "COM interface unavailable", value: int32(-2147467262), number: 430},
		{name: "COM class not registered", value: int32(-2147221164), number: 429},
		{name: "unknown interface", value: int32(-2147352575), number: 430},
		{name: "bad variant type", value: int32(-2147352568), number: 458},
		{name: "Automation exception", value: int32(-2147352567), number: 440},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterExternalTypeLibrary(externalErrorDispatchLibrary()); err != nil {
				t.Fatal(err)
			}
			cause := errors.New("native Automation failure: " + test.name)
			hostErr := runtime.NewHRESULTError(test.value, cause)
			if err := ctx.DeclareVariable("widget", runtime.ObjectValue(&errorExternalDispatchObject{dispatchErr: hostErr})); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("capturedNumber", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("capturedDescription", runtime.String("")); err != nil {
				t.Fatal(err)
			}

			program := parseStatementsForContext(
				"On Error GoTo Handler\nwidget.Ping\nGoTo Done\nHandler:\n" +
					"capturedNumber = Err.Number\n" +
					"capturedDescription = Err.Description\n" +
					"Resume Next\nDone:",
			)
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("VBA handler should receive HRESULT error: %v", err)
			}
			number, err := ctx.Variables.Get("capturedNumber")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := number.Int64(); got != test.number {
				t.Fatalf("Err.Number = %v, want %d", number, test.number)
			}
			// Err.Description carries the canonical VBA text for the classified
			// number; the native Automation cause is the mapped error's cause.
			definition, ok := runtime.ErrorDefinitionFor(int(test.number))
			if !ok {
				t.Fatalf("no canonical definition for VBA error %d", test.number)
			}
			description, err := ctx.Variables.Get("capturedDescription")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := description.Text(); got != definition.Description {
				t.Fatalf("Err.Description = %q, want canonical %q", got, definition.Description)
			}
			if mapped := MapExecutionError(hostErr); !errors.Is(mapped, cause) {
				t.Fatalf("mapped %s cause = %v, want original automation cause retained", test.name, mapped)
			}
		})
	}
}

type aliasedByRefDispatchHost struct {
	observedAlias bool
}

func (*aliasedByRefDispatchHost) VBATypeName() string { return "IAliasedByRefWidget" }

func (host *aliasedByRefDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if request.MemberName != "Mutate" || len(request.Arguments) != 2 {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch request: %#v", request)
	}
	first, ok := request.Arguments[0].Reference.(runtime.DispatchReferenceIdentity)
	if !ok {
		return runtime.Variant{}, errors.New("first ByRef argument has no identity capability")
	}
	second, ok := request.Arguments[1].Reference.(runtime.DispatchReferenceIdentity)
	if !ok {
		return runtime.Variant{}, errors.New("second ByRef argument has no identity capability")
	}
	if first.DispatchReferenceIdentity() != second.DispatchReferenceIdentity() {
		return runtime.Variant{}, errors.New("same VBA variable was exposed as two different dispatch locations")
	}
	host.observedAlias = true
	if err := request.Arguments[0].Reference.Write(runtime.Long(10)); err != nil {
		return runtime.Variant{}, err
	}
	value, err := request.Arguments[1].Reference.Read()
	if err != nil {
		return runtime.Variant{}, err
	}
	if got, _ := value.Int64(); got != 10 {
		return runtime.Variant{}, fmt.Errorf("second alias read %v after first alias write, want 10", value)
	}
	if err := request.Arguments[1].Reference.Write(runtime.Long(20)); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Empty(), nil
}

func TestExternalDispatchPreservesAliasedByRefArgumentsEndToEnd(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-BYREF-ALIASES}", Version: "1.0", LCID: "0"},
		Name: "ExternalByRefAliases",
		Types: []typelib.Type{{
			Name: "IAliasedByRefWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{
					{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
					{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register external type library: %v", err)
	}
	host := &aliasedByRefDispatchHost{}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext("widget.Mutate counter, counter")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("invoke aliased ByRef parameters: %v", err)
	}
	if !host.observedAlias {
		t.Fatal("host adapter did not observe shared ByRef identity")
	}
	value, err := ctx.Variables.Get("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 20 {
		t.Fatalf("counter after aliased external dispatch = %v, want 20", value)
	}
}


type mutatingFailureDispatchHost struct {
	cause error
	panicAfterWrite bool
}

func (*mutatingFailureDispatchHost) VBATypeName() string { return "IMutatingFailureWidget" }

func (host *mutatingFailureDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if request.MemberName != "Mutate" || len(request.Arguments) != 1 {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch request: %#v", request)
	}
	reference := request.Arguments[0].Reference
	if reference == nil {
		return runtime.Variant{}, errors.New("ByRef argument reference is missing")
	}
	if err := reference.Write(runtime.Long(99)); err != nil {
		return runtime.Variant{}, err
	}
	if host.panicAfterWrite {
		panic(host.cause)
	}
	return runtime.Variant{}, host.cause
}

func TestExternalDispatchByRefWritesRemainVisibleAfterHostFailure(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-BYREF-FAILURE-WRITE}", Version: "1.0", LCID: "0"},
		Name: "ExternalByRefFailureWrite",
		Types: []typelib.Type{{
			Name: "IMutatingFailureWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{{
					Name: "value", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true,
				}},
			}},
		}},
	}
	for _, tc := range []struct {
		name string
		panicAfterWrite bool
	}{
		{name: "returned error"},
		{name: "panic", panicAfterWrite: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := &mutatingFailureDispatchHost{
				cause: errors.New("host failed after mutating ByRef"),
				panicAfterWrite: tc.panicAfterWrite,
			}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
				t.Fatalf("register type library: %v", err)
			}
			if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("value", runtime.Long(1)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			program := parseStatementsForContext(
				"On Error Resume Next\nwidget.Mutate value\ncontinued = 1",
			)
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("Resume Next should handle host failure: %v", err)
			}
			value, err := ctx.Variables.Get("value")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != 99 {
				t.Fatalf("ByRef value after host %s = %v, want 99", tc.name, value)
			}
			continued, err := ctx.Variables.Get("continued")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := continued.Int64(); got != 1 {
				t.Fatalf("execution did not continue after host %s: %v", tc.name, continued)
			}
			number, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := number.Int64(); got <= 0 {
				t.Fatalf("Err.Number after host %s = %v, want a nonzero runtime error", tc.name, number)
			}
			description, err := ctx.Evaluate(parseExpressionForContext("Err.Description"))
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := description.Text(); !strings.Contains(got, "host failed after mutating ByRef") {
				t.Fatalf("Err.Description after host %s = %q, want original failure detail", tc.name, got)
			}
		})
	}
}


type writeOnlyPropertyHost struct {
	requests []runtime.DispatchRequest
}

func (*writeOnlyPropertyHost) VBATypeName() string { return "IWriteOnlyProperty" }
func (host *writeOnlyPropertyHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	return runtime.Empty(), nil
}

func TestExternalNamedWriteOnlyPropertyUsesMatchingSetterWithoutGetter(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{NAMED-WRITE-ONLY}", Version: "1.0", LCID: "0"},
		Name: "NamedWriteOnlyAutomation",
		Types: []typelib.Type{
			{Name: "IChild", Kind: typelib.KindDispatch},
			{Name: "IWriteOnlyProperty", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Count", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					Parameters: []typelib.Parameter{{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn}}},
				{Name: "Child", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
					Parameters: []typelib.Parameter{{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn}}},
			}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register write-only properties: %v", err)
	}
	host := &writeOnlyPropertyHost{}
	child := &defaultAutomationItem{id: "named-write-only"}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(child)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("widget.Count = 23")); err != nil {
		t.Fatalf("assign write-only Property Let: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set widget.Child = child")); err != nil {
		t.Fatalf("assign write-only Property Set: %v", err)
	}
	if len(host.requests) != 2 {
		t.Fatalf("dispatch count = %d, want 2", len(host.requests))
	}
	if host.requests[0].MemberName != "Count" || host.requests[0].InvokeKind != runtime.DispatchInvokePropertyPut {
		t.Fatalf("Property Let dispatch = %#v", host.requests[0])
	}
	if got, _ := host.requests[0].Arguments[0].Value.Int64(); got != 23 {
		t.Fatalf("Property Let value = %v, want 23", host.requests[0].Arguments[0].Value)
	}
	if host.requests[1].MemberName != "Child" || host.requests[1].InvokeKind != runtime.DispatchInvokePropertyPutRef {
		t.Fatalf("Property Set dispatch = %#v", host.requests[1])
	}
	got, err := host.requests[1].Arguments[0].Value.Object()
	if err != nil || got != child {
		t.Fatalf("Property Set object identity = %p, err=%v; want %p", got, err, child)
	}
}


func TestExternalNamedIndexedSetterBindsNamedAndOptionalArguments(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{NAMED-INDEXED-OPTIONAL-SETTER}", Version: "1.0", LCID: "0"},
		Name: "NamedIndexedOptionalSetter",
		Types: []typelib.Type{{Name: "IWriteOnlyProperty", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
				Parameters: []typelib.Parameter{
					{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
					{Name: "locale", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
					{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
				}},
		}}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &writeOnlyPropertyHost{}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }

	for _, source := range []string{
		"widget.Item(index:=9) = 11",
		"widget.Item(10) = 12",
	} {
		if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
			t.Fatalf("execute %q: %v", source, err)
		}
	}
	if len(host.requests) != 2 { t.Fatalf("dispatch count = %d, want 2", len(host.requests)) }
	for i, want := range []struct{ index, value int64 }{{9, 11}, {10, 12}} {
		request := host.requests[i]
		if request.MemberName != "Item" || request.InvokeKind != runtime.DispatchInvokePropertyPut || len(request.Arguments) != 3 {
			t.Fatalf("dispatch %d = %#v", i, request)
		}
		if got, _ := request.Arguments[0].Value.Int64(); got != want.index {
			t.Fatalf("dispatch %d index = %d, want %d", i, got, want.index)
		}
		if request.Arguments[1].Value.Kind() != runtime.MissingKind {
			t.Fatalf("dispatch %d omitted Optional locale kind = %s, want Missing", i, request.Arguments[1].Value.Kind())
		}
		if got, _ := request.Arguments[2].Value.Int64(); got != want.value {
			t.Fatalf("dispatch %d assigned value = %d, want %d", i, got, want.value)
		}
	}
}


func TestExternalNamedIndexedPutRefBindsNamedAndOptionalArguments(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{NAMED-INDEXED-PUTREF-OPTIONAL}", Version: "1.0", LCID: "0"},
		Name: "NamedIndexedPutRefOptional",
		Types: []typelib.Type{
			{Name: "IChild", Kind: typelib.KindDispatch},
			{Name: "IWriteOnlyProperty", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "ChildAt", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "locale", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
						{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn},
					}},
			}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &writeOnlyPropertyHost{}
	child := &defaultAutomationItem{id: "indexed-putref"}
	if err := ctx.DeclareVariable("widget", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(child)); err != nil { t.Fatal(err) }

	for _, source := range []string{
		"Set widget.ChildAt(index:=9) = child",
		"Set widget.ChildAt(10) = child",
	} {
		if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
			t.Fatalf("execute %q: %v", source, err)
		}
	}
	if len(host.requests) != 2 { t.Fatalf("dispatch count = %d, want 2", len(host.requests)) }
	for i, wantIndex := range []int64{9, 10} {
		request := host.requests[i]
		if request.MemberName != "ChildAt" || request.InvokeKind != runtime.DispatchInvokePropertyPutRef || len(request.Arguments) != 3 {
			t.Fatalf("dispatch %d = %#v", i, request)
		}
		if got, _ := request.Arguments[0].Value.Int64(); got != wantIndex {
			t.Fatalf("dispatch %d index = %d, want %d", i, got, wantIndex)
		}
		if request.Arguments[1].Value.Kind() != runtime.MissingKind {
			t.Fatalf("dispatch %d omitted Optional locale kind = %s, want Missing", i, request.Arguments[1].Value.Kind())
		}
		got, err := request.Arguments[2].Value.Object()
		if err != nil || got != child {
			t.Fatalf("dispatch %d assigned object = %p, err=%v; want %p", i, got, err, child)
		}
	}
}


func TestExternalDefaultMultiIndexPutAndPutRefPreserveDeclaredSlotOrder(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-MULTI-INDEX-SETTERS}", Version: "1.0", LCID: "0"},
		Name: "DefaultMultiIndexSetters",
		Types: []typelib.Type{
			{Name: "IChild", Kind: typelib.KindDispatch},
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &defaultAutomationCollection{}
	child := &defaultAutomationItem{id: "multi-index-child"}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(child)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("items(column:=3, row:=2) = 99")); err != nil {
		t.Fatalf("multi-index Property Put: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set items(column:=5, row:=4) = child")); err != nil {
		t.Fatalf("multi-index Property PutRef: %v", err)
	}
	if len(host.requests) != 2 { t.Fatalf("dispatch count = %d, want 2", len(host.requests)) }
	for i, want := range []struct{ kind runtime.DispatchInvokeKind; row, column int64 }{
		{runtime.DispatchInvokePropertyPut, 2, 3},
		{runtime.DispatchInvokePropertyPutRef, 4, 5},
	} {
		request := host.requests[i]
		if request.MemberName != "Item" || request.InvokeKind != want.kind || len(request.Arguments) != 3 {
			t.Fatalf("dispatch %d = %#v", i, request)
		}
		if got, _ := request.Arguments[0].Value.Int64(); got != want.row {
			t.Fatalf("dispatch %d row = %d, want %d", i, got, want.row)
		}
		if got, _ := request.Arguments[1].Value.Int64(); got != want.column {
			t.Fatalf("dispatch %d column = %d, want %d", i, got, want.column)
		}
		if i == 0 {
			if got, _ := request.Arguments[2].Value.Int64(); got != 99 {
				t.Fatalf("Property Put RHS = %d, want 99", got)
			}
		} else {
			got, err := request.Arguments[2].Value.Object()
			if err != nil || got != child {
				t.Fatalf("Property PutRef RHS = %p, err=%v; want %p", got, err, child)
			}
		}
	}
}


type multiIndexByRefSetterHost struct {
	requests []runtime.DispatchRequest
}

func (*multiIndexByRefSetterHost) VBATypeName() string { return "Collection" }
func (host *multiIndexByRefSetterHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	if len(request.Arguments) >= 2 {
		if ref := request.Arguments[0].Reference; ref != nil {
			if err := ref.Write(runtime.Long(21)); err != nil { return runtime.Variant{}, err }
		}
		if ref := request.Arguments[1].Reference; ref != nil {
			if err := ref.Write(runtime.Long(31)); err != nil { return runtime.Variant{}, err }
		}
	}
	return runtime.Empty(), nil
}

func TestExternalDefaultMultiIndexByRefArgumentsWriteBack(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-MULTI-BYREF-INDEX}", Version: "1.0", LCID: "0"},
		Name: "DefaultMultiByRefIndexAutomation",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "row", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
						{Name: "column", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &multiIndexByRefSetterHost{}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("rowIndex", runtime.Long(2)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("columnIndex", runtime.Long(3)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("items(column:=columnIndex, row:=rowIndex) = 99")); err != nil {
		t.Fatalf("assign multi-index property with ByRef indices: %v", err)
	}
	if len(host.requests) != 1 { t.Fatalf("dispatch count = %d, want 1", len(host.requests)) }
	request := host.requests[0]
	if request.InvokeKind != runtime.DispatchInvokePropertyPut || len(request.Arguments) != 3 {
		t.Fatalf("multi-index ByRef setter dispatch = %#v", request)
	}
	for i, want := range []int64{2, 3} {
		argument := request.Arguments[i]
		if !argument.ByReference || argument.Reference == nil {
			t.Errorf("index argument %d lost ByRef metadata: %#v", i, argument)
		}
		if got, _ := argument.Value.Int64(); got != want {
			t.Errorf("initial index argument %d = %d, want %d", i, got, want)
		}
	}
	for _, item := range []struct{name string; want int64}{{"rowIndex", 21}, {"columnIndex", 31}} {
		got, err := ctx.Variables.Get(item.name)
		if err != nil { t.Fatal(err) }
		if value, _ := got.Int64(); value != item.want {
			t.Errorf("%s after Host ByRef write-back = %v, want %d", item.name, got, item.want)
		}
	}
	if got, _ := request.Arguments[2].Value.Int64(); got != 99 {
		t.Fatalf("assigned value = %d, want 99", got)
	}
}


func TestExternalMultiIndexSetterEvaluatesNamedIndicesOnceInSourceOrderBeforeRHS(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-MULTI-INDEX-EVAL-ORDER}", Version: "1.0", LCID: "0"},
		Name: "ExternalMultiIndexEvaluationOrder",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &defaultAutomationCollection{}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextColumn", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextColumn = sequence"),
		procedure("NextRow", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextRow = sequence"),
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("items(column:=NextColumn(), row:=NextRow()) = NextValue()")); err != nil {
		t.Fatalf("multi-index external assignment: %v", err)
	}
	if len(host.requests) != 1 || len(host.requests[0].Arguments) != 3 {
		t.Fatalf("setter requests = %#v", host.requests)
	}
	request := host.requests[0]
	// Expressions run in source order (column, row, RHS), while the Host
	// receives values in the TypeLib declaration order (row, column, RHS).
	for i, want := range []int64{2, 1, 3} {
		got, err := request.Arguments[i].Value.Int64()
		if err != nil || got != want {
			t.Errorf("dispatch argument %d = %v, err=%v; want %d", i, request.Arguments[i].Value, err, want)
		}
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil { t.Fatal(err) }
	if got, _ := sequence.Int64(); got != 3 {
		t.Fatalf("source expressions evaluated %v times, want exactly 3", sequence)
	}
}


func TestExternalMultiIndexSetterPreflightRejectsBeforeAllSideEffects(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-MULTI-INDEX-PREFLIGHT}", Version: "1.0", LCID: "0"},
		Name: "ExternalMultiIndexPreflight",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	for _, source := range []string{
		"items(row:=NextRow(), unknown:=NextColumn()) = NextValue()",
		"items(row:=NextRow(), NextColumn()) = NextValue()",
		"items(row:=NextRow(), ROW:=NextColumn()) = NextValue()",
		"items(column:=NextColumn(), row:=NextRow(), row:=NextValue()) = 0",
	} {
		t.Run(source, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
			host := &defaultAutomationCollection{}
			if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
			if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
			module := &ast.Module{Declarations: []ast.Declaration{
				procedure("NextRow", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
					"sequence = sequence + 1\nNextRow = sequence"),
				procedure("NextColumn", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
					"sequence = sequence + 1\nNextColumn = sequence"),
				procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
					"sequence = sequence + 1\nNextValue = sequence"),
			}}
			if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
			if err := ctx.Execute(parseStatementsForContext(source)); err == nil {
				t.Fatal("expected malformed multi-index setter call to be rejected")
			}
			sequence, err := ctx.Resolve("sequence")
			if err != nil { t.Fatal(err) }
			if got, _ := sequence.Int64(); got != 0 {
				t.Fatalf("malformed call evaluated an index or RHS expression: sequence=%v, want 0", sequence)
			}
			if len(host.requests) != 0 {
				t.Fatalf("malformed call reached Host dispatch: %#v", host.requests)
			}
		})
	}
}


func TestExternalMultiIndexSetterMixedByRefAndValueArguments(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-MIXED-BYREF-INDEX}", Version: "1.0", LCID: "0"},
		Name: "ExternalMixedByRefIndex",
		Types: []typelib.Type{
			{Name: "ICollection", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					DefaultMember: true, DISPID: 0, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "row", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
						{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "Collection", Kind: typelib.KindCoClass, DefaultInterface: "ICollection"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &multiIndexByRefSetterHost{}
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("rowIndex", runtime.Long(2)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextColumn", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextColumn = sequence"),
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("items(row:=rowIndex, column:=NextColumn()) = NextValue()")); err != nil {
		t.Fatalf("mixed ByRef/value multi-index assignment: %v", err)
	}
	if len(host.requests) != 1 { t.Fatalf("dispatch count = %d, want 1", len(host.requests)) }
	request := host.requests[0]
	if len(request.Arguments) != 3 { t.Fatalf("dispatch arguments = %#v", request.Arguments) }
	if !request.Arguments[0].ByReference || request.Arguments[0].Reference == nil {
		t.Fatalf("ByRef row argument lost its reference: %#v", request.Arguments[0])
	}
	if request.Arguments[1].ByReference || request.Arguments[1].Reference != nil {
		t.Fatalf("ordinary column argument unexpectedly became ByRef: %#v", request.Arguments[1])
	}
	if got, _ := request.Arguments[1].Value.Int64(); got != 1 {
		t.Fatalf("column expression value = %d, want 1", got)
	}
	if got, _ := request.Arguments[2].Value.Int64(); got != 2 {
		t.Fatalf("RHS expression value = %d, want 2", got)
	}
	row, err := ctx.Variables.Get("rowIndex")
	if err != nil { t.Fatal(err) }
	if got, _ := row.Int64(); got != 21 {
		t.Fatalf("ByRef row index after Host write-back = %v, want 21", row)
	}
	sequence, err := ctx.Variables.Get("sequence")
	if err != nil { t.Fatal(err) }
	if got, _ := sequence.Int64(); got != 2 {
		t.Fatalf("ordinary index and RHS evaluation count = %v, want 2", sequence)
	}
}


type chainedAutomationRoot struct {
	document *chainedAutomationDocument
	requests []runtime.DispatchRequest
}

func (*chainedAutomationRoot) VBATypeName() string { return "IChainedRoot" }

func (host *chainedAutomationRoot) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	if request.MemberName == "Document" && request.InvokeKind == runtime.DispatchInvokePropertyGet {
		return runtime.ObjectValue(host.document), nil
	}
	return runtime.Variant{}, fmt.Errorf("unexpected root dispatch %s/%s", request.MemberName, request.InvokeKind)
}

type chainedAutomationDocument struct {
	requests []runtime.DispatchRequest
}

func (*chainedAutomationDocument) VBATypeName() string { return "IChainedDocument" }

func (host *chainedAutomationDocument) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	if request.MemberName == "Item" && request.InvokeKind == runtime.DispatchInvokePropertyGet {
		return runtime.Long(21), nil
	}
	if request.MemberName == "Item" && request.InvokeKind == runtime.DispatchInvokePropertyPut {
		return runtime.Empty(), nil
	}
	return runtime.Variant{}, fmt.Errorf("unexpected document dispatch %s/%s", request.MemberName, request.InvokeKind)
}

func TestChainedExternalObjectIndexedPropertyAssignment(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{CHAINED-EXTERNAL-PROPERTY}", Version: "1.0", LCID: "0"},
		Name: "ChainedExternalProperty",
		Types: []typelib.Type{
			{
				Name: "IChainedRoot", Kind: typelib.KindDispatch,
				Members: []typelib.Member{{
					Name: "Document", Kind: typelib.MemberProperty,
					InvokeKind: typelib.InvokePropertyGet, ReturnType: "Object",
				}},
			},
			{
				Name: "IChainedDocument", Kind: typelib.KindDispatch,
				Members: []typelib.Member{
					{
						Name: "Item", Kind: typelib.MemberProperty,
						InvokeKind: typelib.InvokePropertyGet, ReturnType: "Long",
						Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}},
					},
					{
						Name: "Item", Kind: typelib.MemberProperty,
						InvokeKind: typelib.InvokePropertyPut,
						Parameters: []typelib.Parameter{
							{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
							{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
						},
					},
				},
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register chained Automation library: %v", err)
	}
	document := &chainedAutomationDocument{}
	root := &chainedAutomationRoot{document: document}
	if err := ctx.DeclareVariable("application", runtime.ObjectValue(root)); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("application.Document.Item(2)"))
	if err != nil {
		t.Fatalf("read chained indexed property: %v", err)
	}
	if got, _ := value.Int64(); got != 21 {
		t.Fatalf("chained property get = %v, want 21", value)
	}

	if err := ctx.Execute(parseStatementsForContext("application.Document.Item(3) = 99")); err != nil {
		t.Fatalf("assign chained indexed property: %v", err)
	}
	if len(document.requests) != 2 {
		t.Fatalf("document dispatch count = %d, want getter + setter", len(document.requests))
	}
	setter := document.requests[1]
	if setter.MemberName != "Item" || setter.InvokeKind != runtime.DispatchInvokePropertyPut || len(setter.Arguments) != 2 {
		t.Fatalf("chained property setter = %#v", setter)
	}
	if got, _ := setter.Arguments[0].Value.Int64(); got != 3 {
		t.Fatalf("chained property index = %v, want 3", setter.Arguments[0].Value)
	}
	if got, _ := setter.Arguments[1].Value.Int64(); got != 99 {
		t.Fatalf("chained property value = %v, want 99", setter.Arguments[1].Value)
	}
	if len(root.requests) != 2 {
		t.Fatalf("root Document getter count = %d, want one for read and one for assignment", len(root.requests))
	}
}


type chainedAutomationObjectDocument struct {
	requests []runtime.DispatchRequest
	assigned runtime.Variant
}

func (*chainedAutomationObjectDocument) VBATypeName() string { return "IChainedObjectDocument" }

func (host *chainedAutomationObjectDocument) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	switch request.InvokeKind {
	case runtime.DispatchInvokePropertyGet:
		return host.assigned.Clone(), nil
	case runtime.DispatchInvokePropertyPutRef:
		if len(request.Arguments) != 2 {
			return runtime.Variant{}, fmt.Errorf("Property PutRef received %d arguments, want 2", len(request.Arguments))
		}
		host.assigned = request.Arguments[1].Value.Clone()
		return runtime.Empty(), nil
	default:
		return runtime.Variant{}, fmt.Errorf("unexpected object document dispatch %s/%s", request.MemberName, request.InvokeKind)
	}
}

type chainedAutomationObjectRoot struct {
	document *chainedAutomationObjectDocument
	requests []runtime.DispatchRequest
}

func (*chainedAutomationObjectRoot) VBATypeName() string { return "IChainedObjectRoot" }

func (host *chainedAutomationObjectRoot) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	if request.MemberName == "Document" && request.InvokeKind == runtime.DispatchInvokePropertyGet {
		return runtime.ObjectValue(host.document), nil
	}
	return runtime.Variant{}, fmt.Errorf("unexpected object root dispatch %s/%s", request.MemberName, request.InvokeKind)
}

func TestChainedExternalObjectPropertySetUsesPutRef(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{CHAINED-EXTERNAL-PUTREF}", Version: "1.0", LCID: "0"},
		Name: "ChainedExternalPutRef",
		Types: []typelib.Type{
			{Name: "IChainedObjectRoot", Kind: typelib.KindDispatch, Members: []typelib.Member{{
				Name: "Document", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Object",
			}}},
			{Name: "IChainedObjectDocument", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Object",
					Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn},
					}},
			}},
			{Name: "IChainedObject", Kind: typelib.KindDispatch},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register chained PutRef library: %v", err)
	}
	child := &defaultAutomationItem{id: "chained-object-identity"}
	document := &chainedAutomationObjectDocument{assigned: runtime.ObjectValue(child)}
	root := &chainedAutomationObjectRoot{document: document}
	if err := ctx.DeclareVariable("application", runtime.ObjectValue(root)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(child)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set application.Document.Item(3) = child")); err != nil {
		t.Fatalf("chained Property Set: %v", err)
	}
	if len(root.requests) != 1 || root.requests[0].MemberName != "Document" {
		t.Fatalf("root Document getter dispatches = %#v, want one getter", root.requests)
	}
	if len(document.requests) != 1 {
		t.Fatalf("document dispatch count = %d, want one PutRef", len(document.requests))
	}
	request := document.requests[0]
	if request.MemberName != "Item" || request.InvokeKind != runtime.DispatchInvokePropertyPutRef || len(request.Arguments) != 2 {
		t.Fatalf("chained Property Set dispatch = %#v", request)
	}
	if got, _ := request.Arguments[0].Value.Int64(); got != 3 {
		t.Fatalf("chained Property Set index = %v, want 3", request.Arguments[0].Value)
	}
	assignedObject, err := document.assigned.Object()
	if err != nil {
		t.Fatalf("chained Property Set value is not an object: %v", err)
	}
	if assignedObject != child {
		t.Fatalf("chained Property Set changed object identity: got %p, want %p", assignedObject, child)
	}

	if err := ctx.Execute(parseStatementsForContext("Set application.Document.Item(4) = Nothing")); err != nil {
		t.Fatalf("chained Property Set Nothing: %v", err)
	}
	if len(document.requests) != 2 || document.requests[1].InvokeKind != runtime.DispatchInvokePropertyPutRef {
		t.Fatalf("chained Nothing assignment did not use PutRef: %#v", document.requests)
	}
	if document.assigned.Kind() != runtime.NothingKind {
		t.Fatalf("chained Property Set Nothing stored %s, want Nothing", document.assigned.Kind())
	}
}


type chainedByRefAutomationDocument struct {
	requests []runtime.DispatchRequest
	value int64
}

func (*chainedByRefAutomationDocument) VBATypeName() string { return "IChainedByRefDocument" }

func (host *chainedByRefAutomationDocument) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	switch request.InvokeKind {
	case runtime.DispatchInvokePropertyGet:
		return runtime.Long(int32(host.value)), nil
	case runtime.DispatchInvokePropertyPut:
		if len(request.Arguments) != 2 {
			return runtime.Variant{}, fmt.Errorf("Item Property Put received %d arguments, want 2", len(request.Arguments))
		}
		value, err := request.Arguments[1].Value.Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
		host.value = value
		return runtime.Empty(), nil
	default:
		return runtime.Variant{}, fmt.Errorf("unexpected document dispatch %s/%s", request.MemberName, request.InvokeKind)
	}
}

type chainedByRefAutomationRoot struct {
	document       *chainedByRefAutomationDocument
	requests       []runtime.DispatchRequest
	aliasObserved  bool
}

func (*chainedByRefAutomationRoot) VBATypeName() string { return "IChainedByRefRoot" }

func (host *chainedByRefAutomationRoot) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.requests = append(host.requests, request)
	if request.MemberName == "Document" && request.InvokeKind == runtime.DispatchInvokePropertyGet {
		return runtime.ObjectValue(host.document), nil
	}
	if request.MemberName == "UpdateValue" && request.InvokeKind == runtime.DispatchInvokeMethod {
		if len(request.Arguments) != 1 || request.Arguments[0].Reference == nil {
			return runtime.Variant{}, fmt.Errorf("UpdateValue requires one ByRef argument")
		}
		before, err := request.Arguments[0].Reference.Read()
		if err != nil {
			return runtime.Variant{}, err
		}
		if got, _ := before.Int64(); got != host.document.value {
			return runtime.Variant{}, fmt.Errorf("ByRef input = %v, want current Item value %d", before, host.document.value)
		}
		if err := request.Arguments[0].Reference.Write(runtime.Long(88)); err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Empty(), nil
	}
	if request.MemberName == "UpdateMixed" && request.InvokeKind == runtime.DispatchInvokeMethod {
		if len(request.Arguments) != 2 || request.Arguments[0].Reference == nil || request.Arguments[1].Reference != nil {
			return runtime.Variant{}, fmt.Errorf("UpdateMixed requires one ByRef and one ByVal argument")
		}
		before, err := request.Arguments[1].Value.Int64()
		if err != nil || before != host.document.value {
			return runtime.Variant{}, fmt.Errorf("ByVal snapshot = %v, want initial property value %d", request.Arguments[1].Value, host.document.value)
		}
		if err := request.Arguments[0].Reference.Write(runtime.Long(77)); err != nil {
			return runtime.Variant{}, err
		}
		after, err := request.Arguments[1].Value.Int64()
		if err != nil || after != before {
			return runtime.Variant{}, fmt.Errorf("ByVal snapshot changed after ByRef write: %v, want %d", request.Arguments[1].Value, before)
		}
		return runtime.Empty(), nil
	}
	if request.MemberName == "UpdatePair" && request.InvokeKind == runtime.DispatchInvokeMethod {
		if len(request.Arguments) != 2 || request.Arguments[0].Reference == nil || request.Arguments[1].Reference == nil {
			return runtime.Variant{}, fmt.Errorf("UpdatePair requires two ByRef arguments")
		}
		first, ok := request.Arguments[0].Reference.(runtime.DispatchReferenceIdentity)
		if !ok {
			return runtime.Variant{}, fmt.Errorf("first property reference has no identity capability")
		}
		second, ok := request.Arguments[1].Reference.(runtime.DispatchReferenceIdentity)
		if !ok {
			return runtime.Variant{}, fmt.Errorf("second property reference has no identity capability")
		}
		if first.DispatchReferenceIdentity() != second.DispatchReferenceIdentity() {
			return runtime.Variant{}, fmt.Errorf("same chained property exposed as distinct ByRef locations")
		}
		host.aliasObserved = true
		if err := request.Arguments[0].Reference.Write(runtime.Long(55)); err != nil {
			return runtime.Variant{}, err
		}
		value, err := request.Arguments[1].Reference.Read()
		if err != nil {
			return runtime.Variant{}, err
		}
		if got, _ := value.Int64(); got != 55 {
			return runtime.Variant{}, fmt.Errorf("second property alias read %v after first write, want 55", value)
		}
		if err := request.Arguments[1].Reference.Write(runtime.Long(66)); err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Empty(), nil
	}
	return runtime.Variant{}, fmt.Errorf("unexpected root dispatch %s/%s", request.MemberName, request.InvokeKind)
}

func TestChainedExternalIndexedPropertyForwardsByRefWriteBack(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{CHAINED-EXTERNAL-BYREF}", Version: "1.0", LCID: "0"},
		Name: "ChainedExternalByRef",
		Types: []typelib.Type{
			{Name: "IChainedByRefRoot", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Document", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Object"},
				{Name: "UpdateValue", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
					{Name: "target", Type: "Long", ByReference: true, Direction: typelib.DirectionInOut},
				}},
			}},
			{Name: "IChainedByRefDocument", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Long",
					Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register chained ByRef library: %v", err)
	}
	document := &chainedByRefAutomationDocument{value: 21}
	root := &chainedByRefAutomationRoot{document: document}
	if err := ctx.DeclareVariable("application", runtime.ObjectValue(root)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(3)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("application.UpdateValue(application.Document.Item(indexValue))")); err != nil {
		t.Fatalf("invoke external method with chained property ByRef: %v", err)
	}
	if len(root.requests) != 2 || root.requests[0].MemberName != "Document" || root.requests[1].MemberName != "UpdateValue" {
		t.Fatalf("root dispatch sequence = %#v, want Document Get then UpdateValue", root.requests)
	}
	// The indexed property is read once to initialize the ByRef proxy.
	// The host's subsequent reference read observes that captured snapshot;
	// only the final write-back crosses the Automation boundary again.
	wantKinds := []runtime.DispatchInvokeKind{
		runtime.DispatchInvokePropertyGet,
		runtime.DispatchInvokePropertyPut,
	}
	if len(document.requests) != len(wantKinds) {
		t.Fatalf("document dispatch count = %d, want %d", len(document.requests), len(wantKinds))
	}
	for i, want := range wantKinds {
		if document.requests[i].InvokeKind != want {
			t.Fatalf("document dispatch %d = %s, want %s", i, document.requests[i].InvokeKind, want)
		}
	}
	for i, request := range document.requests {
		if got, _ := request.Arguments[0].Value.Int64(); got != 3 {
			t.Fatalf("Item dispatch %d index = %v, want 3", i, request.Arguments[0].Value)
		}
	}
	if got, _ := document.requests[1].Arguments[1].Value.Int64(); got != 88 {
		t.Fatalf("Item Put value = %v, want 88", document.requests[1].Arguments[1].Value)
	}
	if document.value != 88 {
		t.Fatalf("host property value = %d, want 88 after ByRef write-back", document.value)
	}
}


func TestChainedExternalPropertyByRefAliasesShareIdentity(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{CHAINED-EXTERNAL-BYREF-ALIASES}", Version: "1.0", LCID: "0"},
		Name: "ChainedExternalByRefAliases",
		Types: []typelib.Type{
			{Name: "IChainedByRefRoot", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Document", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Object"},
				{Name: "UpdatePair", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
					{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
					{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				}},
			}},
			{Name: "IChainedByRefDocument", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Long",
					Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register chained ByRef alias library: %v", err)
	}
	document := &chainedByRefAutomationDocument{value: 1}
	root := &chainedByRefAutomationRoot{document: document}
	if err := ctx.DeclareVariable("application", runtime.ObjectValue(root)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(3)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext("application.UpdatePair(application.Document.Item(indexValue), application.Document.Item(indexValue))")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("invoke external method with aliased chained properties: %v", err)
	}
	if !root.aliasObserved {
		t.Fatal("host did not observe the two chained properties as one ByRef location")
	}
	if len(root.requests) != 3 || root.requests[0].MemberName != "Document" ||
		root.requests[1].MemberName != "Document" || root.requests[2].MemberName != "UpdatePair" {
		t.Fatalf("root dispatch sequence = %#v, want two Document getters then UpdatePair", root.requests)
	}
	if document.value != 66 {
		t.Fatalf("indexed property after aliased writes = %d, want 66", document.value)
	}
}


func TestChainedExternalPropertyByRefAndByValRemainDistinct(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{CHAINED-EXTERNAL-MIXED-PASSING}", Version: "1.0", LCID: "0"},
		Name: "ChainedExternalMixedPassing",
		Types: []typelib.Type{
			{Name: "IChainedByRefRoot", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Document", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Object"},
				{Name: "UpdateMixed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
					{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
					{Name: "snapshot", Type: "Long", Direction: typelib.DirectionIn, ByReference: false},
				}},
			}},
			{Name: "IChainedByRefDocument", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Long",
					Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					Parameters: []typelib.Parameter{
						{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
			}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register mixed passing library: %v", err)
	}
	document := &chainedByRefAutomationDocument{value: 12}
	root := &chainedByRefAutomationRoot{document: document}
	if err := ctx.DeclareVariable("application", runtime.ObjectValue(root)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(3)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext("application.UpdateMixed(application.Document.Item(indexValue), application.Document.Item(indexValue))")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("invoke mixed ByRef/ByVal Automation call: %v", err)
	}
	if document.value != 77 {
		t.Fatalf("indexed property after ByRef write = %d, want 77", document.value)
	}
	// The ByRef slot and the ByVal slot each flatten their argument into
	// DispatchArgument.Value, so the shared Item getter is invoked once per
	// slot before the single write-back Property Put.
	wantKinds := []runtime.DispatchInvokeKind{
		runtime.DispatchInvokePropertyGet,
		runtime.DispatchInvokePropertyGet,
		runtime.DispatchInvokePropertyPut,
	}
	if len(document.requests) != len(wantKinds) {
		t.Fatalf("document dispatch count = %d, want %d", len(document.requests), len(wantKinds))
	}
	for i, want := range wantKinds {
		if document.requests[i].InvokeKind != want {
			t.Fatalf("document dispatch %d = %s, want %s", i, document.requests[i].InvokeKind, want)
		}
	}
	if got, _ := document.requests[2].Arguments[1].Value.Int64(); got != 77 {
		t.Fatalf("Item Put value = %v, want 77", document.requests[2].Arguments[1].Value)
	}
}


func TestExternalPropertyReferenceIdentityIncludesTypeAndDISPID(t *testing.T) {
	receiver := &struct{ id int }{}
	args := []semantic.ExternalArgument{{Name: "index", Value: runtime.Long(3)}}
	parameters := []typelib.Parameter{{Name: "index", Type: "Long"}}
	first := &semantic.BoundExternalMember{TypeName: "IFirst", Member: typelib.Member{DISPID: 7, HasDISPID: true, Parameters: parameters}}
	equivalent := &semantic.BoundExternalMember{TypeName: "ifirst", Member: typelib.Member{DISPID: 7, HasDISPID: true, Parameters: parameters}}
	otherType := &semantic.BoundExternalMember{TypeName: "ISecond", Member: typelib.Member{DISPID: 7, HasDISPID: true, Parameters: parameters}}
	otherDISPID := &semantic.BoundExternalMember{TypeName: "IFirst", Member: typelib.Member{DISPID: 8, HasDISPID: true, Parameters: parameters}}

	identity := externalPropertyReferenceIdentity(receiver, first, "Item", args)
	if identity != externalPropertyReferenceIdentity(receiver, equivalent, "item", args) {
		t.Fatal("equivalent TypeLib property descriptors did not share reference identity")
	}
	if identity == externalPropertyReferenceIdentity(receiver, otherType, "Item", args) {
		t.Fatal("same-named members on different TypeLib types shared reference identity")
	}
	if identity == externalPropertyReferenceIdentity(receiver, otherDISPID, "Item", args) {
		t.Fatal("different DISPIDs shared reference identity")
	}
}


// TestExternalPropertyReferenceIdentitySeparatesDISPIDPresenceAndArgumentShape
// protects the alias key against metadata and index-shape collisions. A DISPID
// value is meaningful only together with its presence bit; argument names are
// VBA case-insensitive, while values and Missing state remain identity-bearing.
func TestExternalPropertyReferenceIdentitySeparatesDISPIDPresenceAndArgumentShape(t *testing.T) {
	receiver := &struct{ id int }{}
	member := func(hasDISPID bool) *semantic.BoundExternalMember {
		return &semantic.BoundExternalMember{
			TypeName: "IGrid",
			Member: typelib.Member{
				Name: "Cell", DISPID: 0, HasDISPID: hasDISPID,
				Parameters: []typelib.Parameter{
					{Name: "row", Type: "Long", Optional: true},
					{Name: "column", Type: "Long", Optional: true},
				},
			},
		}
	}
	baseArgs := []semantic.ExternalArgument{{Name: "row", Value: runtime.Long(3)}}
	base := externalPropertyReferenceIdentity(receiver, member(false), "Cell", baseArgs)

	if base == externalPropertyReferenceIdentity(receiver, member(true), "Cell", baseArgs) {
		t.Fatal("DISPID absence and an explicitly-present zero DISPID shared identity")
	}
	if base != externalPropertyReferenceIdentity(receiver, member(false), "cell", []semantic.ExternalArgument{{Name: "ROW", Value: runtime.Long(3)}}) {
		t.Fatal("case-insensitive equivalent member/index descriptors did not share identity")
	}
	if base == externalPropertyReferenceIdentity(receiver, member(false), "Cell", []semantic.ExternalArgument{{Name: "column", Value: runtime.Long(3)}}) {
		t.Fatal("different named index slots shared identity")
	}
	if base == externalPropertyReferenceIdentity(receiver, member(false), "Cell", []semantic.ExternalArgument{{Name: "row", Value: runtime.Long(4)}}) {
		t.Fatal("different index values shared identity")
	}
	if base == externalPropertyReferenceIdentity(receiver, member(false), "Cell", []semantic.ExternalArgument{{Name: "row", Value: runtime.Long(3), Missing: true}}) {
		t.Fatal("Missing and supplied index arguments shared identity")
	}
}


func TestExternalPropertyReferenceIdentitySeparatesReceiversAndArgumentOrder(t *testing.T) {
	firstReceiver := &struct{ id int }{id: 1}
	secondReceiver := &struct{ id int }{id: 1}
	bound := &semantic.BoundExternalMember{TypeName: "IGrid", Member: typelib.Member{
		Name: "Cell", DISPID: 12, HasDISPID: true,
		Parameters: []typelib.Parameter{
			{Name: "row", Type: "Long"},
			{Name: "column", Type: "Long"},
		},
	}}
	row := semantic.ExternalArgument{Value: runtime.Long(2)}
	column := semantic.ExternalArgument{Value: runtime.Long(4)}

	first := externalPropertyReferenceIdentity(firstReceiver, bound, "Cell", []semantic.ExternalArgument{row, column})
	if first == externalPropertyReferenceIdentity(secondReceiver, bound, "Cell", []semantic.ExternalArgument{row, column}) {
		t.Fatal("different host receivers shared one property reference identity")
	}
	if first == externalPropertyReferenceIdentity(firstReceiver, bound, "Cell", []semantic.ExternalArgument{column, row}) {
		t.Fatal("reordered indexed arguments shared one property reference identity")
	}
	if first != externalPropertyReferenceIdentity(firstReceiver, bound, "cell", []semantic.ExternalArgument{row, column}) {
		t.Fatal("case-insensitive equivalent member name did not share identity")
	}
}


type identityAwareExternalHost struct {
	libraryGUID string
	typeGUID    string
}
func (*identityAwareExternalHost) VBATypeName() string { return "ISharedName" }
func (h *identityAwareExternalHost) VBATypeIdentity() string {
	return typelib.TypeIdentity{
		Library: typelib.Identity{GUID: h.libraryGUID, Version: "1.0", LCID: "0"},
		GUID: h.typeGUID, Name: "ISharedName", Kind: typelib.KindDispatch,
	}.Key()
}
func (*identityAwareExternalHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.String(request.LibraryName), nil
}

func TestExternalMemberRegistrationDisambiguatesSameTypeNameAcrossLibraries(t *testing.T) {
	makeLibrary := func(guid, name, typeGUID string) *typelib.Library {
		return &typelib.Library{
			Identity: typelib.Identity{GUID: guid, Version: "1.0", LCID: "0"},
			Name: name,
			Types: []typelib.Type{{
				Name: "ISharedName", GUID: typeGUID, Kind: typelib.KindDispatch,
				Members: []typelib.Member{{Name: "Identify", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod}},
			}},
		}
	}
	first := makeLibrary("{LIBRARY-ONE}", "LibraryOne", "{TYPE-ONE}")
	second := makeLibrary("{LIBRARY-TWO}", "LibraryTwo", "{TYPE-TWO}")
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	for _, library := range []*typelib.Library{first, second} {
		symbol := &semantic.Symbol{
			Name: "Identify", Kind: semantic.ExternalMemberSymbol,
			ExternalLibrary: library, ExternalType: &library.Types[0],
			ExternalMember: &library.Types[0].Members[0],
		}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register %s: %v", library.Name, err)
		}
	}
	for _, tc := range []struct {
		host *identityAwareExternalHost
		want string
	}{
		{&identityAwareExternalHost{libraryGUID: "{LIBRARY-ONE}", typeGUID: "{TYPE-ONE}"}, "LibraryOne"},
		{&identityAwareExternalHost{libraryGUID: "{LIBRARY-TWO}", typeGUID: "{TYPE-TWO}"}, "LibraryTwo"},
	} {
		bound := ctx.registeredExternalMember(tc.host, "Identify", typelib.InvokeMethod)
		if bound == nil || bound.LibraryName != tc.want {
			t.Fatalf("identity-aware lookup returned %#v, want %s", bound, tc.want)
		}
	}
}

func TestExternalMemberRegistrationRejectsAmbiguousNameOnlyHost(t *testing.T) {
	makeLibrary := func(guid, name, typeGUID string) *typelib.Library {
		return &typelib.Library{
			Identity: typelib.Identity{GUID: guid, Version: "1.0", LCID: "0"},
			Name: name,
			Types: []typelib.Type{{
				Name: "ISharedName", GUID: typeGUID, Kind: typelib.KindDispatch,
				Members: []typelib.Member{{Name: "Identify", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod}},
			}},
		}
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	for _, library := range []*typelib.Library{
		makeLibrary("{LIBRARY-THREE}", "LibraryThree", "{TYPE-THREE}"),
		makeLibrary("{LIBRARY-FOUR}", "LibraryFour", "{TYPE-FOUR}"),
	} {
		symbol := &semantic.Symbol{
			Name: "Identify", Kind: semantic.ExternalMemberSymbol,
			ExternalLibrary: library, ExternalType: &library.Types[0],
			ExternalMember: &library.Types[0].Members[0],
		}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register %s: %v", library.Name, err)
		}
	}
	if bound := ctx.registeredExternalMember(&nameOnlyExternalHost{}, "Identify", typelib.InvokeMethod); bound != nil {
		t.Fatalf("name-only host must not choose an arbitrary library binding: %#v", bound)
	}
}

type nameOnlyExternalHost struct{}
func (*nameOnlyExternalHost) VBATypeName() string { return "ISharedName" }


type inheritedInterfaceIdentityHost struct{}
func (*inheritedInterfaceIdentityHost) VBATypeName() string { return "IDerivedAutomation" }
func (*inheritedInterfaceIdentityHost) VBATypeIdentity() string {
	return (typelib.TypeIdentity{
		Library: typelib.Identity{GUID: "{INHERITANCE-LIB}", Version: "1.0", LCID: "0"},
		GUID: "{DERIVED-IID}", Name: "IDerivedAutomation", Kind: typelib.KindDispatch,
	}).Key()
}
func (*inheritedInterfaceIdentityHost) VBAInterfaceTypeIdentity(name string) string {
	var guid string
	switch normalizeIdentifier(name) {
	case "iderivedautomation":
		guid = "{DERIVED-IID}"
	case "ibaseautomation":
		guid = "{BASE-IID}"
	case "isecondaryautomation":
		guid = "{SECONDARY-IID}"
	default:
		return ""
	}
	return (typelib.TypeIdentity{
		Library: typelib.Identity{GUID: "{INHERITANCE-LIB}", Version: "1.0", LCID: "0"},
		GUID: guid, Name: name, Kind: typelib.KindDispatch,
	}).Key()
}

func TestRegisteredExternalMemberResolvesThroughMultipleImplementedInterfaces(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INHERITANCE-LIB}", Version: "1.0", LCID: "0"},
		Name: "InterfaceInheritance",
		Types: []typelib.Type{
			{Name: "IBaseAutomation", GUID: "{BASE-IID}", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "BaseOperation", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			}},
			{Name: "ISecondaryAutomation", GUID: "{SECONDARY-IID}", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "SecondaryOperation", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			}},
			{Name: "IDerivedAutomation", GUID: "{DERIVED-IID}", Kind: typelib.KindDispatch, ImplementedInterfaces: []typelib.ImplementedInterface{
				{Reference: typelib.TypeReference{Name: "IBaseAutomation"}},
				{Reference: typelib.TypeReference{Name: "ISecondaryAutomation"}},
			}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register interface inheritance library: %v", err)
	}
	host := &inheritedInterfaceIdentityHost{}
	base := ctx.registeredExternalMember(host, "BaseOperation", typelib.InvokeMethod)
	if base == nil || base.TypeName != "IBaseAutomation" {
		t.Fatalf("base interface member binding = %#v, want IBaseAutomation.BaseOperation", base)
	}
	secondary := ctx.registeredExternalMember(host, "SecondaryOperation", typelib.InvokeMethod)
	if secondary == nil || secondary.TypeName != "ISecondaryAutomation" {
		t.Fatalf("secondary interface member binding = %#v, want ISecondaryAutomation.SecondaryOperation", secondary)
	}
}


type crossLibraryInheritedInterfaceHost struct{}
func (*crossLibraryInheritedInterfaceHost) VBATypeName() string { return "IDerivedExternal" }
func (*crossLibraryInheritedInterfaceHost) VBATypeIdentity() string {
	return (typelib.TypeIdentity{
		Library: typelib.Identity{GUID: "{DERIVED-LIB}", Version: "1.0", LCID: "0"},
		GUID: "{DERIVED-EXTERNAL-IID}", Name: "IDerivedExternal", Kind: typelib.KindDispatch,
	}).Key()
}
func (*crossLibraryInheritedInterfaceHost) VBAInterfaceTypeIdentity(name string) string {
	library := typelib.Identity{GUID: "{DERIVED-LIB}", Version: "1.0", LCID: "0"}
	guid := "{DERIVED-EXTERNAL-IID}"
	kind := typelib.KindDispatch
	if normalizeIdentifier(name) == "ibaseexternal" {
		library = typelib.Identity{GUID: "{BASE-LIB}", Version: "1.0", LCID: "0"}
		guid = "{BASE-EXTERNAL-IID}"
		kind = typelib.KindInterface
	}
	return (typelib.TypeIdentity{Library: library, GUID: guid, Name: name, Kind: kind}).Key()
}

func TestRegisteredExternalMemberResolvesQualifiedCrossLibraryInterface(t *testing.T) {
	baseLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BASE-LIB}", Version: "1.0", LCID: "0"},
		Name: "BaseAutomation",
		Types: []typelib.Type{{
			Name: "IBaseExternal", GUID: "{BASE-EXTERNAL-IID}", Kind: typelib.KindInterface,
			Members: []typelib.Member{{Name: "BaseExternalOperation", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod}},
		}},
	}
	derivedLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DERIVED-LIB}", Version: "1.0", LCID: "0"},
		Name: "DerivedAutomation",
		References: []typelib.Identity{baseLibrary.Identity},
		Types: []typelib.Type{{
			Name: "IDerivedExternal", GUID: "{DERIVED-EXTERNAL-IID}", Kind: typelib.KindDispatch,
			ImplementedInterfaces: []typelib.ImplementedInterface{{
				Reference: typelib.TypeReference{Name: "IBaseExternal", Library: &baseLibrary.Identity},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{baseLibrary, derivedLibrary}); err != nil {
		t.Fatalf("register cross-library interface graph: %v", err)
	}
	derivedIdentity := (typelib.TypeIdentity{
		Library: derivedLibrary.Identity, GUID: derivedLibrary.Types[0].GUID,
		Name: derivedLibrary.Types[0].Name, Kind: derivedLibrary.Types[0].Kind,
	}).Key()
	baseIdentity := (typelib.TypeIdentity{
		Library: baseLibrary.Identity, GUID: baseLibrary.Types[0].GUID,
		Name: baseLibrary.Types[0].Name, Kind: baseLibrary.Types[0].Kind,
	}).Key()
	if got := ctx.externalObjectInterfacesByIdentity[derivedIdentity]; len(got) != 1 || got[0] != baseIdentity {
		t.Fatalf("identity-keyed inherited interfaces = %#v, want [%q]", got, baseIdentity)
	}
	bound := ctx.registeredExternalMember(&crossLibraryInheritedInterfaceHost{}, "BaseExternalOperation", typelib.InvokeMethod)
	if bound == nil || bound.TypeName != "IBaseExternal" || bound.LibraryName != "BaseAutomation" {
		t.Fatalf("cross-library inherited lookup = %#v, want BaseAutomation.IBaseExternal.BaseExternalOperation", bound)
	}
}

func TestExternalInterfaceRegistrationRejectsUndeclaredCrossLibraryReference(t *testing.T) {
	baseLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{UNDECLARED-BASE-LIB}", Version: "1.0", LCID: "0"},
		Name: "UndeclaredBase",
		Types: []typelib.Type{{Name: "IUndeclaredBase", GUID: "{UNDECLARED-BASE-IID}", Kind: typelib.KindInterface}},
	}
	derivedLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{UNDECLARED-DERIVED-LIB}", Version: "1.0", LCID: "0"},
		Name: "UndeclaredDerived",
		Types: []typelib.Type{{
			Name: "IUndeclaredDerived", GUID: "{UNDECLARED-DERIVED-IID}", Kind: typelib.KindDispatch,
			ImplementedInterfaces: []typelib.ImplementedInterface{{
				Reference: typelib.TypeReference{Name: "IUndeclaredBase", Library: &baseLibrary.Identity},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.registerExternalTypeLibraries([]*typelib.Library{baseLibrary, derivedLibrary})
	if err == nil || !strings.Contains(err.Error(), "references undeclared type library") {
		t.Fatalf("registration error = %v, want undeclared-library diagnostic", err)
	}
}


type coclassFlagClassificationHost struct{}
func (*coclassFlagClassificationHost) VBATypeName() string { return "WidgetAutomationClass" }

func TestExternalCoClassSeparatesDefaultImplementedAndSourceInterfaces(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-FLAG-CLASSIFICATION}", Version: "1.0", LCID: "0"},
		Name: "CoClassFlagClassification",
		Types: []typelib.Type{
			{Name: "IWidgetDefault", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Refresh", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			}},
			{Name: "IWidgetSecondary", Kind: typelib.KindInterface, Members: []typelib.Member{
				{Name: "Inspect", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			}},
			{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true, Members: []typelib.Member{
				{Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			}},
			{Name: "WidgetAutomationClass", Kind: typelib.KindCoClass, ImplementedInterfaces: []typelib.ImplementedInterface{
				{Reference: typelib.TypeReference{Name: "IWidgetDefault"}, Default: true},
				{Reference: typelib.TypeReference{Name: "IWidgetSecondary"}},
				{Reference: typelib.TypeReference{Name: "IWidgetEvents"}, Source: true},
			}},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register flagged CoClass: %v", err)
	}
	host := &coclassFlagClassificationHost{}
	if got := ctx.registeredExternalMember(host, "Refresh", typelib.InvokeMethod); got == nil || got.TypeName != "IWidgetDefault" {
		t.Fatalf("default-interface dispatch = %#v, want IWidgetDefault.Refresh", got)
	}
	if got := ctx.registeredExternalMember(host, "Inspect", typelib.InvokeMethod); got == nil || got.TypeName != "IWidgetSecondary" {
		t.Fatalf("secondary implemented-interface dispatch = %#v, want IWidgetSecondary.Inspect", got)
	}
	if got := ctx.registeredExternalMember(host, "Changed", typelib.InvokeMethod); got != nil {
		t.Fatalf("source-interface event member leaked into ordinary CoClass dispatch: %#v", got)
	}
	sources := ctx.ExternalSourceInterfaces("WidgetAutomationClass")
	if len(sources) != 1 || sources[0] != "IWidgetEvents" {
		t.Fatalf("source interface metadata = %#v, want [IWidgetEvents]", sources)
	}
}


func TestExternalCoClassResolvesQualifiedDefaultAndSourceInterfaceReferences(t *testing.T) {
	defaultLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{QUALIFIED-DEFAULT-LIB}", Version: "1.0", LCID: "0"},
		Name: "QualifiedDefault",
		Types: []typelib.Type{{Name: "IQualifiedWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "RefreshQualified", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
		}}},
	}
	sourceLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{QUALIFIED-SOURCE-LIB}", Version: "1.0", LCID: "0"},
		Name: "QualifiedEvents",
		Types: []typelib.Type{{Name: "IQualifiedEvents", Kind: typelib.KindDispatch, SourceInterface: true}},
	}
	coclassLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{QUALIFIED-COCLASS-LIB}", Version: "1.0", LCID: "0"},
		Name: "QualifiedCoClass",
		References: []typelib.Identity{defaultLibrary.Identity, sourceLibrary.Identity},
		Types: []typelib.Type{{
			Name: "QualifiedWidgetClass", Kind: typelib.KindCoClass,
			DefaultInterfaceRef: &typelib.TypeReference{Name: "IQualifiedWidget", Library: &defaultLibrary.Identity},
			SourceInterfaceRefs: []typelib.TypeReference{{Name: "IQualifiedEvents", Library: &sourceLibrary.Identity}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{defaultLibrary, sourceLibrary, coclassLibrary}); err != nil {
		t.Fatalf("register qualified CoClass references: %v", err)
	}
	if got := ctx.registeredExternalMember(&qualifiedCoClassReferenceHost{}, "RefreshQualified", typelib.InvokeMethod); got == nil || got.TypeName != "IQualifiedWidget" {
		t.Fatalf("qualified default interface member = %#v, want IQualifiedWidget.RefreshQualified", got)
	}
	sources := ctx.ExternalSourceInterfaces("QualifiedWidgetClass")
	if len(sources) != 1 || sources[0] != "IQualifiedEvents" {
		t.Fatalf("qualified source interfaces = %#v, want [IQualifiedEvents]", sources)
	}
}

type qualifiedCoClassReferenceHost struct{}
func (*qualifiedCoClassReferenceHost) VBATypeName() string { return "QualifiedWidgetClass" }


func TestUnqualifiedImplementedInterfaceMustBeLocalToDeclaringLibrary(t *testing.T) {
	foreignLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{UNQUALIFIED-FOREIGN-LIB}", Version: "1.0", LCID: "0"},
		Name: "UnqualifiedForeign",
		Types: []typelib.Type{{
			Name: "IOnlyInForeignLibrary", GUID: "{UNQUALIFIED-FOREIGN-IID}",
			Kind: typelib.KindInterface,
		}},
	}
	declaringLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{UNQUALIFIED-DECLARING-LIB}", Version: "1.0", LCID: "0"},
		Name: "UnqualifiedDeclaring",
		Types: []typelib.Type{{
			Name: "IDeclaringInterface", GUID: "{UNQUALIFIED-DECLARING-IID}",
			Kind: typelib.KindDispatch,
			ImplementedInterfaces: []typelib.ImplementedInterface{{
				// A nil Library means this name must exist in this library,
				// not merely somewhere in the registration batch.
				Reference: typelib.TypeReference{Name: "IOnlyInForeignLibrary"},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.registerExternalTypeLibraries([]*typelib.Library{foreignLibrary, declaringLibrary})
	if err == nil || !strings.Contains(err.Error(), "missing local interface") {
		t.Fatalf("registration error = %v, want missing-local-interface diagnostic", err)
	}
	if _, exists := ctx.externalObjectTypes[normalizeIdentifier("IDeclaringInterface")]; exists {
		t.Fatal("invalid unqualified cross-library reference partially committed object metadata")
	}
	if _, exists := ctx.externalObjectTypes[normalizeIdentifier("IOnlyInForeignLibrary")]; exists {
		t.Fatal("failed batch partially committed the foreign interface")
	}
}


func TestExternalCoClassRejectsInvalidDefaultInterfaceFlagsAtomically(t *testing.T) {
	tests := []struct {
		name       string
		interfaces []typelib.ImplementedInterface
	}{
		{
			name: "multiple defaults",
			interfaces: []typelib.ImplementedInterface{
				{Reference: typelib.TypeReference{Name: "IFirstDefault"}, Default: true},
				{Reference: typelib.TypeReference{Name: "ISecondDefault"}, Default: true},
			},
		},
		{
			name: "source marked as default",
			interfaces: []typelib.ImplementedInterface{
				{Reference: typelib.TypeReference{Name: "IWidgetEvents"}, Default: true, Source: true},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			library := &typelib.Library{
				Identity: typelib.Identity{GUID: "{INVALID-COCLASS-DEFAULT-FLAGS-" + strings.ToUpper(strings.ReplaceAll(test.name, " ", "-")) + "}", Version: "1.0", LCID: "0"},
				Name: "InvalidCoClassDefaultFlags",
				Types: []typelib.Type{
					{Name: "IFirstDefault", Kind: typelib.KindDispatch},
					{Name: "ISecondDefault", Kind: typelib.KindInterface},
					{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true},
					{Name: "InvalidWidgetClass", Kind: typelib.KindCoClass, ImplementedInterfaces: test.interfaces},
				},
			}
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			if err := ctx.RegisterExternalTypeLibrary(library); err == nil {
				t.Fatal("expected invalid CoClass default-interface flags to be rejected")
			}
			if _, exists := ctx.externalObjectTypes[normalizeIdentifier("InvalidWidgetClass")]; exists {
				t.Fatal("invalid default-interface flags partially committed CoClass metadata")
			}
		})
	}
}


func TestExternalTypeDefinitionAndMemberIndexesUseCanonicalIdentity(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{IDENTITY-INDEX-LIB}", Version: "1.0", LCID: "0"},
		Name: "IdentityIndexLibrary",
		Types: []typelib.Type{{
			Name: "IIdentityIndexed", GUID: "{IDENTITY-INDEX-IID}", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{Name: "IdentifyIndexed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{library}); err != nil {
		t.Fatalf("register identity-indexed library: %v", err)
	}
	identity := (typelib.TypeIdentity{
		Library: library.Identity, GUID: library.Types[0].GUID,
		Name: library.Types[0].Name, Kind: library.Types[0].Kind,
	}).Key()
	host := &identityAwareExternalHost{libraryGUID: library.Identity.GUID, typeGUID: library.Types[0].GUID}
	bound := ctx.registeredExternalMember(host, "IdentifyIndexed", typelib.InvokeMethod)
	if bound == nil || externalBoundTypeIdentity(bound) != identity {
		t.Fatalf("identity-indexed member lookup = %#v, want identity %q", bound, identity)
	}
	definition, ok := ctx.ExternalTypeDefinitionByIdentity(identity)
	if !ok || definition.Name != "IIdentityIndexed" {
		t.Fatalf("identity-indexed type definition = %#v, %v", definition, ok)
	}
	definition.Name = "MutatedCopy"
	again, ok := ctx.ExternalTypeDefinitionByIdentity(identity)
	if !ok || again.Name != "IIdentityIndexed" {
		t.Fatalf("identity definition accessor did not return a defensive copy: %#v, %v", again, ok)
	}
}


func TestExternalSourceInterfaceIdentityIndexIsSeparateAndDefensive(t *testing.T) {
	sourceLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{SOURCE-IDENTITY-LIB}", Version: "1.0", LCID: "0"},
		Name: "SourceIdentityLibrary",
		Types: []typelib.Type{{
			Name: "IEventsIdentity", GUID: "{SOURCE-IDENTITY-IID}", Kind: typelib.KindDispatch, SourceInterface: true,
		}, {
			Name: "EventsIdentityClass", GUID: "{SOURCE-IDENTITY-CLASS}", Kind: typelib.KindCoClass,
			ImplementedInterfaces: []typelib.ImplementedInterface{{
				Reference: typelib.TypeReference{Name: "IEventsIdentity"}, Source: true,
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{sourceLibrary}); err != nil {
		t.Fatalf("register source interface identity graph: %v", err)
	}
	classIdentity := (typelib.TypeIdentity{
		Library: sourceLibrary.Identity, GUID: sourceLibrary.Types[1].GUID,
		Name: sourceLibrary.Types[1].Name, Kind: sourceLibrary.Types[1].Kind,
	}).Key()
	sourceIdentity := (typelib.TypeIdentity{
		Library: sourceLibrary.Identity, GUID: sourceLibrary.Types[0].GUID,
		Name: sourceLibrary.Types[0].Name, Kind: sourceLibrary.Types[0].Kind,
	}).Key()
	got := ctx.ExternalSourceInterfaceIdentities(classIdentity)
	if len(got) != 1 || got[0] != sourceIdentity {
		t.Fatalf("source interface identities = %#v, want [%q]", got, sourceIdentity)
	}
	got[0] = "mutated"
	again := ctx.ExternalSourceInterfaceIdentities(classIdentity)
	if len(again) != 1 || again[0] != sourceIdentity {
		t.Fatalf("source interface identity accessor leaked internal storage: %#v", again)
	}
	if len(ctx.externalObjectInterfacesByIdentity[classIdentity]) != 0 {
		t.Fatalf("source interface leaked into ordinary inheritance graph: %#v", ctx.externalObjectInterfacesByIdentity[classIdentity])
	}
}

type identityCoclassFactoryTestObject struct {
	typeName string
	identity string
}

func (o *identityCoclassFactoryTestObject) VBATypeName() string { return o.typeName }
func (o *identityCoclassFactoryTestObject) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, o.typeName)
}
func (o *identityCoclassFactoryTestObject) ImplementsVBAInterfaceIdentity(identity string) bool {
	return identity == o.identity
}

func TestCoClassFactoryRequiresExactIdentityForAmbiguousDefaultInterface(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-AMBIGUOUS-LIB}", Version: "1.0", LCID: "0"},
		Name: "AmbiguousCoClassAutomation",
		Types: []typelib.Type{
			{Name: "IWidget", Kind: typelib.KindDispatch},
			{Name: "Widget", Kind: typelib.KindCoClass, GUID: "{AMBIGUOUS-WIDGET-CLSID}", DefaultInterface: "IWidget"},
		},
	}
	otherLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-OTHER-LIB}", Version: "1.0", LCID: "0"},
		Name: "OtherWidgetAutomation",
		Types: []typelib.Type{{Name: "IWidget", GUID: "{OTHER-IWIDGET-IID}", Kind: typelib.KindDispatch}},
	}
	otherCtx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := otherCtx.RegisterExternalTypeLibrary(otherLibrary); err != nil {
		t.Fatalf("register other library with colliding interface name: %v", err)
	}
	nameOnlyCtx := otherCtx
	if err := nameOnlyCtx.RegisterTypeLibraryCoClassFactory(library, "Widget", "Vendor.AmbiguousWidget", func(CoClassActivation) (runtime.Object, error) {
		return &coclassFactoryTestObject{typeName: "IWidget"}, nil
	}); err != nil {
		t.Fatalf("register ambiguous CoClass factory: %v", err)
	}
	if _, err := nameOnlyCtx.Resolve("__new_class__:Vendor.AmbiguousWidget"); err == nil {
		t.Fatal("activation accepted a name-only host for an ambiguous default interface")
	}

	exactCtx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := exactCtx.RegisterExternalTypeLibrary(otherLibrary); err != nil {
		t.Fatalf("register other library in exact-identity context: %v", err)
	}
	wantIdentity := (typelib.TypeIdentity{
		Library: library.Identity, Name: "IWidget", Kind: typelib.KindDispatch,
	}).Key()
	if err := exactCtx.RegisterTypeLibraryCoClassFactory(library, "Widget", "Vendor.ExactWidget", func(activation CoClassActivation) (runtime.Object, error) {
		if activation.DefaultInterfaceIdentity != wantIdentity {
			t.Fatalf("default interface identity = %q, want %q", activation.DefaultInterfaceIdentity, wantIdentity)
		}
		return &identityCoclassFactoryTestObject{typeName: "IWidget", identity: wantIdentity}, nil
	}); err != nil {
		t.Fatalf("register exact-identity CoClass factory: %v", err)
	}
	if _, err := exactCtx.Resolve("__new_class__:Vendor.ExactWidget"); err != nil {
		t.Fatalf("activation rejected exact interface identity evidence: %v", err)
	}
}

func TestCoClassFactoryActivationCarriesAdditionalAndSourceInterfaceIdentities(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-ACTIVATION-MULTI}", Version: "1.0", LCID: "0"},
		Name: "MultiInterfaceActivation",
		Types: []typelib.Type{
			{Name: "IPrimary", GUID: "{ACTIVATION-IID-PRIMARY}", Kind: typelib.KindDispatch},
			{Name: "ISecondary", GUID: "{ACTIVATION-IID-SECONDARY}", Kind: typelib.KindInterface},
			{Name: "IEvents", GUID: "{ACTIVATION-IID-EVENTS}", Kind: typelib.KindDispatch, SourceInterface: true},
			{
				Name: "Widget", GUID: "{ACTIVATION-CLSID-WIDGET}", Kind: typelib.KindCoClass,
				ImplementedInterfaces: []typelib.ImplementedInterface{
					{Reference: typelib.TypeReference{Name: "IPrimary"}, Default: true, DefaultVTable: true},
					{Reference: typelib.TypeReference{Name: "ISecondary"}, Restricted: true},
					{Reference: typelib.TypeReference{Name: "IEvents"}, Source: true},
				},
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterTypeLibraryCoClassFactory(library, "Widget", "Vendor.MultiWidget", func(activation CoClassActivation) (runtime.Object, error) {
		if len(activation.ImplementedInterfaces) != 2 {
			t.Fatalf("implemented interface metadata = %#v, want 2 interfaces", activation.ImplementedInterfaces)
		}
		if activation.ImplementedInterfaces[0].Name != "IPrimary" ||
			!activation.ImplementedInterfaces[0].Default ||
			!activation.ImplementedInterfaces[0].DefaultVTable {
			t.Fatalf("default interface metadata = %#v", activation.ImplementedInterfaces[0])
		}
		if activation.ImplementedInterfaces[1].Name != "ISecondary" ||
			!activation.ImplementedInterfaces[1].Restricted {
			t.Fatalf("additional interface metadata = %#v", activation.ImplementedInterfaces[1])
		}
		if len(activation.SourceInterfaces) != 1 ||
			activation.SourceInterfaces[0].Name != "IEvents" ||
			!activation.SourceInterfaces[0].Source {
			t.Fatalf("source interface metadata = %#v", activation.SourceInterfaces)
		}
		return &multiInterfaceCoclassFactoryTestObject{
			typeName: "IPrimary",
			interfaces: map[string]bool{"iprimary": true, "isecondary": true},
		}, nil
	}); err != nil {
		t.Fatalf("register multi-interface CoClass factory: %v", err)
	}
	if _, err := ctx.Resolve("__new_class__:Vendor.MultiWidget"); err != nil {
		t.Fatalf("activate multi-interface CoClass: %v", err)
	}
}

func TestCoClassFactoryResolvesQualifiedDefaultInterfaceFromReferencedLibrary(t *testing.T) {
	interfaceLibraryIdentity := typelib.Identity{GUID: "{COCLASS-EXTERNAL-INTERFACE-LIB}", Version: "1.0", LCID: "0"}
	interfaceLibrary := &typelib.Library{
		Identity: interfaceLibraryIdentity,
		Name: "ExternalWidgetInterfaces",
		Types: []typelib.Type{{Name: "IExternalWidget", GUID: "{EXTERNAL-WIDGET-IID}", Kind: typelib.KindDispatch}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(interfaceLibrary); err != nil {
		t.Fatalf("register referenced interface library: %v", err)
	}
	coClassLibraryIdentity := typelib.Identity{GUID: "{COCLASS-EXTERNAL-IMPLEMENTATION-LIB}", Version: "1.0", LCID: "0"}
	coClassLibrary := &typelib.Library{
		Identity: coClassLibraryIdentity,
		Name: "ExternalWidgetImplementation",
		References: []typelib.Identity{interfaceLibraryIdentity},
		Types: []typelib.Type{{
			Name: "ExternalWidget", GUID: "{EXTERNAL-WIDGET-CLSID}", Kind: typelib.KindCoClass,
			DefaultInterfaceRef: &typelib.TypeReference{Name: "IExternalWidget", Library: &interfaceLibraryIdentity},
			ImplementedInterfaces: []typelib.ImplementedInterface{{
				Reference: typelib.TypeReference{Name: "IExternalWidget", Library: &interfaceLibraryIdentity},
				Default: true,
			}},
		}},
	}
	wantIdentity := (typelib.TypeIdentity{
		Library: interfaceLibraryIdentity, GUID: "{EXTERNAL-WIDGET-IID}", Name: "IExternalWidget", Kind: typelib.KindDispatch,
	}).Key()
	if err := ctx.RegisterTypeLibraryCoClassFactory(coClassLibrary, "ExternalWidget", "Vendor.ExternalWidget", func(activation CoClassActivation) (runtime.Object, error) {
		if activation.DefaultInterfaceIdentity != wantIdentity {
			t.Fatalf("qualified default interface identity = %q, want %q", activation.DefaultInterfaceIdentity, wantIdentity)
		}
		return &identityCoclassFactoryTestObject{typeName: "IExternalWidget", identity: wantIdentity}, nil
	}); err != nil {
		t.Fatalf("register CoClass with qualified default interface: %v", err)
	}
	if _, err := ctx.Resolve("__new_class__:Vendor.ExternalWidget"); err != nil {
		t.Fatalf("activate CoClass with referenced default interface: %v", err)
	}
}

func TestCoClassFactoryCannotMutateInterfaceValidationMetadata(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{COCLASS-MUTATION-ISOLATION}", Version: "1.0", LCID: "0"},
		Name: "MutationIsolation",
		Types: []typelib.Type{
			{Name: "IPrimary", GUID: "{MUTATION-IID-PRIMARY}", Kind: typelib.KindDispatch},
			{Name: "ISecondary", GUID: "{MUTATION-IID-SECONDARY}", Kind: typelib.KindInterface},
			{
				Name: "Widget", GUID: "{MUTATION-CLSID}", Kind: typelib.KindCoClass,
				ImplementedInterfaces: []typelib.ImplementedInterface{
					{Reference: typelib.TypeReference{Name: "IPrimary"}, Default: true},
					{Reference: typelib.TypeReference{Name: "ISecondary"}},
				},
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterTypeLibraryCoClassFactory(library, "Widget", "Vendor.MutationWidget", func(activation CoClassActivation) (runtime.Object, error) {
		if len(activation.ImplementedInterfaces) != 2 {
			t.Fatalf("factory received %d interfaces, want 2", len(activation.ImplementedInterfaces))
		}
		// Attempt to rewrite the second interface so that the returned host
		// object appears to satisfy a weaker declaration.
		activation.ImplementedInterfaces[1].Name = "IPrimary"
		activation.ImplementedInterfaces[1].Identity = activation.ImplementedInterfaces[0].Identity
		activation.SourceInterfaces = append(activation.SourceInterfaces, CoClassInterfaceIdentity{
			Name: "IPrimary", Identity: activation.DefaultInterfaceIdentity,
		})
		return &multiInterfaceCoclassFactoryTestObject{
			typeName: "IPrimary",
			interfaces: map[string]bool{"iprimary": true},
		}, nil
	}); err != nil {
		t.Fatalf("register CoClass factory: %v", err)
	}
	if _, err := ctx.Resolve("__new_class__:Vendor.MutationWidget"); err == nil {
		t.Fatal("activation accepted a host object after factory attempted to weaken interface validation metadata")
	}
}

func TestCoClassFactoryResolvesCrossLibraryImplementedAndSourceInterfaces(t *testing.T) {
	referencedIdentity := typelib.Identity{GUID: "{COCLASS-CROSS-LIB-INTERFACES}", Version: "2.0", LCID: "0"}
	referencedLibrary := &typelib.Library{
		Identity: referencedIdentity,
		Name: "CrossLibraryInterfaces",
		Types: []typelib.Type{
			{Name: "IPrimaryExternal", GUID: "{CROSS-IID-PRIMARY}", Kind: typelib.KindDispatch},
			{Name: "ISecondaryExternal", GUID: "{CROSS-IID-SECONDARY}", Kind: typelib.KindInterface},
			{Name: "IEventsExternal", GUID: "{CROSS-IID-EVENTS}", Kind: typelib.KindDispatch, SourceInterface: true},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(referencedLibrary); err != nil {
		t.Fatalf("register referenced interfaces: %v", err)
	}
	implementationIdentity := typelib.Identity{GUID: "{COCLASS-CROSS-LIB-IMPLEMENTATION}", Version: "1.0", LCID: "0"}
	ref := func(name string) typelib.TypeReference {
		return typelib.TypeReference{Name: name, Library: &referencedIdentity}
	}
	implementationLibrary := &typelib.Library{
		Identity: implementationIdentity,
		Name: "CrossLibraryImplementation",
		References: []typelib.Identity{referencedIdentity},
		Types: []typelib.Type{{
			Name: "ExternalWidget", GUID: "{CROSS-CLSID}", Kind: typelib.KindCoClass,
			DefaultInterfaceRef: func() *typelib.TypeReference { r := ref("IPrimaryExternal"); return &r }(),
			ImplementedInterfaces: []typelib.ImplementedInterface{
				{Reference: ref("IPrimaryExternal"), Default: true},
				{Reference: ref("ISecondaryExternal"), Restricted: true},
				{Reference: ref("IEventsExternal"), Source: true},
			},
		}},
	}
	identityOf := func(name, guid string, kind typelib.TypeKind) string {
		return (typelib.TypeIdentity{Library: referencedIdentity, GUID: guid, Name: name, Kind: kind}).Key()
	}
	primaryID := identityOf("IPrimaryExternal", "{CROSS-IID-PRIMARY}", typelib.KindDispatch)
	secondaryID := identityOf("ISecondaryExternal", "{CROSS-IID-SECONDARY}", typelib.KindInterface)
	eventsID := identityOf("IEventsExternal", "{CROSS-IID-EVENTS}", typelib.KindDispatch)
	if err := ctx.RegisterTypeLibraryCoClassFactory(implementationLibrary, "ExternalWidget", "Vendor.CrossLibraryWidget", func(activation CoClassActivation) (runtime.Object, error) {
		if activation.DefaultInterfaceIdentity != primaryID {
			t.Fatalf("cross-library default identity = %q, want %q", activation.DefaultInterfaceIdentity, primaryID)
		}
		if len(activation.ImplementedInterfaces) != 2 ||
			activation.ImplementedInterfaces[0].Identity != primaryID ||
			activation.ImplementedInterfaces[1].Identity != secondaryID ||
			!activation.ImplementedInterfaces[1].Restricted {
			t.Fatalf("cross-library implemented interfaces = %#v", activation.ImplementedInterfaces)
		}
		if len(activation.SourceInterfaces) != 1 || activation.SourceInterfaces[0].Identity != eventsID {
			t.Fatalf("cross-library source interfaces = %#v", activation.SourceInterfaces)
		}
		return &identityMultiInterfaceCoclassHost{
			typeName: "IPrimaryExternal",
			identities: map[string]bool{primaryID: true, secondaryID: true},
		}, nil
	}); err != nil {
		t.Fatalf("register cross-library CoClass factory: %v", err)
	}
	if _, err := ctx.Resolve("__new_class__:Vendor.CrossLibraryWidget"); err != nil {
		t.Fatalf("activate cross-library CoClass: %v", err)
	}
}

type identityMultiInterfaceCoclassHost struct {
	typeName string
	identities map[string]bool
}

func (host *identityMultiInterfaceCoclassHost) VBATypeName() string { return host.typeName }
func (host *identityMultiInterfaceCoclassHost) ImplementsVBAInterfaceIdentity(identity string) bool {
	return host.identities[identity]
}

func TestRegisterTypeLibraryCoClassFactoryRejectsFrozenProjectGraph(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{FROZEN-COCLASS-FACTORY}", Version: "1.0", LCID: "0"},
		Name: "FrozenCoClassFactory",
		Types: []typelib.Type{
			{Name: "IFrozenFactory", GUID: "{FROZEN-FACTORY-IID}", Kind: typelib.KindDispatch},
			{Name: "FrozenWidget", GUID: "{FROZEN-FACTORY-CLSID}", Kind: typelib.KindCoClass, DefaultInterface: "IFrozenFactory"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	projectFrame, enterErr := ctx.projectExecution.enter(runtime.ErrorFrame{Module: "Client", Procedure: "Run"}, nil)
	if enterErr != nil {
		t.Fatalf("freeze project execution graph: %v", enterErr)
	}
	defer ctx.projectExecution.leave(projectFrame)
	err := ctx.RegisterTypeLibraryCoClassFactory(library, "FrozenWidget", "Vendor.FrozenWidget", func(CoClassActivation) (runtime.Object, error) {
		return &coclassFactoryTestObject{typeName: "IFrozenFactory"}, nil
	})
	if err != ErrProjectReferencesFrozen {
		t.Fatalf("CoClass factory registration error = %v, want ErrProjectReferencesFrozen", err)
	}
	for _, alias := range []string{"frozenwidget", "{frozen-factory-clsid}", "vendor.frozenwidget"} {
		if _, exists := ctx.objectFactories[normalizeIdentifier(alias)]; exists {
			t.Fatalf("frozen project graph received partial CoClass factory registration for %q", alias)
		}
	}
}

func TestRegisteredExternalMemberResolvesQualifiedCrossLibraryBaseType(t *testing.T) {
	baseLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BASE-TYPE-REFERENCE-LIB}", Version: "1.0", LCID: "0"},
		Name: "BaseTypeReference",
		Types: []typelib.Type{{
			Name: "IBaseByBaseType", GUID: "{BASE-TYPE-REFERENCE-IID}", Kind: typelib.KindInterface,
			Members: []typelib.Member{{Name: "BaseTypeOperation", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod}},
		}},
	}
	derivedLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DERIVED-TYPE-REFERENCE-LIB}", Version: "1.0", LCID: "0"},
		Name: "DerivedTypeReference",
		References: []typelib.Identity{baseLibrary.Identity},
		Types: []typelib.Type{{
			Name: "IDerivedByBaseType", GUID: "{DERIVED-TYPE-REFERENCE-IID}", Kind: typelib.KindDispatch,
			BaseType: "IBaseByBaseType", BaseTypeLibrary: &baseLibrary.Identity,
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{baseLibrary, derivedLibrary}); err != nil {
		t.Fatalf("register cross-library BaseType: %v", err)
	}
	derivedIdentity := (typelib.TypeIdentity{
		Library: derivedLibrary.Identity, GUID: derivedLibrary.Types[0].GUID,
		Name: derivedLibrary.Types[0].Name, Kind: derivedLibrary.Types[0].Kind,
	}).Key()
	baseIdentity := (typelib.TypeIdentity{
		Library: baseLibrary.Identity, GUID: baseLibrary.Types[0].GUID,
		Name: baseLibrary.Types[0].Name, Kind: baseLibrary.Types[0].Kind,
	}).Key()
	if got := ctx.externalObjectBasesByIdentity[derivedIdentity]; got != baseIdentity {
		t.Fatalf("cross-library base identity = %q, want %q", got, baseIdentity)
	}
	if got := ctx.externalObjectBases[normalizeIdentifier("IDerivedByBaseType")]; got != "IBaseByBaseType" {
		t.Fatalf("cross-library base name = %q, want IBaseByBaseType", got)
	}
}

func TestExternalMemberRegistrationValidatesQualifiedParameterAndReturnTypes(t *testing.T) {
	sharedLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{SHARED-MEMBER-TYPES-LIB}", Version: "1.0", LCID: "0"},
		Name: "SharedMemberTypes",
		Types: []typelib.Type{{
			Name: "SharedRecord", GUID: "{SHARED-RECORD-TYPE}", Kind: typelib.KindRecord,
		}},
	}
	sharedIdentity := sharedLibrary.Identity
	declaringLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DECLARING-MEMBER-TYPES-LIB}", Version: "1.0", LCID: "0"},
		Name: "DeclaringMemberTypes",
		References: []typelib.Identity{sharedIdentity},
		Types: []typelib.Type{{
			Name: "IMemberTypeReferences", GUID: "{MEMBER-TYPE-REFERENCES-IID}", Kind: typelib.KindInterface,
			Members: []typelib.Member{{
				Name: "Transform", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				ReturnType: "SharedRecord", ReturnTypeLibrary: &sharedIdentity,
				Parameters: []typelib.Parameter{{
					Name: "inputValue", Type: "SharedRecord", TypeLibrary: &sharedIdentity,
				}},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{sharedLibrary}); err != nil {
		t.Fatalf("register referenced type library: %v", err)
	}
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{declaringLibrary}); err != nil {
		t.Fatalf("register qualified member parameter and return types across registration batches: %v", err)
	}
}

func TestExternalMemberRegistrationRejectsMissingQualifiedParameterType(t *testing.T) {
	sharedIdentity := typelib.Identity{GUID: "{MISSING-MEMBER-TYPES-LIB}", Version: "1.0", LCID: "0"}
	declaringLibrary := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DECLARING-MISSING-MEMBER-TYPES-LIB}", Version: "1.0", LCID: "0"},
		Name: "DeclaringMissingMemberTypes",
		References: []typelib.Identity{sharedIdentity},
		Types: []typelib.Type{{
			Name: "IMissingMemberType", GUID: "{MISSING-MEMBER-TYPE-IID}", Kind: typelib.KindInterface,
			Members: []typelib.Member{{
				Name: "Consume", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{{Name: "value", Type: "MissingRecord", TypeLibrary: &sharedIdentity}},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.registerExternalTypeLibraries([]*typelib.Library{declaringLibrary})
	if err == nil || !strings.Contains(err.Error(), "not registered in referenced Type Library") {
		t.Fatalf("registration error = %v, want missing qualified type diagnostic", err)
	}
}


func TestRegisterSameNamedInterfacesAcrossLibrariesKeepsIdentityScopedMembers(t *testing.T) {
	newLibrary := func(guid, name string, dispid int32) *typelib.Library {
		return &typelib.Library{
			Identity: typelib.Identity{GUID: guid, Version: "1.0", LCID: "0"},
			Name: name,
			Types: []typelib.Type{{
				Name: "ISharedAutomation", GUID: "{SHARED-INTERFACE-IID}", Kind: typelib.KindDispatch,
				Members: []typelib.Member{{
					Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
					DISPID: dispid, HasDISPID: true,
				}},
			}},
		}
	}
	first := newLibrary("{SHARED-LIBRARY-A}", "SharedLibraryA", 101)
	second := newLibrary("{SHARED-LIBRARY-B}", "SharedLibraryB", 202)
	identityFor := func(library *typelib.Library) string {
		typ := library.Types[0]
		return (typelib.TypeIdentity{Library: library.Identity, GUID: typ.GUID, Name: typ.Name, Kind: typ.Kind}).Key()
	}
	firstIdentity, secondIdentity := identityFor(first), identityFor(second)

	for _, register := range []struct {
		name string
		run func(*EvaluationContext) error
	}{
		{
			name: "same atomic batch",
			run: func(ctx *EvaluationContext) error {
				return ctx.registerExternalTypeLibraries([]*typelib.Library{first, second})
			},
		},
		{
			name: "separate registration batches",
			run: func(ctx *EvaluationContext) error {
				if err := ctx.registerExternalTypeLibraries([]*typelib.Library{first}); err != nil {
					return err
				}
				return ctx.registerExternalTypeLibraries([]*typelib.Library{second})
			},
		},
	} {
		t.Run(register.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			if err := register.run(ctx); err != nil {
				t.Fatalf("register same-named interfaces: %v", err)
			}
			for identity, wantLibrary := range map[string]string{firstIdentity: "SharedLibraryA", secondIdentity: "SharedLibraryB"} {
				members := ctx.externalMembersByIdentity[identity]
				if members == nil || members[normalizeIdentifier("Ping")] == nil {
					t.Fatalf("identity %q has no Ping binding: %#v", identity, members)
				}
				bound := members[normalizeIdentifier("Ping")][string(typelib.InvokeMethod)]
				if bound == nil || bound.LibraryName != wantLibrary {
					t.Fatalf("identity %q Ping binding = %#v, want library %q", identity, bound, wantLibrary)
				}
			}
			// The name-only map is deliberately first-wins; it must not be
			// overwritten by the later same-named declaration.
			legacy := ctx.externalMembers[normalizeIdentifier("ISharedAutomation")][normalizeIdentifier("Ping")][string(typelib.InvokeMethod)]
			if legacy == nil || legacy.LibraryName != "SharedLibraryA" {
				t.Fatalf("legacy name fallback = %#v, want first declaration SharedLibraryA", legacy)
			}
			for _, tc := range []struct {
				libraryGUID string
				wantLibrary string
			}{
				{libraryGUID: "{SHARED-LIBRARY-A}", wantLibrary: "SharedLibraryA"},
				{libraryGUID: "{SHARED-LIBRARY-B}", wantLibrary: "SharedLibraryB"},
			} {
				host := &sameNameIdentityDispatchHost{libraryGUID: tc.libraryGUID}
				bound := ctx.registeredExternalMember(host, "Ping", typelib.InvokeMethod)
				if bound == nil || bound.LibraryName != tc.wantLibrary {
					t.Fatalf("identity-aware member lookup for %s = %#v, want %s", tc.libraryGUID, bound, tc.wantLibrary)
				}
				result, invoked, err := ctx.invokeRegisteredExternalMember(host, "Ping", &ast.CallExpression{})
				if err != nil || !invoked {
					t.Fatalf("identity-aware dispatch for %s: invoked=%v err=%v", tc.libraryGUID, invoked, err)
				}
				got, err := result.Text()
				if err != nil || got != tc.wantLibrary {
					t.Fatalf("identity-aware dispatch result = %q, %v; want %q", got, err, tc.wantLibrary)
				}
				if host.lastRequest.LibraryName != tc.wantLibrary || host.lastRequest.DISPID != map[string]int32{"SharedLibraryA": 101, "SharedLibraryB": 202}[tc.wantLibrary] {
					t.Fatalf("dispatch request = %#v, want library %s and its DISPID", host.lastRequest, tc.wantLibrary)
				}
				if host.lastRequest.TypeIdentity != host.VBATypeIdentity() ||
					host.lastRequest.TypeName != "ISharedAutomation" ||
					host.lastRequest.MemberName != "Ping" ||
					host.lastRequest.InvokeKind != runtime.DispatchInvokeMethod {
					t.Fatalf("dispatch request lost resolved interface/member identity: %#v", host.lastRequest)
				}
			}
		})
	}
}



func TestSameNamedExternalInterfacesPreserveNamedByRefArguments(t *testing.T) {
	newLibrary := func(guid, name string) *typelib.Library {
		return &typelib.Library{
			Identity: typelib.Identity{GUID: guid, Version: "1.0", LCID: "0"},
			Name: name,
			Types: []typelib.Type{{
				Name: "ISharedAutomation", GUID: "{SHARED-INTERFACE-IID}", Kind: typelib.KindDispatch,
				Members: []typelib.Member{{
					Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
					DISPID: 303, HasDISPID: true,
					Parameters: []typelib.Parameter{
						{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
						{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
					},
				}},
			}},
		}
	}
	libraries := []*typelib.Library{
		newLibrary("{NAMED-BYREF-LIB-A}", "NamedByRefA"),
		newLibrary("{NAMED-BYREF-LIB-B}", "NamedByRefB"),
	}
	for _, library := range libraries {
		t.Run(library.Name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.registerExternalTypeLibraries(libraries); err != nil {
				t.Fatalf("register same-named libraries together: %v", err)
			}
			host := &sameNameNamedByRefDispatchHost{libraryGUID: library.Identity.GUID}
			if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("counter", runtime.Long(1)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext("host.Mutate second:=counter, first:=counter")); err != nil {
				t.Fatalf("invoke named ByRef external member: %v", err)
			}
			if !host.observedAlias {
				t.Fatal("adapter did not observe aliased ByRef storage")
			}
			if host.lastRequest.LibraryName != library.Name ||
				host.lastRequest.TypeIdentity != host.VBATypeIdentity() ||
				host.lastRequest.DISPID != 303 {
				t.Fatalf("request selected wrong identity binding: %#v", host.lastRequest)
			}
			if len(host.lastRequest.Arguments) != 2 ||
				host.lastRequest.Arguments[0].Name != "first" ||
				host.lastRequest.Arguments[1].Name != "second" ||
				!host.lastRequest.Arguments[0].Named ||
				!host.lastRequest.Arguments[1].Named {
				t.Fatalf("named arguments were not mapped to declaration-order slots: %#v", host.lastRequest.Arguments)
			}
			value, err := ctx.Variables.Get("counter")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != 20 {
				t.Fatalf("ByRef writeback = %v, want 20", value)
			}
		})
	}
}


func TestOptionalOutExternalParameterEndToEnd(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{OPTIONAL-OUT-END-TO-END}", Version: "1.0", LCID: "0"},
		Name: "OptionalOutAutomation",
		Types: []typelib.Type{{
			Name: "IOptionalOutWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Fill", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{{
					Name: "result", Type: "Long", Direction: typelib.DirectionOut,
					ByReference: true, Optional: true,
				}},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	host := &optionalOutDispatchHost{}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext("host.Fill()\nhost.Fill result")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("invoke optional [out] external member: %v", err)
	}
	if len(host.requests) != 2 {
		t.Fatalf("host received %d calls, want omitted and supplied calls", len(host.requests))
	}
	omitted := host.requests[0].Arguments
	if len(omitted) != 1 || !omitted[0].Missing || omitted[0].Value.Kind() != runtime.MissingKind || omitted[0].ByReference || omitted[0].Reference != nil {
		t.Fatalf("omitted optional [out] argument = %#v", omitted)
	}
	supplied := host.requests[1].Arguments
	if len(supplied) != 1 || supplied[0].Missing || !supplied[0].ByReference || supplied[0].Reference == nil || supplied[0].Value.Kind() != runtime.EmptyKind {
		t.Fatalf("supplied optional [out] argument = %#v", supplied)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("caller variable after [out] writeback = %v, want 42", value)
	}
}

func TestOptionalInDefaultExternalParameterEndToEnd(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{OPTIONAL-IN-DEFAULT-END-TO-END}", Version: "1.0", LCID: "0"},
		Name: "OptionalInDefaultAutomation",
		Types: []typelib.Type{{
			Name: "IOptionalInWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Echo", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{{
					Name: "value", Type: "Long", Direction: typelib.DirectionIn,
					Optional: true, HasDefault: true, Default: int32(7),
				}},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
	host := &optionalInDefaultDispatchHost{}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("host.Echo()")); err != nil {
		t.Fatalf("invoke external member with omitted Optional [in] argument: %v", err)
	}
	if len(host.requests) != 1 || len(host.requests[0].Arguments) != 1 {
		t.Fatalf("host requests = %#v, want one call with one argument slot", host.requests)
	}
	argument := host.requests[0].Arguments[0]
	if !argument.Optional || !argument.HasDefault || !argument.Missing || argument.Value.Kind() != runtime.MissingKind {
		t.Fatalf("omitted Optional [in] argument = %#v, want Missing with optional/default metadata", argument)
	}
	if got, err := argument.Default.Int64(); err != nil || got != 7 {
		t.Fatalf("Optional [in] default = %v, %v; want 7", argument.Default, err)
	}
}

type optionalInDefaultDispatchHost struct {
	requests []runtime.DispatchRequest
}

func (*optionalInDefaultDispatchHost) VBATypeName() string { return "IOptionalInWidget" }

func (h *optionalInDefaultDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.requests = append(h.requests, request)
	return runtime.Empty(), nil
}


func TestExternalOptionalArgumentHolesPreserveFollowingArguments(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{OPTIONAL-ARGUMENT-HOLES}", Version: "1.0", LCID: "0"},
		Name: "OptionalArgumentHolesAutomation",
		Types: []typelib.Type{{
			Name: "IOptionalPairWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Combine", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{
					{Name: "first", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
					{Name: "second", Type: "Long", Direction: typelib.DirectionIn, Optional: true},
				},
			}},
		}},
	}
	for _, source := range []struct {
		name string
		call string
	}{
		{name: "positional hole", call: "host.Combine(, 12)"},
		{name: "named second", call: "host.Combine second:=12"},
	} {
		t.Run(source.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
			host := &optionalPairDispatchHost{}
			if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
			if err := ctx.Execute(parseStatementsForContext(source.call)); err != nil {
				t.Fatalf("invoke with omitted first Optional argument: %v", err)
			}
			if len(host.requests) != 1 || len(host.requests[0].Arguments) != 2 {
				t.Fatalf("dispatch requests = %#v, want one call with two declaration-order slots", host.requests)
			}
			first, second := host.requests[0].Arguments[0], host.requests[0].Arguments[1]
			if !first.Missing || first.Value.Kind() != runtime.MissingKind || !first.Optional {
				t.Fatalf("first slot = %#v, want omitted Optional Missing", first)
			}
			if second.Missing || second.Value.Kind() != runtime.LongKind {
				t.Fatalf("second slot = %#v, want supplied Long", second)
			}
			if got, _ := second.Value.Int64(); got != 12 {
				t.Fatalf("second slot value = %v, want 12", second.Value)
			}
			if second.Name != "second" {
				t.Fatalf("second slot name = %q, want declaration name second", second.Name)
			}
			if source.name == "named second" && !second.Named {
				t.Fatalf("named argument metadata lost: %#v", second)
			}
		})
	}
}


type argumentShapeDispatchHost struct {
	requests []runtime.DispatchRequest
}

func (*argumentShapeDispatchHost) VBATypeName() string { return "IArgumentShapeWidget" }

func (h *argumentShapeDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.requests = append(h.requests, request)
	return runtime.Empty(), nil
}

func TestExternalInvalidArgumentShapesFailBeforeEvaluationOrDispatch(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-INVALID-ARGUMENT-SHAPES}", Version: "1.0", LCID: "0"},
		Name: "ExternalInvalidArgumentShapes",
		Types: []typelib.Type{{
			Name: "IArgumentShapeWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Combine", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{
					{Name: "first", Type: "Long", Direction: typelib.DirectionIn},
					{Name: "second", Type: "Long", Direction: typelib.DirectionIn, Optional: true},
				},
			}},
		}},
	}
	for _, source := range []struct {
		name string
		call string
	}{
		{name: "unknown named argument", call: "host.Combine(NextValue(), unknown:=1)"},
		{name: "duplicate named argument", call: "host.Combine(first:=NextValue(), FIRST:=2)"},
		{name: "positional after named argument", call: "host.Combine(first:=1, NextValue())"},
	} {
		t.Run(source.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatal(err) }
			host := &argumentShapeDispatchHost{}
			if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
			if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
			module := &ast.Module{Declarations: []ast.Declaration{
				procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
					"sequence = sequence + 1\nNextValue = sequence"),
			}}
			if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
			if err := ctx.Execute(parseStatementsForContext(source.call)); err == nil {
				t.Fatalf("%s: expected argument binding error", source.name)
			}
			if len(host.requests) != 0 {
				t.Fatalf("%s dispatched despite invalid argument shape: %#v", source.name, host.requests)
			}
			value, err := ctx.Resolve("sequence")
			if err != nil { t.Fatal(err) }
			if got, _ := value.Int64(); got != 0 {
				t.Fatalf("%s evaluated an argument before rejecting the call: sequence = %d, want 0", source.name, got)
			}
		})
	}
}

type optionalPairDispatchHost struct {
	requests []runtime.DispatchRequest
}

func (*optionalPairDispatchHost) VBATypeName() string { return "IOptionalPairWidget" }

func (h *optionalPairDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.requests = append(h.requests, request)
	return runtime.Empty(), nil
}

type optionalOutDispatchHost struct {
	requests []runtime.DispatchRequest
}

func (*optionalOutDispatchHost) VBATypeName() string { return "IOptionalOutWidget" }

func (h *optionalOutDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.requests = append(h.requests, request)
	if len(request.Arguments) != 1 {
		return runtime.Variant{}, fmt.Errorf("got %d arguments, want 1", len(request.Arguments))
	}
	argument := request.Arguments[0]
	if !argument.Missing {
		if argument.Reference == nil {
			return runtime.Variant{}, fmt.Errorf("supplied [out] argument has no caller reference")
		}
		if err := argument.Reference.Write(runtime.Long(42)); err != nil {
			return runtime.Variant{}, err
		}
	}
	return runtime.Empty(), nil
}

type sameNameNamedByRefDispatchHost struct {
	libraryGUID string
	lastRequest runtime.DispatchRequest
	observedAlias bool
}

func (*sameNameNamedByRefDispatchHost) VBATypeName() string { return "ISharedAutomation" }

func (h *sameNameNamedByRefDispatchHost) VBATypeIdentity() string {
	return (typelib.TypeIdentity{
		Library: typelib.Identity{GUID: h.libraryGUID, Version: "1.0", LCID: "0"},
		GUID: "{SHARED-INTERFACE-IID}", Name: "ISharedAutomation", Kind: typelib.KindDispatch,
	}).Key()
}

func (h *sameNameNamedByRefDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.lastRequest = request
	if len(request.Arguments) != 2 || request.Arguments[0].Reference == nil || request.Arguments[1].Reference == nil {
		return runtime.Variant{}, fmt.Errorf("expected two ByRef references")
	}
	firstIdentity, firstOK := request.Arguments[0].Reference.(runtime.DispatchReferenceIdentity)
	secondIdentity, secondOK := request.Arguments[1].Reference.(runtime.DispatchReferenceIdentity)
	h.observedAlias = firstOK && secondOK &&
		firstIdentity.DispatchReferenceIdentity() == secondIdentity.DispatchReferenceIdentity()
	if err := request.Arguments[0].Reference.Write(runtime.Long(10)); err != nil {
		return runtime.Variant{}, err
	}
	if err := request.Arguments[1].Reference.Write(runtime.Long(20)); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Empty(), nil
}

type sameNameIdentityDispatchHost struct {
	libraryGUID string
	lastRequest runtime.DispatchRequest
}

func (*sameNameIdentityDispatchHost) VBATypeName() string { return "ISharedAutomation" }

func (h *sameNameIdentityDispatchHost) VBATypeIdentity() string {
	return (typelib.TypeIdentity{
		Library: typelib.Identity{GUID: h.libraryGUID, Version: "1.0", LCID: "0"},
		GUID: "{SHARED-INTERFACE-IID}", Name: "ISharedAutomation", Kind: typelib.KindDispatch,
	}).Key()
}

func (h *sameNameIdentityDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.lastRequest = request
	return runtime.String(request.LibraryName), nil
}


func TestExternalMixedPositionalNamedArgumentsPreserveOptionalHoleAndSourceOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	parameters := []typelib.Parameter{
		{Name: "first", Type: "Long", Direction: typelib.DirectionIn},
		{Name: "middle", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
		{Name: "last", Type: "Long", Direction: typelib.DirectionIn},
	}
	bound := &semantic.BoundExternalMember{
		TypeName: "IExternal",
		Member: typelib.Member{Name: "Combine", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: parameters},
	}
	call, ok := parseExpressionForContext("Combine(NextValue(), last:=NextValue())").(*ast.CallExpression)
	if !ok {
		t.Fatal("expected CallExpression")
	}
	slots, err := ctx.evaluateExternalArgumentSlots(call.Arguments, bound)
	if err != nil {
		t.Fatalf("evaluate mixed external arguments: %v", err)
	}
	if len(slots) != 3 {
		t.Fatalf("got %d slots, want 3", len(slots))
	}
	first, err := slots[0].Value.(runtime.Variant).Int64()
	if err != nil || first != 1 || slots[0].Named {
		t.Fatalf("first positional slot = %v, named=%v, err=%v; want 1/false", first, slots[0].Named, err)
	}
	if !slots[1].Missing || slots[1].Value.(runtime.Variant).Kind() != runtime.MissingKind || !slots[1].Parameter.Optional {
		t.Fatalf("omitted middle Optional slot = %#v", slots[1])
	}
	last, err := slots[2].Value.(runtime.Variant).Int64()
	if err != nil || last != 2 || !slots[2].Named {
		t.Fatalf("last named slot = %v, named=%v, err=%v; want 2/true", last, slots[2].Named, err)
	}
	if len(slots[0].SourceIndices) != 1 || slots[0].SourceIndices[0] != 0 ||
		len(slots[1].SourceIndices) != 0 ||
		len(slots[2].SourceIndices) != 1 || slots[2].SourceIndices[0] != 1 {
		t.Fatalf("source mapping = %#v / %#v / %#v", slots[0].SourceIndices, slots[1].SourceIndices, slots[2].SourceIndices)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := sequence.Int64(); err != nil || got != 2 {
		t.Fatalf("source expressions executed %v times, err=%v; want 2", sequence, err)
	}
}


type mixedArgumentWidgetDispatchHost struct {
	requests []runtime.DispatchRequest
}

func (*mixedArgumentWidgetDispatchHost) VBATypeName() string { return "IMixedArgumentWidget" }

func (h *mixedArgumentWidgetDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.requests = append(h.requests, request)
	return runtime.Empty(), nil
}

func TestExternalMixedPositionalNamedCallReachesDispatchInParameterOrder(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-MIXED-POSITIONAL-NAMED}", Version: "1.0", LCID: "0"},
		Name: "ExternalMixedPositionalNamed",
		Types: []typelib.Type{{
			Name: "IMixedArgumentWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Combine", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{
					{Name: "first", Type: "Long", Direction: typelib.DirectionIn},
					{Name: "middle", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
					{Name: "last", Type: "Long", Direction: typelib.DirectionIn},
				},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	host := &mixedArgumentWidgetDispatchHost{}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("host.Combine(NextValue(), last:=NextValue())")); err != nil {
		t.Fatalf("execute mixed external call: %v", err)
	}
	if len(host.requests) != 1 || len(host.requests[0].Arguments) != 3 {
		t.Fatalf("dispatch requests = %#v, want one call with three declaration-order slots", host.requests)
	}
	arguments := host.requests[0].Arguments
	first, middle, last := arguments[0], arguments[1], arguments[2]
	if first.Name != "first" || first.Missing || first.Value.Kind() != runtime.LongKind || first.Named {
		t.Fatalf("first dispatch slot = %#v", first)
	}
	if got, _ := first.Value.Int64(); got != 1 {
		t.Fatalf("first dispatch value = %d, want 1", got)
	}
	if middle.Name != "middle" || !middle.Missing || middle.Value.Kind() != runtime.MissingKind || !middle.Optional {
		t.Fatalf("middle dispatch slot = %#v, want Optional Missing", middle)
	}
	if last.Name != "last" || last.Missing || last.Value.Kind() != runtime.LongKind || !last.Named {
		t.Fatalf("last dispatch slot = %#v, want named Long", last)
	}
	if got, _ := last.Value.Int64(); got != 2 {
		t.Fatalf("last dispatch value = %d, want 2", got)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sequence.Int64(); got != 2 {
		t.Fatalf("argument expressions executed %d times, want 2", got)
	}
}


type mixedOptionalByRefDispatchHost struct {
	requests []runtime.DispatchRequest
}

func (*mixedOptionalByRefDispatchHost) VBATypeName() string { return "IMixedByRefWidget" }

func (h *mixedOptionalByRefDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.requests = append(h.requests, request)
	if len(request.Arguments) != 3 {
		return runtime.Variant{}, fmt.Errorf("got %d arguments, want 3", len(request.Arguments))
	}
	if request.Arguments[0].Reference == nil || request.Arguments[2].Reference == nil {
		return runtime.Variant{}, fmt.Errorf("expected ByRef references at first and last slots")
	}
	if err := request.Arguments[0].Reference.Write(runtime.Long(10)); err != nil {
		return runtime.Variant{}, err
	}
	if err := request.Arguments[2].Reference.Write(runtime.Long(20)); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Empty(), nil
}

func TestExternalMixedNamedByRefArgumentsWriteBackAcrossOptionalHole(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-MIXED-BYREF-OPTIONAL-HOLE}", Version: "1.0", LCID: "0"},
		Name: "ExternalMixedByRefOptionalHole",
		Types: []typelib.Type{{
			Name: "IMixedByRefWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Update", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{
					{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
					{Name: "middle", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
					{Name: "last", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	host := &mixedOptionalByRefDispatchHost{}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("firstValue", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("lastValue", runtime.Long(2)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("host.Update firstValue, last:=lastValue")); err != nil {
		t.Fatalf("execute mixed named ByRef call: %v", err)
	}
	if len(host.requests) != 1 || len(host.requests[0].Arguments) != 3 {
		t.Fatalf("dispatch requests = %#v", host.requests)
	}
	arguments := host.requests[0].Arguments
	if arguments[0].Reference == nil || arguments[0].Missing || arguments[0].Named {
		t.Fatalf("first ByRef slot = %#v", arguments[0])
	}
	if !arguments[1].Missing || arguments[1].Value.Kind() != runtime.MissingKind || !arguments[1].Optional {
		t.Fatalf("middle Optional slot = %#v", arguments[1])
	}
	if arguments[2].Reference == nil || arguments[2].Missing || !arguments[2].Named {
		t.Fatalf("last named ByRef slot = %#v", arguments[2])
	}
	first, err := ctx.Resolve("firstValue")
	if err != nil {
		t.Fatal(err)
	}
	last, err := ctx.Resolve("lastValue")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Int64(); got != 10 {
		t.Fatalf("first caller variable = %v, want 10", first)
	}
	if got, _ := last.Int64(); got != 20 {
		t.Fatalf("last caller variable = %v, want 20", last)
	}
}


type mixedOptionalAliasedByRefDispatchHost struct {
	request runtime.DispatchRequest
	aliasObserved bool
	secondReadAfterFirstWrite runtime.Variant
}

func (*mixedOptionalAliasedByRefDispatchHost) VBATypeName() string { return "IMixedAliasWidget" }

func (h *mixedOptionalAliasedByRefDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.request = request
	if len(request.Arguments) != 3 {
		return runtime.Variant{}, fmt.Errorf("got %d arguments, want 3", len(request.Arguments))
	}
	first, firstOK := request.Arguments[0].Reference.(runtime.DispatchReferenceIdentity)
	last, lastOK := request.Arguments[2].Reference.(runtime.DispatchReferenceIdentity)
	h.aliasObserved = firstOK && lastOK && first.DispatchReferenceIdentity() == last.DispatchReferenceIdentity()
	if !h.aliasObserved {
		return runtime.Variant{}, fmt.Errorf("positional and named ByRef arguments do not share identity")
	}
	if err := request.Arguments[0].Reference.Write(runtime.Long(11)); err != nil {
		return runtime.Variant{}, err
	}
	value, err := request.Arguments[2].Reference.Read()
	if err != nil {
		return runtime.Variant{}, err
	}
	h.secondReadAfterFirstWrite = value
	if got, _ := value.Int64(); got != 11 {
		return runtime.Variant{}, fmt.Errorf("second alias read %v after first write, want 11", value)
	}
	if err := request.Arguments[2].Reference.Write(runtime.Long(22)); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Empty(), nil
}

func TestExternalMixedPositionalNamedByRefAliasesShareIdentityAcrossOptionalHole(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-MIXED-ALIASED-BYREF}", Version: "1.0", LCID: "0"},
		Name: "ExternalMixedAliasedByRef",
		Types: []typelib.Type{{
			Name: "IMixedAliasWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Update", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{
					{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
					{Name: "middle", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
					{Name: "last", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	host := &mixedOptionalAliasedByRefDispatchHost{}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedValue", runtime.Long(3)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("host.Update sharedValue, last:=sharedValue")); err != nil {
		t.Fatalf("execute aliased mixed ByRef call: %v", err)
	}
	if !host.aliasObserved {
		t.Fatal("host did not observe one shared ByRef identity")
	}
	if len(host.request.Arguments) != 3 ||
		host.request.Arguments[0].Named ||
		host.request.Arguments[1].Value.Kind() != runtime.MissingKind ||
		!host.request.Arguments[1].Missing ||
		!host.request.Arguments[2].Named {
		t.Fatalf("dispatch slot metadata/order = %#v", host.request.Arguments)
	}
	if got, _ := host.secondReadAfterFirstWrite.Int64(); got != 11 {
		t.Fatalf("second alias observed %d after first write, want 11", got)
	}
	value, err := ctx.Resolve("sharedValue")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 22 {
		t.Fatalf("caller shared variable after aliased writes = %d, want 22", got)
	}
}


type multipleOptionalHoleDispatchHost struct {
	request runtime.DispatchRequest
}

func (*multipleOptionalHoleDispatchHost) VBATypeName() string { return "IMultipleOptionalHoleWidget" }

func (h *multipleOptionalHoleDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.request = request
	return runtime.Empty(), nil
}

func TestExternalMultipleOptionalHolesPreserveNamedTrailingArgument(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-MULTIPLE-OPTIONAL-HOLES}", Version: "1.0", LCID: "0"},
		Name: "ExternalMultipleOptionalHoles",
		Types: []typelib.Type{{
			Name: "IMultipleOptionalHoleWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Combine", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{
					{Name: "first", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
					{Name: "second", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
					{Name: "last", Type: "Long", Direction: typelib.DirectionIn},
				},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	host := &multipleOptionalHoleDispatchHost{}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("host.Combine(, , last:=NextValue())")); err != nil {
		t.Fatalf("execute call with multiple Optional holes: %v", err)
	}
	arguments := host.request.Arguments
	if len(arguments) != 3 {
		t.Fatalf("dispatch arguments = %#v, want three declaration-order slots", arguments)
	}
	for i := 0; i < 2; i++ {
		if !arguments[i].Missing || arguments[i].Value.Kind() != runtime.MissingKind || !arguments[i].Optional || arguments[i].Reference != nil {
			t.Errorf("optional hole %d = %#v, want Missing Optional without reference", i+1, arguments[i])
		}
	}
	last := arguments[2]
	if last.Name != "last" || last.Missing || !last.Named || last.Value.Kind() != runtime.LongKind {
		t.Fatalf("trailing named argument = %#v", last)
	}
	if got, _ := last.Value.Int64(); got != 1 {
		t.Fatalf("trailing named value = %d, want 1", got)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sequence.Int64(); got != 1 {
		t.Fatalf("trailing expression evaluated %d times, want exactly once", got)
	}
}


type mixedByValSnapshotAndByRefAliasDispatchHost struct {
	request runtime.DispatchRequest
	byValBefore runtime.Variant
	byValAfter runtime.Variant
	aliasObserved bool
}

func (*mixedByValSnapshotAndByRefAliasDispatchHost) VBATypeName() string { return "IMixedSnapshotAliasWidget" }

func (h *mixedByValSnapshotAndByRefAliasDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.request = request
	if len(request.Arguments) != 4 {
		return runtime.Variant{}, fmt.Errorf("got %d arguments, want 4", len(request.Arguments))
	}
	byVal := request.Arguments[1]
	if byVal.ByReference || byVal.Reference != nil {
		return runtime.Variant{}, fmt.Errorf("ByVal snapshot unexpectedly carries a reference: %#v", byVal)
	}
	h.byValBefore = byVal.Value.Clone()
	first, firstOK := request.Arguments[0].Reference.(runtime.DispatchReferenceIdentity)
	last, lastOK := request.Arguments[3].Reference.(runtime.DispatchReferenceIdentity)
	h.aliasObserved = firstOK && lastOK && first.DispatchReferenceIdentity() == last.DispatchReferenceIdentity()
	if !h.aliasObserved {
		return runtime.Variant{}, fmt.Errorf("ByRef arguments do not share caller storage identity")
	}
	if err := request.Arguments[0].Reference.Write(runtime.Long(31)); err != nil {
		return runtime.Variant{}, err
	}
	h.byValAfter = request.Arguments[1].Value.Clone()
	if before, _ := h.byValBefore.Int64(); before != 3 {
		return runtime.Variant{}, fmt.Errorf("ByVal snapshot before ByRef write = %d, want 3", before)
	}
	if after, _ := h.byValAfter.Int64(); after != 3 {
		return runtime.Variant{}, fmt.Errorf("ByVal snapshot changed after ByRef write = %d, want 3", after)
	}
	if err := request.Arguments[3].Reference.Write(runtime.Long(42)); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Empty(), nil
}

func TestExternalMixedByValSnapshotIsolatedFromRepeatedByRefAliases(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-BYVAL-SNAPSHOT-BYREF-ALIASES}", Version: "1.0", LCID: "0"},
		Name: "ExternalByValSnapshotByRefAliases",
		Types: []typelib.Type{{
			Name: "IMixedSnapshotAliasWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{
					{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
					{Name: "snapshot", Type: "Long", Direction: typelib.DirectionIn},
					{Name: "middle", Type: "Variant", Direction: typelib.DirectionIn, Optional: true},
					{Name: "last", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	host := &mixedByValSnapshotAndByRefAliasDispatchHost{}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedValue", runtime.Long(3)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("host.Mutate sharedValue, snapshot:=sharedValue, last:=sharedValue")); err != nil {
		t.Fatalf("execute mixed ByVal/ByRef call: %v", err)
	}
	if !host.aliasObserved {
		t.Fatal("host did not observe aliased ByRef references")
	}
	arguments := host.request.Arguments
	if len(arguments) != 4 || arguments[0].Reference == nil || arguments[0].Named ||
		arguments[1].ByReference || arguments[1].Reference != nil || !arguments[1].Named ||
		!arguments[2].Missing || arguments[2].Value.Kind() != runtime.MissingKind ||
		arguments[3].Reference == nil || !arguments[3].Named {
		t.Fatalf("mixed dispatch argument slots = %#v", arguments)
	}
	value, err := ctx.Resolve("sharedValue")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("caller variable after aliased ByRef writes = %d, want 42", got)
	}
}


type invalidByRefWriteDispatchHost struct{}

func (*invalidByRefWriteDispatchHost) VBATypeName() string { return "IInvalidByRefWriteWidget" }

func (*invalidByRefWriteDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if len(request.Arguments) != 1 || request.Arguments[0].Reference == nil {
		return runtime.Variant{}, errors.New("expected one ByRef argument")
	}
	// A Long caller variable must reject this non-numeric String without
	// publishing a partially converted value.
	return runtime.Variant{}, request.Arguments[0].Reference.Write(runtime.String("not a number"))
}

func TestExternalByRefWriteConversionFailurePreservesCallerValue(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-BYREF-WRITE-CONVERSION-FAILURE}", Version: "1.0", LCID: "0"},
		Name: "ExternalByRefWriteConversionFailure",
		Types: []typelib.Type{{
			Name: "IInvalidByRefWriteWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Update", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{{
					Name: "value", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true,
				}},
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(&invalidByRefWriteDispatchHost{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("value", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	// Accepting a typed ByRef write requires caller storage that declares a
	// type; an untyped Variant cell legitimately accepts the String as-is.
	if err := ctx.Variables.DeclareTyped("typedValue", runtime.Long(5), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	err := ctx.Execute(parseStatementsForContext("host.Update typedValue"))
	if !errors.Is(err, runtime.ErrDispatchReferenceWrite) {
		t.Fatalf("execution error = %v, want ErrDispatchReferenceWrite", err)
	}
	typed, resolveTypedErr := ctx.Resolve("typedValue")
	if resolveTypedErr != nil {
		t.Fatal(resolveTypedErr)
	}
	if got, _ := typed.Int64(); got != 5 {
		t.Fatalf("caller variable after rejected ByRef write = %v, want original Long 5", typed)
	}
}

func TestExternalPropertyReferenceIdentityDeclinesNonComparableReceiver(t *testing.T) {
	// runtime.Object is intentionally opaque and can contain non-comparable
	// dynamic values. Such receivers cannot safely participate in a map key
	// used to coalesce caller-storage aliases.
	receiver := map[string]any{"state": []int{1, 2, 3}}
	if identity := externalPropertyReferenceIdentity(receiver, nil, "Value", nil); identity != nil {
		t.Fatalf("non-comparable receiver identity = %#v, want nil fallback", identity)
	}
}

func TestExternalPropertyReferenceIdentityIsStableForComparableReceiver(t *testing.T) {
	type receiver struct{ id int }
	host := &receiver{id: 7}
	first := externalPropertyReferenceIdentity(host, nil, "Value", nil)
	second := externalPropertyReferenceIdentity(host, nil, "value", nil)
	if first == nil || second == nil {
		t.Fatal("comparable receiver should produce a sharedable identity")
	}
	if first != second {
		t.Fatalf("case-insensitive property identity differs: %#v != %#v", first, second)
	}
	other := &receiver{id: 7}
	third := externalPropertyReferenceIdentity(other, nil, "Value", nil)
	if first == third {
		t.Fatal("distinct receiver pointers must not share property identity")
	}
}
