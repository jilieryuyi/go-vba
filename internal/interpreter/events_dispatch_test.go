package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestRaiseEventUsesStableHandlerSnapshotDuringMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sourceClass := &ast.Module{
		Name: "SnapshotEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed"},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Body: parseStatementsForContext("RaiseEvent Changed"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New SnapshotEventSource"))
	if err != nil {
		t.Fatal(err)
	}

	firstCalls, secondCalls, thirdCalls := 0, 0, 0
	var unsubscribeSecond func()
	mutated := false
	_, err = ctx.SubscribeEvent(source, "Changed", func(_ []runtime.Variant) error {
		firstCalls++
		if !mutated {
			mutated = true
			unsubscribeSecond()
			_, subscribeErr := ctx.SubscribeEvent(source, "Changed", func(_ []runtime.Variant) error {
				thirdCalls++
				return nil
			})
			if subscribeErr != nil {
				return subscribeErr
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	unsubscribeSecond, err = ctx.SubscribeEvent(source, "Changed", func(_ []runtime.Variant) error {
		secondCalls++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatalf("first event dispatch: %v", err)
	}
	if firstCalls != 1 || secondCalls != 1 || thirdCalls != 0 {
		t.Fatalf("first dispatch calls = (%d,%d,%d), want (1,1,0)", firstCalls, secondCalls, thirdCalls)
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatalf("second event dispatch: %v", err)
	}
	if firstCalls != 2 || secondCalls != 1 || thirdCalls != 1 {
		t.Fatalf("second dispatch calls = (%d,%d,%d), want (2,1,1)", firstCalls, secondCalls, thirdCalls)
	}
}


func TestRaiseEventStopsDispatchWhenHandlerReleasesSource(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sourceClass := &ast.Module{
		Name: "ReentrantReleaseEventSource",
			Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed"},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Body: parseStatementsForContext("RaiseEvent Changed"),
			},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate"},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New ReentrantReleaseEventSource"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	firstCalls, secondCalls := 0, 0
	if _, err := ctx.SubscribeEvent(source, "Changed", func(_ []runtime.Variant) error {
		firstCalls++
		return ctx.ReleaseObject(source)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.SubscribeEvent(source, "Changed", func(_ []runtime.Variant) error {
		secondCalls++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatalf("event dispatch with reentrant source release: %v", err)
	}
	if firstCalls != 1 || secondCalls != 0 {
		t.Fatalf("handler calls after source release = (%d,%d), want (1,0)", firstCalls, secondCalls)
	}
	object, err := source.Object()
	if err != nil {
		t.Fatal(err)
	}
	if !object.(*classInstance).disposed {
		t.Fatal("source should be disposed by the first handler")
	}
}


func TestRaiseEventPropagatesHandlerErrorAndStopsCurrentDispatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sourceClass := &ast.Module{
		Name: "HandlerErrorEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed"},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Body: parseStatementsForContext("RaiseEvent Changed"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New HandlerErrorEventSource"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}

	sentinel := errors.New("handler sentinel failure")
	firstCalls, secondCalls := 0, 0
	unsubscribeFirst, err := ctx.SubscribeEvent(source, "Changed", func(_ []runtime.Variant) error {
		firstCalls++
		return sentinel
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.SubscribeEvent(source, "Changed", func(_ []runtime.Variant) error {
		secondCalls++
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("source.Fire()"))
	if !errors.Is(err, sentinel) {
		t.Fatalf("RaiseEvent error = %v, want wrapped handler error", err)
	}
	if firstCalls != 1 || secondCalls != 0 {
		t.Fatalf("handler calls after failure = (%d,%d), want (1,0)", firstCalls, secondCalls)
	}

	unsubscribeFirst()
	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatalf("dispatch after removing failing handler: %v", err)
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("handler calls after recovery dispatch = (%d,%d), want (1,1)", firstCalls, secondCalls)
	}
}


func TestRaiseEventGivesEachSubscriberIndependentArgumentValues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{Name: "IsolatedEventArguments", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("RaiseEvent Changed(value)")},
	}}
	if err := ctx.RegisterClassModule(sourceClass); err != nil { t.Fatal(err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New IsolatedEventArguments"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("source", source); err != nil { t.Fatal(err) }
	var secondObserved int64
	if _, err := ctx.SubscribeEvent(source, "Changed", func(arguments []runtime.Variant) error {
		arguments[0] = runtime.Long(999)
		return nil
	}); err != nil { t.Fatal(err) }
	if _, err := ctx.SubscribeEvent(source, "Changed", func(arguments []runtime.Variant) error {
		value, err := arguments[0].Int64()
		if err != nil { return err }
		secondObserved = value
		return nil
	}); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("source.Fire(41)")); err != nil { t.Fatal(err) }
	if secondObserved != 41 { t.Fatalf("second subscriber observed %d, want original value 41", secondObserved) }
}

func TestRaiseEventStopsSnapshotWhenEventIngressCloses(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sourceClass := &ast.Module{
		Name: "CloseIngressDuringDispatch",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed"},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Body: parseStatementsForContext("RaiseEvent Changed"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New CloseIngressDuringDispatch"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	object, err := source.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)

	firstCalls, secondCalls := 0, 0
	if _, err := ctx.SubscribeEvent(source, "Changed", func([]runtime.Variant) error {
		firstCalls++
		return instance.detachWithEvents()
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.SubscribeEvent(source, "Changed", func([]runtime.Variant) error {
		secondCalls++
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatalf("dispatch while closing event ingress: %v", err)
	}
	if firstCalls != 1 || secondCalls != 0 {
		t.Fatalf("handler calls after ingress close = (%d,%d), want (1,0)", firstCalls, secondCalls)
	}
	if !instance.isEventClosed() {
		t.Fatal("event ingress should remain closed after detach")
	}
	if instance.isDisposed() {
		t.Fatal("closing event ingress alone must not dispose the source")
	}
}

func TestRaiseEventConvertsHandlerPanicToError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sourceClass := &ast.Module{
		Name: "PanicEventHandler",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed"},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Body: parseStatementsForContext("RaiseEvent Changed"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New PanicEventHandler"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	calls := 0
	if _, err := ctx.SubscribeEvent(source, "Changed", func([]runtime.Variant) error {
		panic("host callback exploded")
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.SubscribeEvent(source, "Changed", func([]runtime.Variant) error {
		calls++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	err = ctx.Execute(parseStatementsForContext("source.Fire()"))
	if err == nil || !strings.Contains(err.Error(), "event handler panic: host callback exploded") {
		t.Fatalf("RaiseEvent error = %v; want converted panic error", err)
	}
	if calls != 0 {
		t.Fatalf("callbacks after panic = %d; want dispatch stopped", calls)
	}
	object, err := source.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object.(*classInstance).isDisposed() {
		t.Fatal("handler panic must not dispose the event source")
	}
}

func TestInvokeEventHandlerPreservesPanickedErrorIdentity(t *testing.T) {
	sentinel := errors.New("host callback sentinel")
	err := invokeEventHandler(func([]runtime.Variant) error {
		panic(sentinel)
	}, nil)
	if !errors.Is(err, sentinel) {
		t.Fatalf("panic conversion error = %v; want errors.Is(sentinel)", err)
	}
}


type directHostEventSource struct {
	handler func([]runtime.Variant) error
}

func (s *directHostEventSource) SubscribeEvent(_ string, handler func([]runtime.Variant) error) (func(), error) {
	s.handler = handler
	return func() { s.handler = nil }, nil
}

func (s *directHostEventSource) fire(arguments []runtime.Variant) error {
	if s.handler == nil {
		return nil
	}
	return s.handler(arguments)
}

func TestPublicSubscribeEventConvertsHostCallbackPanicToError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	source := &directHostEventSource{}
	panicCause := errors.New("external source callback panic")
	_, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		panic(panicCause)
	})
	if err != nil {
		t.Fatalf("subscribe host event: %v", err)
	}
	err = source.fire([]runtime.Variant{runtime.Long(7)})
	if !errors.Is(err, panicCause) {
		t.Fatalf("host event callback error = %v; want original panic cause", err)
	}
	if !strings.Contains(err.Error(), "host event callback panic") {
		t.Fatalf("host event callback error = %v; want callback-boundary context", err)
	}
}
