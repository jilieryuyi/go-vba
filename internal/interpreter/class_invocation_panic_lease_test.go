package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInvocationPanicRestoresFrameAndReleasesInvocationLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicValue := &struct{ label string }{label: "intentional invocation panic"}
	if err := ctx.RegisterBuiltinFunction("PanicDuringClassCall", func([]runtime.Variant) (runtime.Variant, error) {
		panic(panicValue)
	}); err != nil {
		t.Fatalf("register panic builtin: %v", err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "InvocationPanicLeaseProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Explode",
				Body: parseStatementsForContext("PanicDuringClassCall()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New InvocationPanicLeaseProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	procedure := instance.class.procedures[normalizeIdentifier("Explode")][0]

	// Use a distinct live object as the caller's With/Me identity sentinel.
	// Comparing only Variant.Kind would miss restoring the wrong Class instance.
	sentinelValue, err := ctx.Evaluate(parseExpressionForContext("New InvocationPanicLeaseProbe"))
	if err != nil {
		t.Fatalf("construct caller sentinel: %v", err)
	}
	sentinelObject, err := sentinelValue.Object()
	if err != nil {
		t.Fatalf("read caller sentinel: %v", err)
	}
	originalObject := ctx.currentObject
	ctx.currentObject = sentinelValue

	previousVariables := ctx.Variables
	previousProcedures := ctx.procedures
	previousOptions := ctx.Options
	previousModule := ctx.currentModule
	previousObject := ctx.currentObject

	// Model an already-active caller. A panic in the nested Class member must
	// restore this non-empty execution state rather than merely return fields
	// to their zero values.
	callerFrameInfo := runtime.ErrorFrame{Module: "CallerModule", Procedure: "Outer"}
	callerFrame, err := ctx.projectExecution.enter(callerFrameInfo, nil)
	if err != nil {
		t.Fatalf("enter caller project frame: %v", err)
	}
	ctx.activeProjectFrame = callerFrame
	ctx.currentStaticLocals = NewEnvironment()
	ctx.currentProcedureStatic = true
	ctx.callDepth = 1
	ctx.executeDepth = 1
	ctx.callStack = []runtime.ErrorFrame{callerFrameInfo}
	previousStaticLocals := ctx.currentStaticLocals
	previousProcedureStatic := ctx.currentProcedureStatic
	previousProjectFrame := ctx.activeProjectFrame
	previousCallDepth := ctx.callDepth
	previousExecuteDepth := ctx.executeDepth
	previousCallStack := append([]runtime.ErrorFrame(nil), ctx.callStack...)

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = instance.invokeBound(procedure, nil)
	}()
	if recovered != panicValue {
		t.Fatalf("recovered panic = %#v, want original panic payload %#v", recovered, panicValue)
	}

	instance.referenceMu.Lock()
	active, disposing, disposed := instance.activeInvocations, instance.disposing, instance.disposed
	instance.referenceMu.Unlock()
	if active != 0 || disposing || disposed {
		t.Fatalf("instance after panic: active=%d disposing=%t disposed=%t; want 0,false,false",
			active, disposing, disposed)
	}
	actualObject, actualObjectErr := ctx.currentObject.Object()
	if actualObjectErr != nil || actualObject != sentinelObject {
		t.Fatalf("caller object identity after panic = %T (%v), want original sentinel %T",
			actualObject, actualObjectErr, sentinelObject)
	}
	if ctx.Variables != previousVariables || len(ctx.procedures) != len(previousProcedures) ||
		ctx.Options != previousOptions || ctx.currentModule != previousModule ||
		ctx.currentObject.Kind() != previousObject.Kind() ||
		ctx.currentStaticLocals != previousStaticLocals ||
		ctx.currentProcedureStatic != previousProcedureStatic ||
		ctx.activeProjectFrame != previousProjectFrame ||
		ctx.callDepth != previousCallDepth || ctx.executeDepth != previousExecuteDepth ||
		len(ctx.callStack) != len(previousCallStack) {
		t.Fatal("EvaluationContext execution frame was not restored after a Class procedure panic")
	}
	for index := range previousCallStack {
		if ctx.callStack[index] != previousCallStack[index] {
			t.Fatalf("call stack frame %d was not restored after panic: got %+v, want %+v",
				index, ctx.callStack[index], previousCallStack[index])
		}
	}

	if depth := ctx.projectExecution.depth(); depth != 1 {
		t.Fatalf("project coordinator depth after nested panic = %d, want caller frame retained (1)", depth)
	}
	if frames := ctx.projectExecution.snapshotFor(callerFrame); len(frames) != 1 ||
		frames[0].Module != "CallerModule" || frames[0].Procedure != "Outer" {
		t.Fatalf("caller project lineage after nested panic = %+v, want CallerModule.Outer", frames)
	}
	ctx.activeProjectFrame = nil
	ctx.currentStaticLocals = nil
	ctx.currentProcedureStatic = false
	ctx.callDepth = 0
	ctx.executeDepth = 0
	ctx.callStack = nil
	ctx.projectExecution.leave(callerFrame)
	ctx.currentObject = originalObject

	if err := ctx.ReleaseObject(sentinelValue); err != nil {
		t.Fatalf("release caller sentinel: %v", err)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release instance after panic: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after panic: %v", err)
	}
}
