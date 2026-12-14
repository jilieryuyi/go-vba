package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Property Let accessor owns its error handler. A nested procedure mutates
// the forwarded Optional Variant ByRef argument and raises; Resume Next must
// continue in the accessor, without leaking its handler into the caller.
func TestPropertyLetOptionalByRefAccessorOwnHandlerPreservesStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertyLetOptionalByRefAccessorHandler",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mCaptured", Type: variantType},
				{Name: "mHandledNumber", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateThenRaise",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext(
					"target = target + 1\nmCaptured = target\n" +
						"Err.Raise 723, \"property.let.nested\", \"nested mutation failed\"",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"On Error GoTo Handler\n" +
						"MutateThenRaise index\n" +
						"mCaptured = index\n" +
						"GoTo Done\n" +
						"Handler:\nmHandledNumber = Err.Number\nResume Next\n" +
						"Done:",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "HandledNumber", ReturnType: longType,
				Body: parseStatementsForContext("HandledNumber = mHandledNumber"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetOptionalByRefAccessorHandler"))
	if err != nil {
		t.Fatalf("create class: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"observed": runtime.Long(0),
		"mCapturedAfterOmitted": runtime.Long(0),
		"callerAfterOmitted": runtime.Long(0),
		"mCapturedAfterSupplied": runtime.Long(0),
		"handlerAfterCall": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"item.Value = 1\n" +
			"mCapturedAfterOmitted = item.Captured\n" +
			"callerAfterOmitted = callerValue\n" +
			"handlerAfterCall = item.HandledNumber\n" +
			"item.Value(callerValue) = 1\n" +
			"mCapturedAfterSupplied = item.Captured\n" +
			"handlerAfterCall = item.HandledNumber",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("accessor-local handler should consume nested failures: %v", err)
	}

	for name, want := range map[string]int64{
		"mCapturedAfterOmitted": 11,
		"callerAfterOmitted": 30,
		"mCapturedAfterSupplied": 31,
		"callerValue": 31,
		"handlerAfterCall": 723,
	} {
		value, readErr := ctx.Evaluate(parseExpressionForContext(name))
		if readErr != nil {
			t.Fatalf("read %s: %v", name, readErr)
		}
		if got, convErr := value.Int64(); convErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("Property Let handler state leaked into caller")
	}
}
