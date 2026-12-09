package interpreter

import (
	"errors"
	"sync"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestWithEventsAutomaticallyBindsAndUnbindsClassEvents(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "ObservedSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{
				Access:     ast.PublicAccess,
				Name:       "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access:     ast.PublicAccess,
				Kind:       ast.SubProcedure,
				Name:       "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("RaiseEvent Changed(value)"),
			},
		},
	}
	sinkClass := &ast.Module{
		Name: "EventSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access:       ast.PrivateAccess,
				IsWithEvents: true,
				Variables:    []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "ObservedSource", IsObject: true}}},
			},
			&ast.VariableDeclaration{
				Access:    ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mLast", Type: longType}},
			},
			&ast.ProcedureDeclaration{
				Access:     ast.PrivateAccess,
				Kind:       ast.SubProcedure,
				Name:       "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("mLast = value"),
			},
			&ast.ProcedureDeclaration{
				Access:     ast.PublicAccess,
				Kind:       ast.SubProcedure,
				Name:       "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "ObservedSource", IsObject: true}, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("Set source = item"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "Detach",
				Body:   parseStatementsForContext("Set source = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Access:     ast.PublicAccess,
				Kind:       ast.PropertyGetProcedure,
				Name:       "LastValue",
				ReturnType: longType,
				Body:       parseStatementsForContext("LastValue = mLast"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("missingVariable = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New ObservedSource"))
	if err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New EventSink"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(source)")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire(17)")); err != nil {
		t.Fatal(err)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := last.Int64(); number != 17 {
		t.Fatalf("event handler value = %v, want 17", last)
	}
	sourceObject, err := source.Object()
	if err != nil {
		t.Fatal(err)
	}
	sourceInstance := sourceObject.(*classInstance)
	if len(sourceInstance.listeners["changed"]) != 1 {
		t.Fatalf("source listeners before detach = %d, want 1", len(sourceInstance.listeners["changed"]))
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Detach()")); err != nil {
		t.Fatal(err)
	}
	if len(sourceInstance.listeners["changed"]) != 0 {
		t.Fatalf("source listeners after Set Nothing = %d, want 0", len(sourceInstance.listeners["changed"]))
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire(99)")); err != nil {
		t.Fatal(err)
	}
	last, err = ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := last.Int64(); number != 17 {
		t.Fatalf("detached event handler value = %v, want 17", last)
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(source)")); err != nil {
		t.Fatal(err)
	}
	if len(sourceInstance.listeners["changed"]) != 1 {
		t.Fatalf("source listeners before sink release = %d, want 1", len(sourceInstance.listeners["changed"]))
	}
	if err := ctx.ReleaseObject(sink); err == nil {
		t.Fatal("expected Class_Terminate failure")
	}
	if err := ctx.ReleaseObject(sink); err != nil {
		t.Fatalf("release after failed Class_Terminate should be idempotent: %v", err)
	}
	if len(sourceInstance.listeners["changed"]) != 0 {
		t.Fatalf("source listeners after sink release = %d, want 0", len(sourceInstance.listeners["changed"]))
	}
}


func TestClassInitializeFailureDetachesWithEventsSubscriptions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "InitializationEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{
				Access: ast.PublicAccess, Name: "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)"),
			},
		},
	}
	sinkClass := &ast.Module{
		Name: "InitializationEventSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "InitializationEventSource", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("value = value"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set source = globalSource\nmissingVariable = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New InitializationEventSource"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("globalSource", source); err != nil {
		t.Fatal(err)
	}
	object, err := source.Object()
	if err != nil {
		t.Fatal(err)
	}
	sourceInstance := object.(*classInstance)
	if _, err := ctx.Evaluate(parseExpressionForContext("New InitializationEventSink")); err == nil {
		t.Fatal("expected Class_Initialize to fail after subscribing")
	}
	if got := len(sourceInstance.listeners["changed"]); got != 0 {
		t.Fatalf("source listeners after failed initialization = %d, want 0", got)
	}
	if err := ctx.Execute(parseStatementsForContext("globalSource.Fire(23)")); err != nil {
		t.Fatalf("source event after failed initialization: %v", err)
	}
}


func TestWithEventsFailedReplacementKeepsPreviousBinding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	makeSource := func(name string, includeRenamed bool) *ast.Module {
		declarations := []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "FireChanged", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("RaiseEvent Changed(value)")},
		}
		if includeRenamed {
			declarations = append(declarations,
				&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Renamed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "FireRenamed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("RaiseEvent Renamed(value)")},
			)
		}
		return &ast.Module{Name: name, Kind: ast.ClassModule, Declarations: declarations}
	}
	sinkClass := &ast.Module{
		Name: "AtomicWithEventsSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "lastValue", Type: longType}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("lastValue = value")},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Renamed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("lastValue = value + 100")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach", Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set source = item")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LastValue", ReturnType: longType, Body: parseStatementsForContext("LastValue = lastValue")},
		},
	}
	if err := ctx.RegisterClassModule(makeSource("CompleteEventSource", true)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(makeSource("PartialEventSource", false)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	good, err := ctx.Evaluate(parseExpressionForContext("New CompleteEventSource"))
	if err != nil { t.Fatal(err) }
	partial, err := ctx.Evaluate(parseExpressionForContext("New PartialEventSource"))
	if err != nil { t.Fatal(err) }
	sink, err := ctx.Evaluate(parseExpressionForContext("New AtomicWithEventsSink"))
	if err != nil { t.Fatal(err) }
	for name, value := range map[string]runtime.Variant{"goodSource": good, "partialSource": partial, "sink": sink} {
		if err := ctx.DeclareVariable(name, value); err != nil { t.Fatal(err) }
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(goodSource)")); err != nil {
		t.Fatalf("initial WithEvents binding: %v", err)
	}
	goodObject, _ := good.Object()
	partialObject, _ := partial.Object()
	goodInstance := goodObject.(*classInstance)
	partialInstance := partialObject.(*classInstance)
	if got := len(goodInstance.listeners["changed"]); got != 1 { t.Fatalf("initial Changed listeners = %d, want 1", got) }
	if got := len(goodInstance.listeners["renamed"]); got != 1 { t.Fatalf("initial Renamed listeners = %d, want 1", got) }

	if err := ctx.Execute(parseStatementsForContext("sink.Attach(partialSource)")); err == nil {
		t.Fatal("expected replacement to fail because PartialEventSource lacks Renamed")
	}
	if got := len(goodInstance.listeners["changed"]); got != 1 { t.Fatalf("old Changed binding lost after failed replacement: %d", got) }
	if got := len(goodInstance.listeners["renamed"]); got != 1 { t.Fatalf("old Renamed binding lost after failed replacement: %d", got) }
	if got := len(partialInstance.listeners["changed"]); got != 0 { t.Fatalf("partial source leaked subscriptions: %d", got) }

	if err := ctx.Execute(parseStatementsForContext("goodSource.FireChanged(41)")); err != nil {
		t.Fatalf("old source should remain active: %v", err)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, _ := last.Int64(); got != 41 { t.Fatalf("LastValue after failed replacement = %d, want 41", got) }

	// A later successful replacement must detach both old subscriptions and
	// activate the replacement source as one committed binding.
	replacement, err := ctx.Evaluate(parseExpressionForContext("New CompleteEventSource"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("replacementSource", replacement); err != nil { t.Fatal(err) }
	replacementObject, _ := replacement.Object()
	replacementInstance := replacementObject.(*classInstance)
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(replacementSource)")); err != nil {
		t.Fatalf("successful WithEvents replacement: %v", err)
	}
	if got := len(goodInstance.listeners["changed"]); got != 0 { t.Fatalf("old Changed subscriptions after successful replacement = %d, want 0", got) }
	if got := len(goodInstance.listeners["renamed"]); got != 0 { t.Fatalf("old Renamed subscriptions after successful replacement = %d, want 0", got) }
	if got := len(replacementInstance.listeners["changed"]); got != 1 { t.Fatalf("replacement Changed subscriptions = %d, want 1", got) }
	if got := len(replacementInstance.listeners["renamed"]); got != 1 { t.Fatalf("replacement Renamed subscriptions = %d, want 1", got) }

	if err := ctx.Execute(parseStatementsForContext("goodSource.FireChanged(77)")); err != nil { t.Fatalf("old source after replacement: %v", err) }
	last, err = ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, _ := last.Int64(); got != 41 { t.Fatalf("old source changed sink after replacement: %d, want 41", got) }
	if err := ctx.Execute(parseStatementsForContext("replacementSource.FireChanged(52)")); err != nil { t.Fatalf("replacement source event: %v", err) }
	last, err = ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, _ := last.Int64(); got != 52 { t.Fatalf("replacement source value = %d, want 52", got) }
}


func TestWithEventsNestedCallbacksRestoreOuterClassFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	makeSource := func(name string) *ast.Module {
		return &ast.Module{
			Name: name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
				&ast.ProcedureDeclaration{
					Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "FireChanged",
					Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
					Body: parseStatementsForContext("RaiseEvent Changed(value)"),
				},
			},
		}
	}
	sinkClass := &ast.Module{
		Name: "NestedWithEventsSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "outer", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "inner", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "lastValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "outer_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("inner.FireChanged(value + 1)\nlastValue = value + 100"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "inner_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("lastValue = value"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach",
				Parameters: []*ast.Parameter{
					{Name: "outerSource", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal},
					{Name: "innerSource", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set outer = outerSource\nSet inner = innerSource"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LastValue",
				ReturnType: longType, Body: parseStatementsForContext("LastValue = lastValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(makeSource("NestedOuterEventSource")); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(makeSource("NestedInnerEventSource")); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(sinkClass); err != nil { t.Fatal(err) }

	outer, err := ctx.Evaluate(parseExpressionForContext("New NestedOuterEventSource"))
	if err != nil { t.Fatal(err) }
	inner, err := ctx.Evaluate(parseExpressionForContext("New NestedInnerEventSource"))
	if err != nil { t.Fatal(err) }
	sink, err := ctx.Evaluate(parseExpressionForContext("New NestedWithEventsSink"))
	if err != nil { t.Fatal(err) }
	for name, value := range map[string]runtime.Variant{"outerSource": outer, "innerSource": inner, "sink": sink} {
		if err := ctx.DeclareVariable(name, value); err != nil { t.Fatal(err) }
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(outerSource, innerSource)")); err != nil {
		t.Fatalf("attach nested event sources: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("outerSource.FireChanged(7)")); err != nil {
		t.Fatalf("outer event with nested inner dispatch: %v", err)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, _ := last.Int64(); got != 107 {
		t.Fatalf("outer handler did not resume in its own class frame: LastValue=%d, want 107", got)
	}
}


func TestCallerResumeNextHandlesUnhandledWithEventsCallbackError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "ResumeNextEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "FireChanged",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)"),
			},
		},
	}
	sinkClass := &ast.Module{
		Name: "ResumeNextEventSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Err.Raise 777, \"Event.Handler\", \"callback failed\""),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(sinkClass); err != nil { t.Fatal(err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New ResumeNextEventSource"))
	if err != nil { t.Fatal(err) }
	sink, err := ctx.Evaluate(parseExpressionForContext("New ResumeNextEventSink"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("source", source); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sink", sink); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("afterEvent", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(source)")); err != nil {
		t.Fatalf("attach event sink: %v", err)
	}

	program := parseStatementsForContext("On Error Resume Next\nsource.FireChanged(9)\nafterEvent = 42")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle event callback failure: %v", err)
	}
	after, err := ctx.Variables.Get("afterEvent")
	if err != nil { t.Fatal(err) }
	if got, _ := after.Int64(); got != 42 {
		t.Fatalf("statement after failed event = %d, want 42", got)
	}
	errNumber, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil { t.Fatal(err) }
	if got, _ := errNumber.Int64(); got != 777 {
		t.Fatalf("Err.Number after callback failure = %d, want 777", got)
	}
	if !ctx.resumeNext {
		t.Fatal("caller Resume Next mode should remain active")
	}
	if ctx.Variables != ctx.rootVariables || ctx.executeDepth != 0 || ctx.callDepth != 0 {
		t.Fatalf("caller frame leaked after event callback failure: variablesRestored=%t executeDepth=%d callDepth=%d",
			ctx.Variables == ctx.rootVariables, ctx.executeDepth, ctx.callDepth)
	}
}




func TestWithEventsHandlerResumeNextHandlesItsOwnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "HandlerResumeNextSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "FireChanged",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)"),
			},
		},
	}
	sinkClass := &ast.Module{
		Name: "HandlerResumeNextSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "lastValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("On Error Resume Next\nErr.Raise 777, \"Event.Handler\", \"handled locally\"\nlastValue = value"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LastValue",
				ReturnType: longType, Body: parseStatementsForContext("LastValue = lastValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(sinkClass); err != nil { t.Fatal(err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New HandlerResumeNextSource"))
	if err != nil { t.Fatal(err) }
	sink, err := ctx.Evaluate(parseExpressionForContext("New HandlerResumeNextSink"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("source", source); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sink", sink); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(source)")); err != nil {
		t.Fatalf("attach event sink: %v", err)
	}
	callerProcedures := ctx.procedures
	callerOptions := ctx.Options
	callerModule := ctx.currentModule
	callerObjectKind := ctx.currentObject.Kind()
	if err := ctx.Execute(parseStatementsForContext("source.FireChanged(23)")); err != nil {
		t.Fatalf("handler-local Resume Next should consume its own error: %v", err)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, _ := last.Int64(); got != 23 {
		t.Fatalf("handler did not continue after locally handled error: LastValue=%d, want 23", got)
	}
	if ctx.resumeNext {
		t.Fatal("handler-local Resume Next leaked into the caller")
	}
	if ctx.procedures == nil || len(ctx.procedures) != len(callerProcedures) || ctx.Options != callerOptions || ctx.currentModule != callerModule || ctx.currentObject.Kind() != callerObjectKind {
		t.Fatal("caller class/module/procedure/options frame was not restored after handler-local error")
	}
	if ctx.Variables != ctx.rootVariables || ctx.executeDepth != 0 || ctx.callDepth != 0 {
		t.Fatalf("caller frame leaked after locally handled event error: variablesRestored=%t executeDepth=%d callDepth=%d",
			ctx.Variables == ctx.rootVariables, ctx.executeDepth, ctx.callDepth)
	}
}

func TestWithEventsHandlerGoToResumeNextHandlesItsOwnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "HandlerGoToResumeNextSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "FireChanged",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)"),
			},
		},
	}
	sinkClass := &ast.Module{
		Name: "HandlerGoToResumeNextSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "lastValue", Type: longType}, {Name: "capturedError", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("On Error GoTo Failed\nErr.Raise 777, \"Event.Handler\", \"handled locally\"\nlastValue = value\nExit Sub\nFailed:\ncapturedError = Err.Number\nResume Next"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LastValue",
				ReturnType: longType, Body: parseStatementsForContext("LastValue = lastValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "CapturedError",
				ReturnType: longType, Body: parseStatementsForContext("CapturedError = capturedError"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(sinkClass); err != nil { t.Fatal(err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New HandlerGoToResumeNextSource"))
	if err != nil { t.Fatal(err) }
	sink, err := ctx.Evaluate(parseExpressionForContext("New HandlerGoToResumeNextSink"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("source", source); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sink", sink); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(source)")); err != nil {
		t.Fatalf("attach event sink: %v", err)
	}
	callerProcedures := ctx.procedures
	callerOptions := ctx.Options
	callerModule := ctx.currentModule
	callerObjectKind := ctx.currentObject.Kind()
	if err := ctx.Execute(parseStatementsForContext("source.FireChanged(23)")); err != nil {
		t.Fatalf("handler-local GoTo/Resume Next should consume its own error: %v", err)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, _ := last.Int64(); got != 23 {
		t.Fatalf("handler did not continue after locally handled error: LastValue=%d, want 23", got)
	}
	if ctx.resumeNext {
		t.Fatal("handler-local GoTo/Resume Next leaked into the caller")
	}
	errorNumber, err := ctx.Evaluate(parseExpressionForContext("sink.CapturedError"))
	if err != nil { t.Fatal(err) }
	if got, _ := errorNumber.Int64(); got != 777 {
		t.Fatalf("handler captured Err.Number = %d, want 777", got)
	}
	callerErrNumber, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil { t.Fatal(err) }
	if got, _ := callerErrNumber.Int64(); got != 0 {
		t.Fatalf("Err.Number after locally handled event callback = %d, want 0", got)
	}
	lastError, err := ctx.Evaluate(parseExpressionForContext("Error()"))
	if err != nil { t.Fatal(err) }
	if got, _ := lastError.Text(); got != "handled locally" {
		t.Fatalf("Error() after local Resume Next = %q, want handled locally", got)
	}
	if ctx.handlerActive {
		t.Fatal("handler should be inactive after Resume Next")
	}
	if ctx.procedures == nil || len(ctx.procedures) != len(callerProcedures) || ctx.Options != callerOptions || ctx.currentModule != callerModule || ctx.currentObject.Kind() != callerObjectKind {
		t.Fatal("caller class/module/procedure/options frame was not restored after handler-local GoTo/Resume Next error")
	}
	if ctx.Variables != ctx.rootVariables || ctx.executeDepth != 0 || ctx.callDepth != 0 {
		t.Fatalf("caller frame leaked after locally handled event error: variablesRestored=%t executeDepth=%d callDepth=%d",
			ctx.Variables == ctx.rootVariables, ctx.executeDepth, ctx.callDepth)
	}
}

func TestOuterHandlerGoToResumeNextHandlesNestedEventCallbackError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	makeSource := func(name string) *ast.Module {
		return &ast.Module{
			Name: name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
				&ast.ProcedureDeclaration{
					Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "FireChanged",
					Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
					Body: parseStatementsForContext("RaiseEvent Changed(value)"),
				},
			},
		}
	}
	outerSinkClass := &ast.Module{
		Name: "NestedResumeNextSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "outer", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "inner", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "lastValue", Type: longType}, {Name: "capturedSource", Type: &ast.TypeReference{Name: "String"}}, {Name: "capturedDescription", Type: &ast.TypeReference{Name: "String"}}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "outer_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("On Error GoTo Failed\ninner.FireChanged(value + 1)\nlastValue = value + 100\nExit Sub\nFailed:\ncapturedSource = Err.Source\ncapturedDescription = Err.Description\nResume Next"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "inner_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Err.Raise 778, \"Nested.Event\", \"inner callback failed\""),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach",
				Parameters: []*ast.Parameter{
					{Name: "outerSource", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal},
					{Name: "innerSource", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set outer = outerSource\nSet inner = innerSource"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LastValue",
				ReturnType: longType, Body: parseStatementsForContext("LastValue = lastValue"),
			},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "ErrorSource", ReturnType: &ast.TypeReference{Name: "String"}, Body: parseStatementsForContext("ErrorSource = capturedSource")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "ErrorDescription", ReturnType: &ast.TypeReference{Name: "String"}, Body: parseStatementsForContext("ErrorDescription = capturedDescription")},
		},
	}
	if err := ctx.RegisterClassModule(makeSource("NestedResumeNextOuterSource")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(makeSource("NestedResumeNextInnerSource")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(outerSinkClass); err != nil {
		t.Fatal(err)
	}
	outer, err := ctx.Evaluate(parseExpressionForContext("New NestedResumeNextOuterSource"))
	if err != nil { t.Fatal(err) }
	inner, err := ctx.Evaluate(parseExpressionForContext("New NestedResumeNextInnerSource"))
	if err != nil { t.Fatal(err) }
	sink, err := ctx.Evaluate(parseExpressionForContext("New NestedResumeNextSink"))
	if err != nil { t.Fatal(err) }
	for name, value := range map[string]runtime.Variant{"outerSource": outer, "innerSource": inner, "sink": sink} {
		if err := ctx.DeclareVariable(name, value); err != nil { t.Fatal(err) }
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(outerSource, innerSource)")); err != nil {
		t.Fatalf("attach nested event sources: %v", err)
	}
	callerProcedures := ctx.procedures
	callerOptions := ctx.Options
	callerModule := ctx.currentModule
	callerObjectKind := ctx.currentObject.Kind()
	if err := ctx.Execute(parseStatementsForContext("outerSource.FireChanged(7)")); err != nil {
		t.Fatalf("outer handler GoTo/Resume Next should consume nested callback error: %v", err)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, _ := last.Int64(); got != 107 {
		t.Fatalf("outer handler Resume Next did not continue after nested callback error: LastValue=%d, want 107", got)
	}
	errNumber, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil { t.Fatal(err) }
	if got, _ := errNumber.Int64(); got != 778 {
		t.Fatalf("Err.Number after nested callback error = %d, want 778", got)
	}
	errSource, err := ctx.Evaluate(parseExpressionForContext("sink.ErrorSource"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := errSource.Text(); got != "Nested.Event" {
		t.Fatalf("Err.Source captured by outer handler = %q, want Nested.Event", got)
	}
	errDescription, err := ctx.Evaluate(parseExpressionForContext("sink.ErrorDescription"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := errDescription.Text(); got != "inner callback failed" {
		t.Fatalf("Err.Description captured by outer handler = %q, want inner callback failed", got)
	}
	if ctx.resumeNext {
		t.Fatal("outer handler GoTo/Resume Next state leaked into the root caller")
	}
	if ctx.procedures == nil || len(ctx.procedures) != len(callerProcedures) || ctx.Options != callerOptions || ctx.currentModule != callerModule || ctx.currentObject.Kind() != callerObjectKind {
		t.Fatal("root caller class/module/procedure/options frame was not restored after nested callback error")
	}
	if ctx.Variables != ctx.rootVariables || ctx.executeDepth != 0 || ctx.callDepth != 0 {
		t.Fatalf("root caller frame leaked after nested callback error: variablesRestored=%t executeDepth=%d callDepth=%d",
			ctx.Variables == ctx.rootVariables, ctx.executeDepth, ctx.callDepth)
	}
}

func TestWithEventsHandlerSuffixUsesCaseFoldedIdentifier(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "UnicodeFoldEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "FireChanged", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("RaiseEvent Changed(value)")},
		},
	}
	// The Kelvin sign is a Unicode letter whose lowercase form is ASCII "k".
	// VBA identifiers are case-insensitive, so the field Key and the handler
	// prefix key_ identify the same WithEvents field even though their UTF-8
	// byte lengths differ.
	sinkClass := &ast.Module{
		Name: "UnicodeFoldEventSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "Key", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "lastValue", Type: longType}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "key_Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("lastValue = value")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach", Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set Key = item")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LastValue", ReturnType: longType, Body: parseStatementsForContext("LastValue = lastValue")},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(sinkClass); err != nil { t.Fatal(err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New UnicodeFoldEventSource"))
	if err != nil { t.Fatal(err) }
	sink, err := ctx.Evaluate(parseExpressionForContext("New UnicodeFoldEventSink"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("source", source); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sink", sink); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(source)")); err != nil {
		t.Fatalf("bind Unicode case-folded WithEvents field: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("source.FireChanged(73)")); err != nil {
		t.Fatalf("dispatch Unicode case-folded WithEvents handler: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, _ := value.Int64(); got != 73 {
		t.Fatalf("Unicode WithEvents handler value = %d, want 73", got)
	}
}


func TestWithEventsLocalHandlerRecoveryDoesNotStopNextSubscriber(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "MultiSinkRecoverySource", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("RaiseEvent Changed(value)")},
		},
	}
	makeSink := func(name, body string) *ast.Module {
		return &ast.Module{Name: name, Kind: ast.ClassModule, Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "MultiSinkRecoverySource", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "seen", Type: longType}, {Name: "captured", Type: longType}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext(body)},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach", Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "MultiSinkRecoverySource", IsObject: true}, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set source = item")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Seen", ReturnType: longType, Body: parseStatementsForContext("Seen = seen")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: longType, Body: parseStatementsForContext("Captured = captured")},
		}}
	}
	firstClass := makeSink("MultiSinkRecoveryFirst", "On Error GoTo Failed\nErr.Raise 779, \"First.Subscriber\", \"locally handled\"\nseen = value\nExit Sub\nFailed:\ncaptured = Err.Number\nResume Next")
	secondClass := makeSink("MultiSinkRecoverySecond", "seen = value")
	for _, module := range []*ast.Module{sourceClass, firstClass, secondClass} {
		if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New MultiSinkRecoverySource"))
	if err != nil { t.Fatal(err) }
	first, err := ctx.Evaluate(parseExpressionForContext("New MultiSinkRecoveryFirst"))
	if err != nil { t.Fatal(err) }
	second, err := ctx.Evaluate(parseExpressionForContext("New MultiSinkRecoverySecond"))
	if err != nil { t.Fatal(err) }
	for name, value := range map[string]runtime.Variant{"source": source, "first": first, "second": second} {
		if err := ctx.DeclareVariable(name, value); err != nil { t.Fatal(err) }
	}
	if err := ctx.Execute(parseStatementsForContext("first.Attach(source)\nsecond.Attach(source)")); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("source.Fire(41)")); err != nil {
		t.Fatalf("locally handled error from first WithEvents subscriber stopped dispatch: %v", err)
	}
	for _, item := range []struct{name string; want int64}{
		{"first.Seen", 41}, {"second.Seen", 41}, {"first.Captured", 779},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(item.name))
		if err != nil { t.Fatal(err) }
		got, err := value.Int64()
		if err != nil { t.Fatal(err) }
		if got != item.want { t.Errorf("%s = %d, want %d", item.name, got, item.want) }
	}
}


// Successful source replacement must detach the old source before the new
// binding becomes observable. Clearing the WithEvents field must then detach
// the replacement as well, without invalidating either caller-owned source.
func TestWithEventsSuccessfulReplacementDetachesOldSourceAndNothingDetachesNewSource(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	makeSource := func(name string) *ast.Module {
		return &ast.Module{
			Name: name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.EventDeclaration{
					Access: ast.PublicAccess, Name: "Changed",
					Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				},
				&ast.ProcedureDeclaration{
					Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
					Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
					Body: parseStatementsForContext("RaiseEvent Changed(value)"),
				},
			},
		}
	}
	sinkClass := &ast.Module{
		Name: "ReplacingWithEventsSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess, IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}},
			},
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "lastValue", Type: longType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("lastValue = value"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LastValue",
				ReturnType: longType, Body: parseStatementsForContext("LastValue = lastValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Detach",
				Body: parseStatementsForContext("Set source = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{
		makeSource("ReplacementOldSource"), makeSource("ReplacementNewSource"), sinkClass,
	}); err != nil {
		t.Fatalf("register WithEvents fixtures: %v", err)
	}

	oldSource, err := ctx.Evaluate(parseExpressionForContext("New ReplacementOldSource"))
	if err != nil { t.Fatalf("create old source: %v", err) }
	newSource, err := ctx.Evaluate(parseExpressionForContext("New ReplacementNewSource"))
	if err != nil { t.Fatalf("create new source: %v", err) }
	sinkValue, err := ctx.Evaluate(parseExpressionForContext("New ReplacingWithEventsSink"))
	if err != nil { t.Fatalf("create sink: %v", err) }
	for name, value := range map[string]runtime.Variant{
		"oldSource": oldSource, "newSource": newSource, "sink": sinkValue,
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	oldObject, err := oldSource.Object()
	if err != nil { t.Fatal(err) }
	newObject, err := newSource.Object()
	if err != nil { t.Fatal(err) }
	oldInstance := oldObject.(*classInstance)
	newInstance := newObject.(*classInstance)

	if err := ctx.Execute(parseStatementsForContext("sink.Attach(oldSource)")); err != nil {
		t.Fatalf("bind old source: %v", err)
	}
	if got := len(oldInstance.listeners["changed"]); got != 1 {
		t.Fatalf("old source listeners after initial bind = %d, want 1", got)
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(newSource)")); err != nil {
		t.Fatalf("replace WithEvents source: %v", err)
	}
	if got := len(oldInstance.listeners["changed"]); got != 0 {
		t.Fatalf("old source listeners after replacement = %d, want 0", got)
	}
	if got := len(newInstance.listeners["changed"]); got != 1 {
		t.Fatalf("new source listeners after replacement = %d, want 1", got)
	}

	if err := ctx.Execute(parseStatementsForContext("oldSource.Fire(10)")); err != nil {
		t.Fatalf("fire detached old source: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("newSource.Fire(20)")); err != nil {
		t.Fatalf("fire active new source: %v", err)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := last.Int64(); valueErr != nil || got != 20 {
		t.Fatalf("sink value after old/new source events = %v, %v; want 20", last, valueErr)
	}

	if err := ctx.Execute(parseStatementsForContext("sink.Detach()")); err != nil {
		t.Fatalf("clear WithEvents source: %v", err)
	}
	if got := len(newInstance.listeners["changed"]); got != 0 {
		t.Fatalf("new source listeners after Set Nothing = %d, want 0", got)
	}
	if err := ctx.Execute(parseStatementsForContext("newSource.Fire(30)")); err != nil {
		t.Fatalf("fire source after Set Nothing: %v", err)
	}
	last, err = ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := last.Int64(); valueErr != nil || got != 20 {
		t.Fatalf("sink value after detached source event = %v, %v; want unchanged 20", last, valueErr)
	}

	// Both source variables remain independently usable after detachment.
	if err := ctx.Execute(parseStatementsForContext("oldSource.Fire(40)\nnewSource.Fire(50)")); err != nil {
		t.Fatalf("caller-owned sources invalidated by sink detachment: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


// A handler may detach its own WithEvents source re-entrantly. The active
// callback lease must allow the current handler to finish while generation
// invalidation prevents any later callback from the old source.
func TestWithEventsHandlerCanDetachItsOwnSourceReentrantly(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "ReentrantDetachSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("RaiseEvent Changed(value)")},
		},
	}
	sinkClass := &ast.Module{
		Name: "ReentrantDetachSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "ReentrantDetachSource", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "lastValue", Type: longType}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("lastValue = value\nSet source = Nothing")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach", Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "ReentrantDetachSource", IsObject: true}, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set source = item")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LastValue", ReturnType: longType, Body: parseStatementsForContext("LastValue = lastValue")},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{sourceClass, sinkClass}); err != nil {
		t.Fatalf("register re-entrant event fixtures: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New ReentrantDetachSource"))
	if err != nil { t.Fatalf("create source: %v", err) }
	sink, err := ctx.Evaluate(parseExpressionForContext("New ReentrantDetachSink"))
	if err != nil { t.Fatalf("create sink: %v", err) }
	if err := ctx.DeclareVariable("source", source); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sink", sink); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("sink.Attach source")); err != nil {
		t.Fatalf("attach source: %v", err)
	}
	sourceObject, err := source.Object()
	if err != nil { t.Fatal(err) }
	sourceInstance := sourceObject.(*classInstance)
	if got := len(sourceInstance.listeners["changed"]); got != 1 {
		t.Fatalf("listeners before re-entrant detach = %d, want 1", got)
	}

	if err := ctx.Execute(parseStatementsForContext("source.Fire 41")); err != nil {
		t.Fatalf("fire event whose handler detaches itself: %v", err)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := last.Int64(); valueErr != nil || got != 41 {
		t.Fatalf("handler result after self-detach = %v, %v; want 41", last, valueErr)
	}
	if got := len(sourceInstance.listeners["changed"]); got != 0 {
		t.Fatalf("listeners after re-entrant detach = %d, want 0", got)
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire 99")); err != nil {
		t.Fatalf("fire source after re-entrant detach: %v", err)
	}
	last, err = ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := last.Int64(); valueErr != nil || got != 41 {
		t.Fatalf("handler ran after re-entrant detach: value=%v err=%v, want unchanged 41", last, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


// A WithEvents handler may replace its own source while an event from the
// previous source is in flight. The active callback must finish, the old
// subscription must be removed, and later events must route only to the new
// source.
func TestWithEventsHandlerCanReplaceItsSourceDuringDispatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "ReentrantReplaceEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)"),
			},
		},
	}
	sinkClass := &ast.Module{
		Name: "ReentrantReplaceEventSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, IsWithEvents: true, Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "ReentrantReplaceEventSource", IsObject: true}}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "lastValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("lastValue = value\nSet source = replacementSource"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "ReentrantReplaceEventSource", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LastValue",
				ReturnType: longType, Body: parseStatementsForContext("LastValue = lastValue"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{sourceClass, sinkClass}); err != nil {
		t.Fatalf("register re-entrant replacement fixtures: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim oldSource As ReentrantReplaceEventSource
Dim replacementSource As ReentrantReplaceEventSource
Dim sink As ReentrantReplaceEventSink
Set oldSource = New ReentrantReplaceEventSource
Set replacementSource = New ReentrantReplaceEventSource
Set sink = New ReentrantReplaceEventSink
sink.Attach oldSource
`)); err != nil {
		t.Fatalf("create and attach event objects: %v", err)
	}
	oldValue, err := ctx.Evaluate(parseExpressionForContext("oldSource"))
	if err != nil { t.Fatal(err) }
	newValue, err := ctx.Evaluate(parseExpressionForContext("replacementSource"))
	if err != nil { t.Fatal(err) }
	oldObject, err := oldValue.Object()
	if err != nil { t.Fatal(err) }
	newObject, err := newValue.Object()
	if err != nil { t.Fatal(err) }
	oldInstance := oldObject.(*classInstance)
	newInstance := newObject.(*classInstance)

	if err := ctx.Execute(parseStatementsForContext("oldSource.Fire 41")); err != nil {
		t.Fatalf("dispatch callback that replaces its own source: %v", err)
	}
	readLast := func() int64 {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext("sink.LastValue"))
		if err != nil { t.Fatal(err) }
		number, err := value.Int64()
		if err != nil { t.Fatal(err) }
		return number
	}
	if got := readLast(); got != 41 {
		t.Fatalf("callback did not finish before replacement committed: LastValue=%d, want 41", got)
	}
	if got := len(oldInstance.listeners["changed"]); got != 0 {
		t.Fatalf("old source subscriptions after re-entrant replacement = %d, want 0", got)
	}
	if got := len(newInstance.listeners["changed"]); got != 1 {
		t.Fatalf("replacement source subscriptions = %d, want 1", got)
	}

	if err := ctx.Execute(parseStatementsForContext("oldSource.Fire 99")); err != nil {
		t.Fatalf("dispatch old source after replacement: %v", err)
	}
	if got := readLast(); got != 41 {
		t.Fatalf("old source still reached sink after replacement: LastValue=%d, want 41", got)
	}
	if err := ctx.Execute(parseStatementsForContext("replacementSource.Fire 52")); err != nil {
		t.Fatalf("dispatch replacement source: %v", err)
	}
	if got := readLast(); got != 52 {
		t.Fatalf("replacement source did not reach sink: LastValue=%d, want 52", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


// Host-side event handlers are an external callback boundary: a panic must
// become an ordinary error instead of unwinding through the VBA event source.
// The returned unsubscribe closure must remain safe when called repeatedly.
func TestHostEventSubscriptionContainsPanicAndUnsubscribeIsIdempotent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "HostPanicEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)")},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil { t.Fatal(err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New HostPanicEventSource"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("hostPanicSource", source); err != nil { t.Fatal(err) }
	unsubscribe, err := ctx.SubscribeEvent(source, "Changed", func([]runtime.Variant) error {
		panic("host callback sentinel")
	})
	if err != nil { t.Fatalf("subscribe host callback: %v", err) }
	dispatchErr := ctx.Execute(parseStatementsForContext("hostPanicSource.Fire 1"))
	if dispatchErr == nil || !strings.Contains(dispatchErr.Error(), "host event callback panic") ||
		!strings.Contains(dispatchErr.Error(), "host callback sentinel") {
		t.Fatalf("panic was not converted to a descriptive callback error: %v", dispatchErr)
	}
	unsubscribe()
	unsubscribe()
	if err := ctx.Execute(parseStatementsForContext("hostPanicSource.Fire 2")); err != nil {
		t.Fatalf("dispatch after repeated unsubscribe: %v", err)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


// Event dispatch uses a stable snapshot: subscriptions removed or added by a
// callback affect the next event, not the dispatch already in progress.
func TestEventDispatchUsesStableSnapshotWhenHandlersMutateSubscriptions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "StableSnapshotEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)")},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil { t.Fatal(err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New StableSnapshotEventSource"))
	if err != nil { t.Fatal(err) }

	var calls []string
	var unsubscribeSecond func()
	var unsubscribeThird func()
	var subscribeErr error
	_, err = ctx.SubscribeEvent(source, "Changed", func([]runtime.Variant) error {
		calls = append(calls, "first")
		if unsubscribeSecond != nil {
			unsubscribeSecond()
			unsubscribeSecond = nil
		}
		if unsubscribeThird == nil {
			unsubscribeThird, subscribeErr = func() (func(), error) {
				return ctx.SubscribeEvent(source, "Changed", func([]runtime.Variant) error {
					calls = append(calls, "third")
					return nil
				})
			}()
		}
		return subscribeErr
	})
	if err != nil { t.Fatalf("subscribe first handler: %v", err) }
	unsubscribeSecond, err = ctx.SubscribeEvent(source, "Changed", func([]runtime.Variant) error {
		calls = append(calls, "second")
		return nil
	})
	if err != nil { t.Fatalf("subscribe second handler: %v", err) }

	if err := ctx.DeclareVariable("stableSnapshotSource", source); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("stableSnapshotSource.Fire 1")); err != nil {
		t.Fatalf("first event dispatch: %v", err)
	}
	if got, want := strings.Join(calls, ","), "first,second"; got != want {
		t.Fatalf("first dispatch order = %q, want %q", got, want)
	}

	calls = nil
	if err := ctx.Execute(parseStatementsForContext("stableSnapshotSource.Fire 2")); err != nil {
		t.Fatalf("second event dispatch: %v", err)
	}
	if got, want := strings.Join(calls, ","), "first,third"; got != want {
		t.Fatalf("second dispatch order = %q, want %q", got, want)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


// Class_Terminate may call into another object and synchronously dispatch its
// event. The terminating instance must not poison the shared EvaluationContext
// frame or suppress unrelated event delivery.
func TestClassTerminateCanDispatchAnotherObjectsEvent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "TerminateDispatchSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)")},
		},
	}
	terminatorClass := &ast.Module{
		Name: "TerminateDispatchOwner",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("terminateDispatchSource.Fire(73)")},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(terminatorClass); err != nil { t.Fatal(err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New TerminateDispatchSource"))
	if err != nil { t.Fatal(err) }
	owner, err := ctx.Evaluate(parseExpressionForContext("New TerminateDispatchOwner"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("terminateDispatchSource", source); err != nil { t.Fatal(err) }

	var received []int64
	unsubscribe, err := ctx.SubscribeEvent(source, "Changed", func(arguments []runtime.Variant) error {
		if len(arguments) != 1 { t.Fatalf("event arguments = %d, want 1", len(arguments)) }
		value, valueErr := arguments[0].Int64()
		if valueErr != nil { return valueErr }
		received = append(received, value)
		return nil
	})
	if err != nil { t.Fatalf("subscribe source event: %v", err) }

	if err := ctx.ReleaseObject(owner); err != nil {
		t.Fatalf("release owner with event dispatch in Class_Terminate: %v", err)
	}
	if len(received) != 1 || received[0] != 73 {
		t.Fatalf("events received during termination = %v, want [73]", received)
	}
	if err := ctx.Execute(parseStatementsForContext("terminateDispatchSource.Fire(91)")); err != nil {
		t.Fatalf("source dispatch after owner termination: %v", err)
	}
	if len(received) != 2 || received[1] != 91 {
		t.Fatalf("events received after termination = %v, want [73 91]", received)
	}
	unsubscribe()
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


// Releasing an event source from one of its own host callbacks must close
// dispatch immediately: later entries in the already captured listener
// snapshot must not run against an object that is being torn down.
func TestEventHandlerCanReleaseItsSourceAndStopRemainingSnapshot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceClass := &ast.Module{
		Name: "SelfReleasingEventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{Access: ast.PublicAccess, Name: "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("RaiseEvent Changed(value)")},
		},
	}
	if err := ctx.RegisterClassModule(sourceClass); err != nil { t.Fatal(err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New SelfReleasingEventSource"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("selfReleasingSource", source); err != nil { t.Fatal(err) }

	var calls []string
	first, err := ctx.SubscribeEvent(source, "Changed", func(arguments []runtime.Variant) error {
		calls = append(calls, "first")
		return ctx.ReleaseObject(source)
	})
	if err != nil { t.Fatalf("subscribe first listener: %v", err) }
	defer first()
	second, err := ctx.SubscribeEvent(source, "Changed", func(arguments []runtime.Variant) error {
		calls = append(calls, "second")
		return nil
	})
	if err != nil { t.Fatalf("subscribe second listener: %v", err) }
	defer second()

	if err := ctx.Execute(parseStatementsForContext("selfReleasingSource.Fire(5)")); err != nil {
		t.Fatalf("event invocation after source release from callback: %v", err)
	}
	if len(calls) != 1 || calls[0] != "first" {
		t.Fatalf("callbacks after source release = %v, want [first]", calls)
	}
	if err := ctx.ReleaseObject(source); err != nil {
		t.Fatalf("releasing already disposed source should be idempotent: %v", err)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


func TestWithEventsRebindRejectsWorkAfterDisposalBegins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "DisposalRebindGuard"}},
		withEventsGeneration: map[string]uint64{"source": 4},
		withEventsUnsubs:     make(map[string][]func()),
		listeners:            make(map[string]map[uint64]EventHandler),
	}
	// Model a setter whose outer liveness check has already passed while
	// disposal begins before it enters the WithEvents critical section.
	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()

	err := instance.bindWithEvents("source", nil, runtime.Empty(), ast.SetAssignment)
	if !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("queued WithEvents rebind during disposal = %v, want ErrObjectDisposed", err)
	}
	if got := instance.withEventsGeneration["source"]; got != 4 {
		t.Fatalf("WithEvents generation changed during rejected rebind: got %d, want 4", got)
	}
	if len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("subscriptions changed during rejected rebind: %d fields, want 0", len(instance.withEventsUnsubs))
	}
}

// A concurrent detach request arriving while adapter cleanup is in flight
// must be coalesced into a retry pass. Otherwise a failed callback can be
// republished after the competing detach has already taken its empty snapshot.
func TestConcurrentDetachRetriesCleanupPublishedByActivePass(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	instance := &classInstance{
		withEventsUnsubs:     map[string][]func(){"source": {func() {
			if calls.Add(1) == 1 {
				close(started)
				<-release
				panic("transient unsubscribe failure")
			}
		}}},
		withEventsGeneration: make(map[string]uint64),
		listeners:            make(map[string]map[uint64]EventHandler),
	}
	done := make(chan error, 1)
	go func() { done <- instance.detachWithEvents() }()
	<-started
	if err := instance.detachWithEvents(); err != nil {
		t.Fatalf("coalesced detach request: %v", err)
	}
	close(release)
	if err := <-done; err == nil {
		t.Fatal("first detach pass should report the transient cleanup failure")
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("unsubscribe attempts = %d, want 2 (initial attempt plus retry)", got)
	}
	if got := len(instance.withEventsUnsubs["source"]); got != 0 {
		t.Fatalf("retained cleanup callbacks after retry = %d, want 0", got)
	}
}


func TestWithEventsBindingReservationRejectsConcurrentAndReentrantSameField(t *testing.T) {
	instance := &classInstance{}
	release, err := instance.beginWithEventsBinding("source")
	if err != nil { t.Fatalf("reserve first binding: %v", err) }
	if _, err := instance.beginWithEventsBinding("source"); err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatalf("second same-field binding error = %v, want in-progress rejection", err)
	}
	// Different fields are independent and must not be serialized behind an
	// adapter call for this field.
	releaseOther, err := instance.beginWithEventsBinding("other")
	if err != nil { t.Fatalf("reserve independent field: %v", err) }
	releaseOther()
	release()
	release() // release is idempotent
	releaseAgain, err := instance.beginWithEventsBinding("source")
	if err != nil { t.Fatalf("reserve field after completion: %v", err) }
	releaseAgain()
}


func TestWithEventsCommitPinMakesReentrantDisposalRetryable(t *testing.T) {
	instance := &classInstance{}
	if err := instance.beginWithEventsCommit(); err != nil {
		t.Fatalf("begin commit: %v", err)
	}
	err := instance.finishDisposeUnderGuard()
	if !errors.Is(err, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("dispose during WithEvents commit = %v, want retryable in-progress error", err)
	}
	if instance.fields != nil {
		t.Fatal("disposal closed fields while a WithEvents commit was active")
	}
	instance.endWithEventsCommit()
	if got := instance.withEventsCommits; got != 0 {
		t.Fatalf("active commit count = %d, want 0", got)
	}
}

func TestWithEventsCommitCannotBeginAfterDisposalStarts(t *testing.T) {
	instance := &classInstance{}
	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()
	if err := instance.beginWithEventsCommit(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("begin commit during disposal = %v, want ErrObjectDisposed", err)
	}
	if got := instance.withEventsCommits; got != 0 {
		t.Fatalf("active commit count after rejected begin = %d, want 0", got)
	}
}


func TestWithEventsPublishesGenerationWhenAssignmentCommittedWithCleanupError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "CommittedWithEventsAssignment"}},
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs: make(map[string][]func()),
		listeners: make(map[string]map[uint64]EventHandler),
	}
	cleanupFailure := errors.New("old object release failed after replacement")
	storage := &variable{
		name: "source",
		writeValue: func(runtime.Variant, ast.AssignmentKind) error {
			return markAssignmentCommitted(cleanupFailure)
		},
	}

	err := instance.bindWithEvents("source", storage, runtime.Empty(), ast.SetAssignment)
	if !errors.Is(err, cleanupFailure) {
		t.Fatalf("binding error = %v, want committed cleanup failure", err)
	}
	if got := instance.withEventsGeneration["source"]; got != 1 {
		t.Fatalf("published generation = %d, want 1 after committed assignment", got)
	}
	if got := instance.withEventsCommits; got != 0 {
		t.Fatalf("active commit count = %d, want 0", got)
	}
	if instance.withEventsBinding["source"] {
		t.Fatal("field reservation remained held after committed assignment")
	}
}


func TestDisposeDefersClassTerminateWhileWithEventsCommitIsActive(t *testing.T) {
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "DeferredTerminate"}},
		initialized: true,
	}
	if err := instance.beginWithEventsCommit(); err != nil {
		t.Fatalf("begin WithEvents commit: %v", err)
	}

	// Disposal must remain retryable and must not consume the one-shot
	// termination callback while a commit still owns the instance.
	err := instance.dispose()
	if !errors.Is(err, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("dispose during active commit = %v, want disposal-in-progress", err)
	}
	if instance.terminationDone {
		t.Fatal("Class_Terminate was marked done while commit was still active")
	}
	instance.referenceMu.Lock()
	stillDisposing := instance.disposing
	instance.referenceMu.Unlock()
	if stillDisposing {
		t.Fatal("disposal admission flag remained set after deferring teardown")
	}

	instance.endWithEventsCommit()
	if got := instance.withEventsCommits; got != 0 {
		t.Fatalf("active commit count after completion = %d, want 0", got)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("retry disposal after commit completion: %v", err)
	}
	if !instance.terminationDone {
		t.Fatal("Class_Terminate was not consumed by the successful retry")
	}
	instance.referenceMu.Lock()
	disposed := instance.disposed
	instance.referenceMu.Unlock()
	if !disposed {
		t.Fatal("instance was not marked disposed after retry")
	}
	// A later retry must not run the one-shot termination callback again.
	if err := instance.dispose(); err != nil {
		t.Fatalf("idempotent disposal after successful retry: %v", err)
	}
	if !instance.terminationDone {
		t.Fatal("Class_Terminate one-shot state was reset")
	}
}

type reentrantDisposeEventSource struct {
	onUnsubscribe func()
	handler       func([]runtime.Variant) error
}

func (s *reentrantDisposeEventSource) SubscribeEvent(_ string, handler func([]runtime.Variant) error) (func(), error) {
	s.handler = handler
	var once sync.Once
	return func() {
		once.Do(func() {
			if s.onUnsubscribe != nil {
				s.onUnsubscribe()
			}
			s.handler = nil
		})
	}, nil
}

func TestWithEventsUnsubscribeReentrantDisposeIsDeferredUntilCommitCompletes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sinkClass := &ast.Module{
		Name: "ReentrantUnsubscribeSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{
					Name: "source",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
				}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess,
				Kind: ast.SubProcedure,
				Name: "source_Changed",
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatalf("register sink class: %v", err)
	}
	sinkValue, err := ctx.Evaluate(parseExpressionForContext("New ReentrantUnsubscribeSink"))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	if err := ctx.DeclareVariable("sink", sinkValue); err != nil {
		t.Fatalf("declare sink: %v", err)
	}

	first := &reentrantDisposeEventSource{}
	second := &reentrantDisposeEventSource{}
	if err := ctx.DeclareVariable("firstSource", runtime.ObjectValue(first)); err != nil {
		t.Fatalf("declare first source: %v", err)
	}
	if err := ctx.DeclareVariable("secondSource", runtime.ObjectValue(second)); err != nil {
		t.Fatalf("declare second source: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set sink.source = firstSource")); err != nil {
		t.Fatalf("bind first WithEvents source: %v", err)
	}

	var reentrantErr error
	first.onUnsubscribe = func() {
		reentrantErr = ctx.ReleaseObject(sinkValue)
	}
	if err := ctx.Execute(parseStatementsForContext("Set sink.source = secondSource")); err != nil {
		t.Fatalf("replace WithEvents source: %v", err)
	}
	if !errors.Is(reentrantErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("reentrant ReleaseObject from Unsubscribe = %v, want disposal-in-progress", reentrantErr)
	}
	if err := ctx.ReleaseObject(sinkValue); err != nil {
		t.Fatalf("retry ReleaseObject after WithEvents commit: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}

