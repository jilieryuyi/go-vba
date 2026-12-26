package interpreter

import (
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestMeResolvesToActiveClassInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "MeProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Value",
				ReturnType: longType,
				Body:       parseStatementsForContext("Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "WriteThroughMe",
				Body: parseStatementsForContext("Me.Value = 29"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "ReadThroughMe",
				ReturnType: longType,
				Body:       parseStatementsForContext("ReadThroughMe = Me.Value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New MeProbe"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("probe", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("probe.WriteThroughMe()")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("probe.ReadThroughMe()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 29 {
		t.Fatalf("Me.Value = %v, want 29", value)
	}
	if _, err := ctx.Resolve("Me"); err == nil {
		t.Fatal("Me outside a class instance procedure must fail")
	}
}

func TestClassMethodPropagatesUnhandledPropertyGetErrorToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "NestedAccessorFailure",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType,
				Body: parseStatementsForContext(
					"Err.Raise 735, \"nested.getter\", \"unhandled accessor failure\"\n" +
						"Value = 99"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "ReadThroughMethod", ReturnType: longType,
				Body: parseStatementsForContext("ReadThroughMethod = Me.Value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New NestedAccessorFailure"))
	if err != nil {
		t.Fatalf("create instance: %v", err)
	}
	if err := ctx.DeclareVariable("probe", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"observed = probe.ReadThroughMethod()\n" +
			"observed = Err.Number",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should receive nested accessor failure: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("observed"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 735 {
		t.Fatalf("Err.Number observed by caller = %v, want 735", value)
	}
	assertErrMetadata(t, ctx, 735, "unhandled accessor failure", "nested.getter")
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("nested accessor failure leaked frames: callDepth=%d executeDepth=%d callStack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
	if !ctx.resumeState.resumeNext || ctx.resumeState.errorLabel != "" || ctx.resumeState.handlerActive {
		t.Fatalf("caller Resume Next state not retained: ResumeNext=%t ErrorLabel=%q HandlerActive=%t",
			ctx.resumeState.resumeNext, ctx.resumeState.errorLabel, ctx.resumeState.handlerActive)
	}
}

func TestClassMethodHandlesNestedPropertyGetErrorWithoutLeakingHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "HandledNestedAccessorFailure",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType,
				Body: parseStatementsForContext("Err.Raise 736, \"nested.getter\", \"method handles getter fault\""),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "ReadThroughMethod", ReturnType: longType,
				Body: parseStatementsForContext(
					"On Error GoTo Failed\n" +
						"ReadThroughMethod = Me.Value\n" +
						"Exit Function\n" +
						"Failed:\n" +
						"ReadThroughMethod = Err.Number\n" +
						"Resume Next"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New HandledNestedAccessorFailure"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("probe", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo CallerFailed\n" +
			"observed = probe.ReadThroughMethod()\n" +
			"GoTo Done\n" +
			"CallerFailed:\n" +
			"observed = -1\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("method should handle nested Property Get error: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("observed"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 736 {
		t.Fatalf("method result = %v, want handled Err.Number 736", value)
	}
	assertErrClearedAfterResume(t, ctx, 736, "method handles getter fault")
	if ctx.resumeState.errorLabel != "CallerFailed" || ctx.resumeState.resumeNext || ctx.resumeState.handlerActive {
		t.Fatalf("caller handler frame changed: ErrorLabel=%q ResumeNext=%t HandlerActive=%t",
			ctx.resumeState.errorLabel, ctx.resumeState.resumeNext, ctx.resumeState.handlerActive)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("method-local recovery leaked frames: callDepth=%d executeDepth=%d callStack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
	if ctx.Variables != ctx.rootVariables {
		t.Fatal("method-local recovery did not restore caller variable environment")
	}
}


func TestNestedClassMethodPanicRestoresEnclosingMe(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	innerClass := &ast.Module{
		Name: "InnerPanicProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Crash",
				Body: parseStatementsForContext("PanicNow()"),
			},
		},
	}
	if err := ctx.RegisterClassModule(innerClass); err != nil {
		t.Fatalf("register inner class: %v", err)
	}
	innerValue, err := ctx.Evaluate(parseExpressionForContext("New InnerPanicProbe"))
	if err != nil {
		t.Fatalf("create inner instance: %v", err)
	}
	innerObject, err := innerValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	inner := innerObject.(*classInstance)

	outerClass := &ast.Module{
		Name: "OuterPanicProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mValue", Type: longType,
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "ReadAfterNestedPanic",
				ReturnType: longType,
				Body: parseStatementsForContext("InvokeNestedAndRecover()\nReadAfterNestedPanic = Me.mValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(outerClass); err != nil {
		t.Fatalf("register outer class: %v", err)
	}
	outerValue, err := ctx.Evaluate(parseExpressionForContext("New OuterPanicProbe"))
	if err != nil {
		t.Fatalf("create outer instance: %v", err)
	}
	outerObject, err := outerValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	outer := outerObject.(*classInstance)
	if err := outer.fields.Assign("mValue", runtime.Long(42), ast.LetAssignment); err != nil {
		t.Fatalf("initialize outer field: %v", err)
	}

	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("nested class method panic")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("InvokeNestedAndRecover", func([]runtime.Variant) (runtime.Variant, error) {
		procedure := inner.findProcedure("Crash", ast.SubProcedure)
		if procedure == nil {
			return runtime.Variant{}, ErrUnknownProcedure
		}
		func() {
			defer func() {
				if recovered := recover(); recovered != "nested class method panic" {
					panic(recovered)
				}
			}()
			_, _ = inner.invokeBound(procedure, nil)
		}()
		current, objectErr := ctx.currentObject.Object()
		if objectErr != nil || current != outer {
			return runtime.Variant{}, fmt.Errorf("nested panic did not restore enclosing Me: current=%T err=%v", current, objectErr)
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register nested invocation function: %v", err)
	}

	if err := ctx.DeclareVariable("probe", outerValue); err != nil {
		t.Fatalf("declare outer instance: %v", err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("probe.ReadAfterNestedPanic()"))
	if err != nil {
		t.Fatalf("outer method after recovered nested panic: %v", err)
	}
	if got, convErr := result.Int64(); convErr != nil || got != 42 {
		t.Fatalf("outer method result = %v, %v; want 42", result, convErr)
	}
	if ctx.currentObject.Kind() != runtime.NothingKind {
		t.Fatalf("top-level current object was not restored to the Nothing sentinel after nested invocation: %s", ctx.currentObject.Kind())
	}
	if ctx.Variables != ctx.rootVariables || ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("nested class invocation leaked context state: variablesRestored=%t callDepth=%d executeDepth=%d callStack=%d",
			ctx.Variables == ctx.rootVariables, ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}
}
