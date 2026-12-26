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

type automationEventCountingReference struct {
	value  runtime.Variant
	reads  int
	writes int
}

func (r *automationEventCountingReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *automationEventCountingReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestAutomationEventMissingByRefArgumentDoesNotReadOrWriteReference(t *testing.T) {
	reference := &automationEventCountingReference{value: runtime.Long(31)}
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef, Optional: true}}
	source := []runtime.AutomationEventArgument{{
		Value: runtime.Missing(), Missing: true, Optional: true,
		ByReference: true, Direction: "inout", Reference: reference,
	}}
	updated := []HostCallArgument{{Value: runtime.Long(99)}}

	if err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated); err != nil {
		t.Fatalf("write back Missing Optional argument: %v", err)
	}
	if reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("Missing Optional reference accessed: reads=%d writes=%d; want neither", reference.reads, reference.writes)
	}
	if got, err := reference.value.Int64(); err != nil || got != 31 {
		t.Fatalf("Missing Optional reference value = %v, %v; want unchanged 31", reference.value, err)
	}
}

type automationEventIdentifiedReference struct {
	value   *runtime.Variant
	identity string
	reads   *int
	writes  *int
}

func (r *automationEventIdentifiedReference) Read() (runtime.Variant, error) {
	(*r.reads)++
	return r.value.Clone(), nil
}

func (r *automationEventIdentifiedReference) Write(value runtime.Variant) error {
	(*r.writes)++
	*r.value = value.Clone()
	return nil
}

func (r *automationEventIdentifiedReference) AutomationEventReferenceIdentity() any {
	return r.identity
}

type automationEventTestSource struct {
	handler      func([]runtime.AutomationEventArgument) error
	afterHandler func() error
}

func (*automationEventTestSource) VBATypeName() string { return "WidgetClass" }

func (s *automationEventTestSource) SubscribeAutomationEvent(_ string, handler func([]runtime.AutomationEventArgument) error) (func(), error) {
	s.handler = handler
	return func() { s.handler = nil }, nil
}

func (s *automationEventTestSource) fire(arguments []runtime.AutomationEventArgument) error {
	if s.handler != nil {
		if err := s.handler(arguments); err != nil {
			return err
		}
	}
	if s.afterHandler != nil {
		return s.afterHandler()
	}
	return nil
}


type automationEventFailingReference struct {
	value runtime.Variant
	err   error
}

func (r *automationEventFailingReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *automationEventFailingReference) Write(value runtime.Variant) error {
	if r.err != nil {
		return r.err
	}
	r.value = value.Clone()
	return nil
}

func TestAutomationEventByRefWriteBackRollsBackEarlierWrites(t *testing.T) {
	first := &automationEventTestReference{value: runtime.Long(10)}
	second := &automationEventFailingReference{value: runtime.Long(20), err: errors.New("write rejected")}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{ByReference: true, Direction: "inout", Reference: first},
		{ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{
		{Value: runtime.Long(11)},
		{Value: runtime.Long(22)},
	}
	err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated)
	if err == nil {
		t.Fatal("expected write-back failure")
	}
	if !strings.Contains(err.Error(), "second") {
		t.Fatalf("write-back error = %v; want failing parameter name", err)
	}
	got, _ := first.Read()
	number, convErr := got.Int64()
	if convErr != nil || number != 10 {
		t.Fatalf("first reference after rollback = %v, %v; want 10", got, convErr)
	}
	if number, _ := second.value.Int64(); number != 20 {
		t.Fatalf("second reference = %v; want unchanged 20", second.value)
	}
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
	// The source's post-handler hook runs before fire returns. It observes
	// caller storage directly, proving ByRef write-back is synchronous.
	source.afterHandler = func() error {
		number, err := reference.value.Int64()
		if err != nil {
			return err
		}
		if number != 15 {
			return fmt.Errorf("caller storage at callback return = %d, want 15", number)
		}
		return nil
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


type automationEventNthWriteFailureReference struct {
	value runtime.Variant
	writes int
	failAt int
}

func (r *automationEventNthWriteFailureReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *automationEventNthWriteFailureReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == r.failAt {
		return errors.New("injected aliased write failure")
	}
	r.value = value.Clone()
	return nil
}

func TestAutomationEventByRefAliasedArgumentsRollbackToOriginalValue(t *testing.T) {
	reference := &automationEventNthWriteFailureReference{value: runtime.Long(10), failAt: 1}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{ByReference: true, Direction: "inout", Reference: reference},
		{ByReference: true, Direction: "inout", Reference: reference},
	}
	updated := []HostCallArgument{
		{Value: runtime.Long(11)},
		{Value: runtime.Long(22)},
	}
	err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated)
	if err == nil {
		t.Fatal("expected unique aliased host write to fail")
	}
	if reference.writes != 2 {
		t.Fatalf("aliased reference writes including rollback = %d; want 2", reference.writes)
	}
	got, readErr := reference.Read()
	if readErr != nil {
		t.Fatal(readErr)
	}
	number, convErr := got.Int64()
	if convErr != nil || number != 10 {
		t.Fatalf("aliased reference after rollback = %v, %v; want original 10", got, convErr)
	}
}


func TestAutomationEventByRefAliasesShareOneVBAStorageCell(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "AutomationEventAliasSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Handle",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register alias sink: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New AutomationEventAliasSink"))
	if err != nil {
		t.Fatalf("create alias sink: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	sink := object.(*classInstance)
	handler := sink.findProcedure("Handle", ast.SubProcedure)
	storage := runtime.Long(10)
	reads, writes := 0, 0
	firstReference := &automationEventIdentifiedReference{value: &storage, identity: "shared-cell", reads: &reads, writes: &writes}
	secondReference := &automationEventIdentifiedReference{value: &storage, identity: "shared-cell", reads: &reads, writes: &writes}
	source := []runtime.AutomationEventArgument{
		{Value: runtime.Long(10), ByReference: true, Direction: "inout", Reference: firstReference},
		{Value: runtime.Long(10), ByReference: true, Direction: "inout", Reference: secondReference},
	}
	staged, err := automationEventStagedReferences("Source", "Changed", handler.Parameters, source)
	if err != nil {
		t.Fatalf("stage event references: %v", err)
	}
	supplied := []HostCallArgument{
		{Value: runtime.Long(10), Reference: staged[0]},
		{Value: runtime.Long(10), Reference: staged[1]},
	}
	_, updated, err := sink.invokeNamedProcedure(handler, supplied)
	if err != nil {
		t.Fatalf("invoke aliased event handler: %v", err)
	}
	for i := range updated {
		number, convErr := updated[i].Value.Int64()
		if convErr != nil || number != 12 {
			t.Fatalf("updated aliased parameter %d = %v, %v; want 12", i+1, updated[i].Value, convErr)
		}
	}
	if err := writeBackAutomationEventArguments("widget", "Changed", handler.Parameters, source, updated); err != nil {
		t.Fatalf("write back aliased event arguments: %v", err)
	}
	number, convErr := storage.Int64()
	if convErr != nil || number != 12 {
		t.Fatalf("host alias value = %v, %v; want 12", storage, convErr)
	}
	if reads != 1 || writes != 1 {
		t.Fatalf("host alias accesses = reads %d, writes %d; want one snapshot and one write", reads, writes)
	}
}

func TestAutomationEventByRefAliasedArgumentsUseParameterOrder(t *testing.T) {
	reference := &automationEventTestReference{value: runtime.Long(10)}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{ByReference: true, Direction: "inout", Reference: reference},
		{ByReference: true, Direction: "inout", Reference: reference},
	}
	updated := []HostCallArgument{
		{Value: runtime.Long(11)},
		{Value: runtime.Long(22)},
	}
	if err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated); err != nil {
		t.Fatalf("write aliased arguments: %v", err)
	}
	got, err := reference.Read()
	if err != nil {
		t.Fatal(err)
	}
	number, err := got.Int64()
	if err != nil || number != 22 {
		t.Fatalf("aliased reference after ordered writes = %v, %v; want last parameter value 22", got, err)
	}
}

type automationEventRollbackFailureReference struct {
	value       runtime.Variant
	writes      int
	writeErr    error
	rollbackErr error
}

func (r *automationEventRollbackFailureReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

// Write fails on the first attempt (the committed write) and again on the
// second (the rollback), because one physical location is committed and rolled
// back at most once regardless of how many parameters alias it.
func (r *automationEventRollbackFailureReference) Write(value runtime.Variant) error {
	r.writes++
	switch r.writes {
	case 1:
		return r.writeErr
	case 2:
		return r.rollbackErr
	default:
		r.value = value.Clone()
		return nil
	}
}

func TestAutomationEventByRefRollbackErrorRemainsDiscoverable(t *testing.T) {
	writeErr := errors.New("second parameter write rejected")
	rollbackErr := errors.New("first rollback rejected")
	first := &automationEventTestReference{value: runtime.Long(10)}
	second := &automationEventRollbackFailureReference{
		value: runtime.Long(20), writeErr: writeErr, rollbackErr: rollbackErr,
	}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{ByReference: true, Direction: "inout", Reference: first},
		{ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{
		{Value: runtime.Long(11)},
		{Value: runtime.Long(22)},
	}
	err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated)
	if !errors.Is(err, writeErr) {
		t.Fatalf("write-back error = %v; want errors.Is(writeErr)", err)
	}
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("write-back error = %v; want errors.Is(rollbackErr)", err)
	}
}


type automationEventSnapshotFailureReference struct {
	value   runtime.Variant
	readErr error
	writes  int
}

func (r *automationEventSnapshotFailureReference) Read() (runtime.Variant, error) {
	if r.readErr != nil {
		return runtime.Empty(), r.readErr
	}
	return r.value.Clone(), nil
}

func (r *automationEventSnapshotFailureReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestAutomationEventByRefSnapshotFailurePreventsAllWrites(t *testing.T) {
	readErr := errors.New("snapshot read rejected")
	first := &automationEventSnapshotFailureReference{value: runtime.Long(10)}
	second := &automationEventSnapshotFailureReference{value: runtime.Long(20), readErr: readErr}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{ByReference: true, Direction: "inout", Reference: first},
		{ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{
		{Value: runtime.Long(11)},
		{Value: runtime.Long(22)},
	}
	err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated)
	if !errors.Is(err, readErr) {
		t.Fatalf("snapshot error = %v; want errors.Is(readErr)", err)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatalf("writes after snapshot failure = (%d,%d); want (0,0)", first.writes, second.writes)
	}
	if number, _ := first.value.Int64(); number != 10 {
		t.Fatalf("first reference changed to %v; want 10", first.value)
	}
}

func TestWithEventsAutomationArgumentBindingFailureUpdatesErrWithoutWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION-EVENT-BIND-FAILURE}", Version: "1.0", LCID: "0"},
		Name: "AutomationEventBindingFailure",
		Types: []typelib.Type{
			{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true, Members: []typelib.Member{
				{Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
					{Name: "value", Type: "LONG", Direction: typelib.DirectionInOut, ByReference: true},
				}},
			}},
			{Name: "WidgetClass", Kind: typelib.KindCoClass, SourceInterfaces: []string{"IWidgetEvents"}},
		},
	}
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatalf("register Type Library: %v", err) }
	sinkModule := &ast.Module{
		Name: "AutomationBindingFailureSink", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "widget", Type: &ast.TypeReference{Name: "WidgetClass", IsObject: true}}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "widget_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("value = 99")},
		},
	}
	if err := ctx.RegisterClassModule(sinkModule); err != nil { t.Fatalf("register sink class: %v", err) }
	sinkValue, err := ctx.Evaluate(parseExpressionForContext("New AutomationBindingFailureSink"))
	if err != nil { t.Fatalf("create sink: %v", err) }
	object, err := sinkValue.Object()
	if err != nil { t.Fatal(err) }
	sink := object.(*classInstance)
	source := &automationEventTestSource{}
	if err := sink.bindWithEvents("widget", sink.fields.values["widget"], runtime.ObjectValue(source), ast.SetAssignment); err != nil {
		t.Fatalf("bind source: %v", err)
	}
	reference := &automationEventTestReference{value: runtime.String("not-a-number")}
	err = source.fire([]runtime.AutomationEventArgument{{
		Value: runtime.String("not-a-number"), ByReference: true, Direction: "inout", Reference: reference,
	}})
	if err == nil { t.Fatal("expected event argument binding/conversion failure") }
	if got, readErr := reference.Read(); readErr != nil {
		t.Fatalf("read host reference: %v", readErr)
	} else if value, textErr := got.Text(); textErr != nil || value != "not-a-number" {
		t.Fatalf("host reference after binding failure = %v, %v; want original string", got, textErr)
	}
	numberValue, numberErr := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if numberErr != nil { t.Fatalf("read Err.Number: %v", numberErr) }
	if number, convErr := numberValue.Int64(); convErr != nil || number == 0 {
		t.Fatalf("Err.Number = %v, %v; want a recorded non-zero runtime error", numberValue, convErr)
	}
	descriptionValue, descriptionErr := ctx.Evaluate(parseExpressionForContext("Err.Description"))
	if descriptionErr != nil { t.Fatalf("read Err.Description: %v", descriptionErr) }
	if description, convErr := descriptionValue.Text(); convErr != nil || description == "" {
		t.Fatalf("Err.Description = %q, %v; want a recorded binding error", description, convErr)
	}
}

func TestWithEventsAutomationCallbackPreservesTypedAutomationException(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION-EVENT-TYPED-FAILURE}", Version: "1.0", LCID: "0"},
		Name: "AutomationEventTypedFailure",
		Types: []typelib.Type{
			{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true, Members: []typelib.Member{
				{Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
					{Name: "value", Type: "LONG", Direction: typelib.DirectionInOut, ByReference: true},
				}},
			}},
			{Name: "WidgetClass", Kind: typelib.KindCoClass, SourceInterfaces: []string{"IWidgetEvents"}},
		},
	}
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil { t.Fatalf("register Type Library: %v", err) }
	sinkModule := &ast.Module{
		Name: "AutomationTypedFailureSink", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "widget", Type: &ast.TypeReference{Name: "WidgetClass", IsObject: true}}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "widget_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("value = value + 1")},
		},
	}
	if err := ctx.RegisterClassModule(sinkModule); err != nil { t.Fatalf("register sink class: %v", err) }
	sinkValue, err := ctx.Evaluate(parseExpressionForContext("New AutomationTypedFailureSink"))
	if err != nil { t.Fatalf("create sink: %v", err) }
	object, err := sinkValue.Object()
	if err != nil { t.Fatal(err) }
	sink := object.(*classInstance)
	source := &automationEventTestSource{}
	if err := sink.bindWithEvents("widget", sink.fields.values["widget"], runtime.ObjectValue(source), ast.SetAssignment); err != nil {
		t.Fatalf("bind source: %v", err)
	}
	hostErr := runtime.NewAutomationExceptionHostError(runtime.AutomationExceptionInfo{
		WCode: 438, InvokeHRESULT: int32(-2147352567),
		Description: "typed Automation callback failure", Source: "WidgetHost",
		HelpFile: "widget.chm", HelpContext: 42,
	})
	reference := &automationEventFailingReference{value: runtime.Long(10), err: hostErr}
	err = source.fire([]runtime.AutomationEventArgument{{
		Value: runtime.Long(10), ByReference: true, Direction: "inout", Reference: reference,
	}})
	if err == nil { t.Fatal("expected host ByRef write-back failure") }
	var automationErr *runtime.AutomationExceptionError
	if !errors.As(err, &automationErr) {
		t.Fatalf("callback error %T (%v) does not preserve AutomationExceptionError", err, err)
	}
	if automationErr.Info.WCode != 438 || automationErr.Info.Source != "WidgetHost" ||
		automationErr.Info.HelpFile != "widget.chm" || automationErr.Info.HelpContext != 42 {
		t.Fatalf("Automation exception metadata lost: %+v", automationErr.Info)
	}
	numberValue, numberErr := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if numberErr != nil { t.Fatalf("read Err.Number: %v", numberErr) }
	if number, convErr := numberValue.Int64(); convErr != nil || number != 438 {
		t.Fatalf("Err.Number = %v, %v; want 438", numberValue, convErr)
	}
	descriptionValue, descriptionErr := ctx.Evaluate(parseExpressionForContext("Err.Description"))
	if descriptionErr != nil { t.Fatalf("read Err.Description: %v", descriptionErr) }
	if description, convErr := descriptionValue.Text(); convErr != nil || description != "typed Automation callback failure" {
		t.Fatalf("Err.Description = %q, %v; want typed Automation description", description, convErr)
	}
	sourceValue, sourceErr := ctx.Evaluate(parseExpressionForContext("Err.Source"))
	if sourceErr != nil { t.Fatalf("read Err.Source: %v", sourceErr) }
	if sourceName, convErr := sourceValue.Text(); convErr != nil || sourceName != "WidgetHost" {
		t.Fatalf("Err.Source = %q, %v; want WidgetHost", sourceName, convErr)
	}
}

func TestAutomationEventByRefHandlerFailureDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sinkModule := &ast.Module{
		Name: "AutomationEventFailingSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "widget", Type: &ast.TypeReference{Name: "WidgetClass", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "widget_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Err.Raise 5"),
			},
		},
	}
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION-EVENT-HANDLER-FAILURE}", Version: "1.0", LCID: "0"},
		Name: "AutomationEventHandlerFailure",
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
	if err := ctx.RegisterClassModule(sinkModule); err != nil {
		t.Fatalf("register sink class: %v", err)
	}
	sinkValue, err := ctx.Evaluate(parseExpressionForContext("New AutomationEventFailingSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	sinkObject, _ := sinkValue.Object()
	sink := sinkObject.(*classInstance)
	source := &automationEventTestSource{}
	if err := sink.bindWithEvents("widget", sink.fields.values["widget"], runtime.ObjectValue(source), ast.SetAssignment); err != nil {
		t.Fatalf("bind source: %v", err)
	}
	reference := &automationEventTestReference{value: runtime.Long(10)}
	err = source.fire([]runtime.AutomationEventArgument{{
		Value: runtime.Long(10), ByReference: true, Direction: "inout", Reference: reference,
	}})
	if err == nil {
		t.Fatal("expected VBA event handler error")
	}
	// Host-entered callbacks must leave the failed VBA procedure's error
	// visible through the owning EvaluationContext after control returns.
	errNumber, numberErr := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if numberErr != nil { t.Fatalf("read Err.Number after event failure: %v", numberErr) }
	if number, numberErr := errNumber.Int64(); numberErr != nil || number != 5 {
		t.Fatalf("Err.Number after event failure = %v, %v; want 5", errNumber, numberErr)
	}
	errDescription, descriptionErr := ctx.Evaluate(parseExpressionForContext("Err.Description"))
	if descriptionErr != nil { t.Fatalf("read Err.Description after event failure: %v", descriptionErr) }
	if description, textErr := errDescription.Text(); textErr != nil || description == "" {
		t.Fatalf("Err.Description after event failure = %v, %v; want non-empty", errDescription, textErr)
	}
	got, readErr := reference.Read()
	if readErr != nil {
		t.Fatal(readErr)
	}
	number, convErr := got.Int64()
	if convErr != nil || number != 10 {
		t.Fatalf("host reference after handler failure = %v, %v; want unchanged 10", got, convErr)
	}
}


func TestAutomationEventByRefAliasedRollbackPreservesBothErrors(t *testing.T) {
	writeErr := errors.New("aliased parameter write rejected")
	rollbackErr := errors.New("aliased reference rollback rejected")
	reference := &automationEventRollbackFailureReference{
		value: runtime.Long(10), writeErr: writeErr, rollbackErr: rollbackErr,
	}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{ByReference: true, Direction: "inout", Reference: reference},
		{ByReference: true, Direction: "inout", Reference: reference},
	}
	updated := []HostCallArgument{
		{Value: runtime.Long(11)},
		{Value: runtime.Long(22)},
	}

	err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated)
	if !errors.Is(err, writeErr) {
		t.Fatalf("write-back error = %v; want original aliased write error", err)
	}
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("write-back error = %v; want aliased rollback error", err)
	}
	if reference.writes != 2 {
		t.Fatalf("aliased reference writes = %d; want one merged write and one rollback", reference.writes)
	}
	got, readErr := reference.Read()
	if readErr != nil {
		t.Fatal(readErr)
	}
	number, convErr := got.Int64()
	if convErr != nil || number != 10 {
		t.Fatalf("aliased reference after failed rollback = %v, %v; want original 10", got, convErr)
	}
}


func TestAutomationEventByRefAliasedArgumentsShareOneSnapshot(t *testing.T) {
	reference := &automationEventCountingReference{value: runtime.Long(10)}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{ByReference: true, Direction: "inout", Reference: reference},
		{ByReference: true, Direction: "inout", Reference: reference},
	}
	updated := []HostCallArgument{
		{Value: runtime.Long(11)},
		{Value: runtime.Long(22)},
	}

	if err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated); err != nil {
		t.Fatalf("write aliased arguments: %v", err)
	}
	if reference.reads != 1 {
		t.Fatalf("aliased reference snapshots = %d; want exactly one", reference.reads)
	}
	if reference.writes != 1 {
		t.Fatalf("aliased reference writes = %d; want one merged write for the shared location", reference.writes)
	}
	number, err := reference.value.Int64()
	if err != nil || number != 22 {
		t.Fatalf("aliased reference final value = %v, %v; want 22", reference.value, err)
	}
}


type automationEventReferenceWrapper struct {
	storage  *automationEventSharedStorage
	identity any
	failNext bool
}

func (r *automationEventReferenceWrapper) Read() (runtime.Variant, error) {
	r.storage.reads++
	return r.storage.value.Clone(), nil
}

func (r *automationEventReferenceWrapper) Write(value runtime.Variant) error {
	r.storage.writes++
	if r.failNext {
		r.failNext = false
		return errors.New("wrapped storage write rejected")
	}
	r.storage.value = value.Clone()
	return nil
}

func (r *automationEventReferenceWrapper) AutomationEventReferenceIdentity() any {
	return r.identity
}

func TestAutomationEventByRefDistinctWrappersMergeIntoOneIdentityWrite(t *testing.T) {
	storage := &automationEventSharedStorage{value: runtime.Long(10)}
	first := &automationEventReferenceWrapper{storage: storage, identity: "storage-1"}
	second := &automationEventReferenceWrapper{storage: storage, identity: "storage-1"}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{ByReference: true, Direction: "inout", Reference: first},
		{ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{{Value: runtime.Long(11)}, {Value: runtime.Long(22)}}

	if err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated); err != nil {
		t.Fatalf("write wrapped aliases: %v", err)
	}
	if storage.reads != 1 {
		t.Fatalf("shared storage snapshots = %d; want exactly 1", storage.reads)
	}
	if storage.writes != 1 {
		t.Fatalf("shared storage writes = %d; want one merged write for the shared identity", storage.writes)
	}
	number, err := storage.value.Int64()
	if err != nil || number != 22 {
		t.Fatalf("shared storage final value = %v, %v; want 22", storage.value, err)
	}
}

func TestAutomationEventByRefDistinctWrappersRollbackSharedIdentityOnce(t *testing.T) {
	storage := &automationEventSharedStorage{value: runtime.Long(10)}
	first := &automationEventReferenceWrapper{storage: storage, identity: "storage-2", failNext: true}
	second := &automationEventReferenceWrapper{storage: storage, identity: "storage-2"}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{ByReference: true, Direction: "inout", Reference: first},
		{ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{{Value: runtime.Long(11)}, {Value: runtime.Long(22)}}

	err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated)
	if err == nil {
		t.Fatal("expected merged write failure")
	}
	if storage.reads != 1 {
		t.Fatalf("shared storage snapshots = %d; want exactly 1", storage.reads)
	}
	if storage.writes != 2 {
		t.Fatalf("shared storage writes including rollback = %d; want failed write plus one rollback", storage.writes)
	}
	number, convErr := storage.value.Int64()
	if convErr != nil || number != 10 {
		t.Fatalf("shared storage after rollback = %v, %v; want original 10", storage.value, convErr)
	}
}


// Invalid optional identities must not panic or merge otherwise distinct
// DispatchReference handles. Different dynamic identity types are distinct
// even when their human-readable representations could look alike.
func TestAutomationEventByRefInvalidAndCrossTypeIdentitiesRemainIsolated(t *testing.T) {
	tests := []struct {
		name       string
		firstID    any
		secondID   any
	}{
		{name: "nil identities", firstID: nil, secondID: nil},
		{name: "non-comparable identities", firstID: []int{7}, secondID: []int{7}},
		{name: "different dynamic types", firstID: int(7), secondID: "7"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			firstStorage := &automationEventSharedStorage{value: runtime.Long(10)}
			secondStorage := &automationEventSharedStorage{value: runtime.Long(20)}
			first := &automationEventReferenceWrapper{storage: firstStorage, identity: test.firstID}
			second := &automationEventReferenceWrapper{storage: secondStorage, identity: test.secondID}
			parameters := []*ast.Parameter{
				{Name: "first", Passing: ast.ByRef},
				{Name: "second", Passing: ast.ByRef},
			}
			source := []runtime.AutomationEventArgument{
				{ByReference: true, Direction: "inout", Reference: first},
				{ByReference: true, Direction: "inout", Reference: second},
			}
			updated := []HostCallArgument{
				{Value: runtime.Long(11)},
				{Value: runtime.Long(22)},
			}

			if err := writeBackAutomationEventArguments("widget", "Changed", parameters, source, updated); err != nil {
				t.Fatalf("write isolated references: %v", err)
			}
			if firstStorage.reads != 1 || secondStorage.reads != 1 {
				t.Fatalf("snapshot reads = (%d, %d); want (1, 1)", firstStorage.reads, secondStorage.reads)
			}
			if firstStorage.writes != 1 || secondStorage.writes != 1 {
				t.Fatalf("write counts = (%d, %d); want (1, 1)", firstStorage.writes, secondStorage.writes)
			}
			firstValue, firstErr := firstStorage.value.Int64()
			secondValue, secondErr := secondStorage.value.Int64()
			if firstErr != nil || firstValue != 11 {
				t.Fatalf("first storage = %v, %v; want 11", firstStorage.value, firstErr)
			}
			if secondErr != nil || secondValue != 22 {
				t.Fatalf("second storage = %v, %v; want 22", secondStorage.value, secondErr)
			}
		})
	}
}


type automationEventPanicWriteReference struct {
	value runtime.Variant
	panicValue error
}

func (r *automationEventPanicWriteReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *automationEventPanicWriteReference) Write(runtime.Variant) error {
	panic(r.panicValue)
}

func TestWithEventsAutomationCallbackConvertsHostReferencePanicToError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION-EVENT-PANIC-WRITEBACK}", Version: "1.0", LCID: "0"},
		Name: "AutomationEventPanicWriteback",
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
		Name: "AutomationEventPanicSink",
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
	sinkValue, err := ctx.Evaluate(parseExpressionForContext("New AutomationEventPanicSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	sinkObject, err := sinkValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	sink := sinkObject.(*classInstance)
	source := &automationEventTestSource{}
	if err := sink.bindWithEvents("widget", sink.fields.values["widget"], runtime.ObjectValue(source), ast.SetAssignment); err != nil {
		t.Fatalf("bind Automation event source: %v", err)
	}

	panicCause := errors.New("host ByRef storage panic")
	reference := &automationEventPanicWriteReference{value: runtime.Long(10), panicValue: panicCause}
	err = source.fire([]runtime.AutomationEventArgument{{
		Value: runtime.Long(10), ByReference: true, Direction: "inout", Reference: reference,
	}})
	if !errors.Is(err, panicCause) {
		t.Fatalf("Automation event callback error = %v; want panic cause to remain discoverable", err)
	}
	if !strings.Contains(err.Error(), "host event callback panic") {
		t.Fatalf("Automation event callback error = %v; want contextual panic conversion", err)
	}
	if err := ctx.ReleaseObject(sinkValue); err != nil {
		t.Fatalf("release sink after callback panic (callback lease should be returned): %v", err)
	}
}


func TestWithEventsRejectsByValHandlerForWritableAutomationParameter(t *testing.T) {
	tests := []struct {
		name      string
		direction typelib.ParameterDirection
		byRef       bool
		handlerType string
	}{
		{name: "explicit by-reference inout", direction: typelib.DirectionInOut, byRef: true, handlerType: "Long"},
		{name: "out direction without redundant by-reference flag", direction: typelib.DirectionOut, handlerType: "Long"},
		{name: "Variant handler still requires writable passing", direction: typelib.DirectionInOut, byRef: true, handlerType: "Variant"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			library := &typelib.Library{
				Identity: typelib.Identity{GUID: "{AUTOMATION-EVENT-WRITABLE-SIGNATURE-" + strings.ToUpper(strings.ReplaceAll(test.name, " ", "-")) + "}", Version: "1.0", LCID: "0"},
				Name: "AutomationEventWritableSignature",
				Types: []typelib.Type{
					{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true, Members: []typelib.Member{
						{Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
							{Name: "value", Type: "LONG", Direction: test.direction, ByReference: test.byRef},
						}},
					}},
					{Name: "WidgetClass", Kind: typelib.KindCoClass, SourceInterfaces: []string{"IWidgetEvents"}},
				},
			}
			if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
				t.Fatalf("register Type Library: %v", err)
			}
			if test.direction == typelib.DirectionOut && !test.byRef && library.Types[0].Members[0].Parameters[0].ByReference {
				t.Fatal("registration mutated caller-owned source-interface metadata")
			}
			sinkModule := &ast.Module{
				Name: "AutomationWritableSignatureSink",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.VariableDeclaration{
						Access: ast.PrivateAccess, IsWithEvents: true,
						Variables: []*ast.VariableDeclarator{{Name: "widget", Type: &ast.TypeReference{Name: "WidgetClass", IsObject: true}}},
					},
					&ast.ProcedureDeclaration{
						Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "widget_Changed",
						Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: test.handlerType}, Passing: ast.ByVal}},
						Body: parseStatementsForContext("value = value"),
					},
				},
			}
			if err := ctx.RegisterClassModule(sinkModule); err != nil {
				t.Fatalf("register sink class: %v", err)
			}
			sinkValue, err := ctx.Evaluate(parseExpressionForContext("New AutomationWritableSignatureSink"))
			if err != nil {
				t.Fatalf("create sink: %v", err)
			}
			sinkObject, err := sinkValue.Object()
			if err != nil {
				t.Fatal(err)
			}
			sink := sinkObject.(*classInstance)
			source := &automationEventTestSource{}
			err = sink.bindWithEvents("widget", sink.fields.values["widget"], runtime.ObjectValue(source), ast.SetAssignment)
			if err == nil || !strings.Contains(err.Error(), "must be ByRef") {
				t.Fatalf("binding mismatched event signature error = %v; want ByRef validation error", err)
			}
			if source.handler != nil {
				t.Fatal("event subscription was installed despite an incompatible handler signature")
			}
			if releaseErr := ctx.ReleaseObject(sinkValue); releaseErr != nil {
				t.Fatalf("release sink: %v", releaseErr)
			}
		})
	}
}



func TestWithEventsAutomationMissingArgumentUsesHandlerOptionalDefault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION-EVENT-MISSING-OPTIONAL-DEFAULT}", Version: "1.0", LCID: "0"},
		Name: "AutomationEventMissingOptionalDefault",
		Types: []typelib.Type{
			{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true, Members: []typelib.Member{
				{Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
					{Name: "value", Type: "LONG", Direction: typelib.DirectionIn},
					{Name: "caption", Type: "BSTR", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: runtime.String("source default")},
				}},
			}},
			{Name: "WidgetClass", Kind: typelib.KindCoClass, SourceInterfaces: []string{"IWidgetEvents"}},
		},
	}
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register Type Library: %v", err)
	}
	sinkModule := &ast.Module{
		Name: "AutomationMissingOptionalDefaultSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "seenCaption", Type: &ast.TypeReference{Name: "String"}}},
			},
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "widget", Type: &ast.TypeReference{Name: "WidgetClass", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "widget_Changed",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
					{Name: "caption", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("\"handler default\"")},
				},
				Body: parseStatementsForContext("seenCaption = caption"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkModule); err != nil {
		t.Fatalf("register sink class: %v", err)
	}
	sinkValue, err := ctx.Evaluate(parseExpressionForContext("New AutomationMissingOptionalDefaultSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	sinkObject, err := sinkValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	sink := sinkObject.(*classInstance)
	source := &automationEventTestSource{}
	if err := sink.bindWithEvents("widget", sink.fields.values["widget"], runtime.ObjectValue(source), ast.SetAssignment); err != nil {
		t.Fatalf("bind Automation event source: %v", err)
	}
	err = source.fire([]runtime.AutomationEventArgument{
		{Value: runtime.Long(7)},
		{Name: "caption", Missing: true, Optional: true, HasDefault: true, Default: runtime.String("source default")},
	})
	if err != nil {
		t.Fatalf("dispatch event with Missing optional argument: %v", err)
	}
	seenCell, err := sink.fields.findVariable("seenCaption")
	if err != nil {
		t.Fatalf("find handler default field: %v", err)
	}
	seen, err := seenCell.currentValue()
	if err != nil {
		t.Fatalf("read handler default: %v", err)
	}
	if got, convErr := seen.Text(); convErr != nil || got != "handler default" {
		t.Fatalf("handler Optional default = %q, %v; want handler default", got, convErr)
	}
	if err := ctx.ReleaseObject(sinkValue); err != nil {
		t.Fatalf("release sink: %v", err)
	}
}

func TestWithEventsHandlerMayOmitTrailingOptionalAutomationArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION-EVENT-OPTIONAL-TRAILING}", Version: "1.0", LCID: "0"},
		Name: "AutomationEventOptionalTrailing",
		Types: []typelib.Type{
			{Name: "IWidgetEvents", Kind: typelib.KindDispatch, SourceInterface: true, Members: []typelib.Member{
				{Name: "Changed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
					{Name: "value", Type: "LONG", Direction: typelib.DirectionIn},
					{Name: "caption", Type: "BSTR", Direction: typelib.DirectionIn, Optional: true},
				}},
			}},
			{Name: "WidgetClass", Kind: typelib.KindCoClass, SourceInterfaces: []string{"IWidgetEvents"}},
		},
	}
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register Type Library: %v", err)
	}
	sinkModule := &ast.Module{
		Name: "AutomationOptionalEventSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "seen", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "widget", Type: &ast.TypeReference{Name: "WidgetClass", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "widget_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("seen = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkModule); err != nil {
		t.Fatalf("register sink class: %v", err)
	}
	sinkValue, err := ctx.Evaluate(parseExpressionForContext("New AutomationOptionalEventSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	sinkObject, err := sinkValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	sink := sinkObject.(*classInstance)
	source := &automationEventTestSource{}
	if err := sink.bindWithEvents("widget", sink.fields.values["widget"], runtime.ObjectValue(source), ast.SetAssignment); err != nil {
		t.Fatalf("bind Automation event source: %v", err)
	}

	// The host supplies both the required and optional source-interface
	// arguments, while the VBA sink intentionally declares only the first.
	err = source.fire([]runtime.AutomationEventArgument{
		{Value: runtime.Long(42)},
		{Value: runtime.String("optional caption"), Optional: true},
	})
	if err != nil {
		t.Fatalf("dispatch event to handler omitting trailing Optional parameter: %v", err)
	}
	seen, err := sink.fields.values["seen"].currentValue()
	if err != nil {
		t.Fatalf("read handler side effect: %v", err)
	}
	if got, convErr := seen.Int64(); convErr != nil || got != 42 {
		t.Fatalf("handler received value = %v, %v; want 42", seen, convErr)
	}

	// Runtime metadata is checked too: if an adapter marks an undeclared
	// extra argument as required, never silently discard it merely because
	// the registered Type Library described that position as Optional.
	err = source.fire([]runtime.AutomationEventArgument{
		{Value: runtime.Long(99)},
		{Name: "caption", Value: runtime.String("required at runtime"), Optional: false},
	})
	if err == nil || !strings.Contains(err.Error(), "undeclared non-Optional Automation argument") {
		t.Fatalf("dispatch with undeclared required argument error = %v; want explicit argument error", err)
	}
	seen, err = sink.fields.values["seen"].currentValue()
	if err != nil {
		t.Fatalf("read handler side effect after rejected dispatch: %v", err)
	}
	if got, convErr := seen.Int64(); convErr != nil || got != 42 {
		t.Fatalf("handler ran despite rejected extra required argument: %v, %v; want 42", seen, convErr)
	}
	if err := ctx.ReleaseObject(sinkValue); err != nil {
		t.Fatalf("release sink: %v", err)
	}
}
