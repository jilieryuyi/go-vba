package interpreter

import (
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
	if !ctx.resumeNext || ctx.errorLabel != "" || ctx.handlerActive {
		t.Fatalf("caller Resume Next state not retained: ResumeNext=%t ErrorLabel=%q HandlerActive=%t",
			ctx.resumeNext, ctx.errorLabel, ctx.handlerActive)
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
	assertErrMetadata(t, ctx, 736, "method handles getter fault", "nested.getter")
	if ctx.errorLabel != "CallerFailed" || ctx.resumeNext || ctx.handlerActive {
		t.Fatalf("caller handler frame changed: ErrorLabel=%q ResumeNext=%t HandlerActive=%t",
			ctx.errorLabel, ctx.resumeNext, ctx.handlerActive)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("method-local recovery leaked frames: callDepth=%d executeDepth=%d callStack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
	if ctx.Variables != ctx.rootVariables {
		t.Fatal("method-local recovery did not restore caller variable environment")
	}
}
