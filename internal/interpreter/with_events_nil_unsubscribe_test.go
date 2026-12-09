package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type nilUnsubscribeEventSource struct{}

func (nilUnsubscribeEventSource) SubscribeEvent(string, func([]runtime.Variant) error) (func(), error) {
	return nil, nil
}

func TestWithEventsRejectsNilUnsubscribeAndRollsBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sinkClass := &ast.Module{
		Name: "NilUnsubscribeSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess,
				Kind: ast.SubProcedure,
				Name: "source_Changed",
				Body: parseStatementsForContext(""),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New NilUnsubscribeSink"))
	if err != nil {
		t.Fatal(err)
	}
	source := runtime.ObjectValue(nilUnsubscribeEventSource{})
	if err := ctx.DeclareVariable("badSource", source); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}
	err = ctx.Execute(parseStatementsForContext("sink.Attach(badSource)"))
	if err == nil || !strings.Contains(err.Error(), "nil unsubscribe function") {
		t.Fatalf("binding error = %v, want nil-unsubscribe contract error", err)
	}
	object, err := sink.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if got := len(instance.withEventsUnsubs); got != 0 {
		t.Fatalf("retained subscription fields = %d, want 0", got)
	}
	instance.eventMu.RLock()
	generation := instance.withEventsGeneration["source"]
	instance.eventMu.RUnlock()
	if generation != 0 {
		t.Fatalf("generation after rejected initial binding = %d, want 0", generation)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

type nilUnsubscribeAutomationEventSource struct{}

func (nilUnsubscribeAutomationEventSource) SubscribeAutomationEvent(string, func([]runtime.AutomationEventArgument) error) (func(), error) {
	return nil, nil
}

func TestWithEventsRejectsNilAutomationUnsubscribe(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sinkClass := &ast.Module{
		Name: "NilAutomationUnsubscribeSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess,
				Kind: ast.SubProcedure,
				Name: "source_Changed",
				Body: parseStatementsForContext(""),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New NilAutomationUnsubscribeSink"))
	if err != nil {
		t.Fatal(err)
	}
	source := runtime.ObjectValue(nilUnsubscribeAutomationEventSource{})
	if err := ctx.DeclareVariable("badAutomationSource", source); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}
	err = ctx.Execute(parseStatementsForContext("sink.Attach(badAutomationSource)"))
	if err == nil || !strings.Contains(err.Error(), "nil unsubscribe function") {
		t.Fatalf("binding error = %v, want nil-unsubscribe contract error", err)
	}
	object, err := sink.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if got := len(instance.withEventsUnsubs); got != 0 {
		t.Fatalf("retained subscription fields = %d, want 0", got)
	}
	instance.eventMu.RLock()
	generation := instance.withEventsGeneration["source"]
	instance.eventMu.RUnlock()
	if generation != 0 {
		t.Fatalf("generation after rejected initial binding = %d, want 0", generation)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

type partialNilUnsubscribeEventSource struct {
	removed int
}

func (s *partialNilUnsubscribeEventSource) SubscribeEvent(name string, _ func([]runtime.Variant) error) (func(), error) {
	if normalizeIdentifier(name) == "changed" {
		return func() { s.removed++ }, nil
	}
	return nil, nil
}

func TestWithEventsNilUnsubscribeRollsBackEarlierEventSubscriptions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sinkClass := &ast.Module{
		Name: "PartialNilUnsubscribeSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed", Body: parseStatementsForContext("")},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Renamed", Body: parseStatementsForContext("")},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New PartialNilUnsubscribeSink"))
	if err != nil {
		t.Fatal(err)
	}
	sourceObject := &partialNilUnsubscribeEventSource{}
	source := runtime.ObjectValue(sourceObject)
	if err := ctx.DeclareVariable("partialSource", source); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}
	err = ctx.Execute(parseStatementsForContext("sink.Attach(partialSource)"))
	if err == nil || !strings.Contains(err.Error(), "nil unsubscribe function") {
		t.Fatalf("binding error = %v, want nil-unsubscribe contract error", err)
	}
	if sourceObject.removed != 1 {
		t.Fatalf("earlier successful subscription cleanup calls = %d, want 1", sourceObject.removed)
	}
	object, err := sink.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if got := len(instance.withEventsUnsubs); got != 0 {
		t.Fatalf("retained subscription fields = %d, want 0", got)
	}
	instance.eventMu.RLock()
	generation := instance.withEventsGeneration["source"]
	instance.eventMu.RUnlock()
	if generation != 0 {
		t.Fatalf("generation after rejected partial binding = %d, want 0", generation)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestPublicSubscribeEventRejectsNilUnsubscribe(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_, err := ctx.SubscribeEvent(runtime.ObjectValue(nilUnsubscribeEventSource{}), "Changed", func([]runtime.Variant) error {
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "nil unsubscribe function") {
		t.Fatalf("SubscribeEvent error = %v, want nil-unsubscribe contract error", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

type errorWithLiveUnsubscribeSource struct {
	removed int
}

func (s *errorWithLiveUnsubscribeSource) SubscribeEvent(string, func([]runtime.Variant) error) (func(), error) {
	return func() { s.removed++ }, errors.New("adapter subscribe failed after partial registration")
}

func TestPublicSubscribeEventCleansCallbackReturnedWithError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	source := &errorWithLiveUnsubscribeSource{}
	_, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "adapter subscribe failed") {
		t.Fatalf("SubscribeEvent error = %v, want adapter error", err)
	}
	if source.removed != 1 {
		t.Fatalf("partial subscription cleanup calls = %d, want 1", source.removed)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestWithEventsCleansCallbackReturnedWithSubscribeError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sinkClass := &ast.Module{
		Name: "ErrorWithLiveUnsubscribeSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed", Body: parseStatementsForContext("")},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New ErrorWithLiveUnsubscribeSink"))
	if err != nil {
		t.Fatal(err)
	}
	sourceObject := &errorWithLiveUnsubscribeSource{}
	if err := ctx.DeclareVariable("partialFailureSource", runtime.ObjectValue(sourceObject)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}
	err = ctx.Execute(parseStatementsForContext("sink.Attach(partialFailureSource)"))
	if err == nil || !strings.Contains(err.Error(), "adapter subscribe failed") {
		t.Fatalf("binding error = %v, want adapter subscribe error", err)
	}
	if sourceObject.removed != 1 {
		t.Fatalf("partial subscription cleanup calls = %d, want 1", sourceObject.removed)
	}
	object, err := sink.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if got := len(instance.withEventsUnsubs); got != 0 {
		t.Fatalf("retained subscription fields = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

type errorWithLiveAutomationUnsubscribeSource struct {
	removed int
}

func (s *errorWithLiveAutomationUnsubscribeSource) SubscribeAutomationEvent(string, func([]runtime.AutomationEventArgument) error) (func(), error) {
	return func() { s.removed++ }, errors.New("automation subscribe failed after partial registration")
}

func TestWithEventsCleansAutomationCallbackReturnedWithError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sinkClass := &ast.Module{
		Name: "ErrorWithLiveAutomationUnsubscribeSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed", Body: parseStatementsForContext("")},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New ErrorWithLiveAutomationUnsubscribeSink"))
	if err != nil {
		t.Fatal(err)
	}
	sourceObject := &errorWithLiveAutomationUnsubscribeSource{}
	if err := ctx.DeclareVariable("partialAutomationFailureSource", runtime.ObjectValue(sourceObject)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}
	err = ctx.Execute(parseStatementsForContext("sink.Attach(partialAutomationFailureSource)"))
	if err == nil || !strings.Contains(err.Error(), "automation subscribe failed") {
		t.Fatalf("binding error = %v, want Automation adapter subscribe error", err)
	}
	if sourceObject.removed != 1 {
		t.Fatalf("partial Automation subscription cleanup calls = %d, want 1", sourceObject.removed)
	}
	object, err := sink.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if got := len(instance.withEventsUnsubs); got != 0 {
		t.Fatalf("retained subscription fields = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestPublicSubscribeEventReportsPartialCleanupPanic(t *testing.T) {
	panicCause := errors.New("partial unsubscribe panic")
	source := &errorWithLiveUnsubscribeSource{}
	// Override the source behavior with a callback that panics during rollback.
	panicking := &partialCleanupPanicEventSource{cause: panicCause}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_, err := ctx.SubscribeEvent(runtime.ObjectValue(panicking), "Changed", func([]runtime.Variant) error {
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "partial unsubscribe panic") {
		t.Fatalf("SubscribeEvent error = %v, want cleanup panic to be preserved", err)
	}
	if panicking.removed != 1 {
		t.Fatalf("partial cleanup calls = %d, want 1", panicking.removed)
	}
	_ = source
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

type partialCleanupPanicEventSource struct {
	cause error
	removed int
}

func (s *partialCleanupPanicEventSource) SubscribeEvent(string, func([]runtime.Variant) error) (func(), error) {
	return func() {
		s.removed++
		panic(s.cause)
	}, errors.New("subscribe failed after registering")
}
