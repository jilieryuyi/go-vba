package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type automationEventTestReference struct {
	value runtime.Variant
}

func (r *automationEventTestReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *automationEventTestReference) Write(value runtime.Variant) error {
	r.value = value.Clone()
	return nil
}

type automationEventTestSource struct {
	handler func([]runtime.AutomationEventArgument) error
}

func (*automationEventTestSource) VBATypeName() string { return "WidgetClass" }

func (s *automationEventTestSource) SubscribeAutomationEvent(_ string, handler func([]runtime.AutomationEventArgument) error) (func(), error) {
	s.handler = handler
	return func() { s.handler = nil }, nil
}

func (s *automationEventTestSource) fire(arguments []runtime.AutomationEventArgument) error {
	if s.handler == nil {
		return nil
	}
	return s.handler(arguments)
}

func TestWithEventsAutomationEventWritesBackByRefArgument(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION-EVENT-BYREF}", Version: "1.0", LCID: "0"},
		Name: "AutomationEventByRef",
		Types: []typelib.Type{
			{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true, Members: []typelib.Member{
				{Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
					{Name: "value", Type: "LONG", Direction: typelib.DirectionInOut, ByReference: true},
				}},
			}},
			{Name: "WidgetClass", Kind: typelib.KindCoClass, SourceInterfaces: []string{"IWidgetEvents"}},
		},
	}
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register Type Library: %v", err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	sinkModule := &ast.Module{
		Name: "AutomationEventSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "widget", Type: &ast.TypeReference{Name: "WidgetClass", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "widget_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("value = value + 5"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkModule); err != nil {
		t.Fatalf("register sink class: %v", err)
	}
	sinkValue, err := ctx.Evaluate(parseExpressionForContext("New AutomationEventSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	sinkObject, err := sinkValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	sink := sinkObject.(*classInstance)
	source := &automationEventTestSource{}
	storage := sink.fields.values["widget"]
	if storage == nil {
		t.Fatal("WithEvents field storage not initialized")
	}
	if err := sink.bindWithEvents("widget", storage, runtime.ObjectValue(source), ast.SetAssignment); err != nil {
		t.Fatalf("bind Automation event source: %v", err)
	}
	reference := &automationEventTestReference{value: runtime.Long(10)}
	if err := source.fire([]runtime.AutomationEventArgument{{
		Value: runtime.Long(10), ByReference: true, Direction: "inout", Reference: reference,
	}}); err != nil {
		t.Fatalf("dispatch Automation event: %v", err)
	}
	if err := source.fire([]runtime.AutomationEventArgument{{
		Value: runtime.Long(10), ByReference: true, Direction: "inout", Reference: reference,
	}}); err != nil {
		t.Fatalf("dispatch Automation event: %v", err)
	}
	got, err := reference.Read()
	if err != nil {
		t.Fatal(err)
	}
	number, err := got.Int64()
	if err != nil || number != 15 {
		t.Fatalf("ByRef [in,out] event argument = %v, %v; want 15", got, err)
	}

	// A source [in] argument may be passed to a VBA ByRef handler through a
	// temporary cell, but must not be written back to the host.
	inputOnly := &automationEventTestReference{value: runtime.Long(20)}
	if err := source.fire([]runtime.AutomationEventArgument{{
		Value: runtime.Long(20), ByReference: true, Direction: "in", Reference: inputOnly,
	}}); err != nil {
		t.Fatalf("dispatch input-only Automation event: %v", err)
	}
	got, err = inputOnly.Read()
	if err != nil {
		t.Fatal(err)
	}
	number, err = got.Int64()
	if err != nil || number != 20 {
		t.Fatalf("ByRef [in] event argument = %v, %v; want unchanged 20", got, err)
	}
}
