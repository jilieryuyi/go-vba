package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Property Get and Property Set must keep their own On Error handler while a
// nested call mutates a forwarded Optional Variant ByRef argument and fails.
func TestPropertyGetAndSetOptionalByRefAccessorOwnHandler(t *testing.T) {
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	tests := []struct {
		name         string
		kind         ast.ProcedureKind
		property     string
		returnType   *ast.TypeReference
		parameters   []*ast.Parameter
		omittedCall  string
		suppliedCall string
		body         string
	}{
		{
			name: "Property Get", kind: ast.PropertyGetProcedure, property: "Value",
			returnType:   variantType,
			parameters:   []*ast.Parameter{{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef}},
			omittedCall:  "observed = item.Value",
			suppliedCall: "observed = item.Value(callerValue)",
			body:         "On Error GoTo Handler\nMutateThenRaise index\nValue = mCaptured\nExit Property\nHandler:\nmHandledNumber = Err.Number\nResume Next",
		},
		{
			name: "Property Set", kind: ast.PropertySetProcedure, property: "Child",
			parameters: []*ast.Parameter{
				{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
				{Name: "newValue", Type: objectType, Passing: ast.ByVal},
			},
			omittedCall:  "Set item.Child = child",
			suppliedCall: "Set item.Child(index:=callerValue) = child",
			body:         "On Error GoTo Handler\nMutateThenRaise index\nExit Property\nHandler:\nmHandledNumber = Err.Number\nResume Next",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			longType := &ast.TypeReference{Name: "Long"}
			module := &ast.Module{
				Name: "OptionalByRefAccessorOwnHandler",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
						{Name: "mCaptured", Type: variantType},
						{Name: "mHandledNumber", Type: longType},
					}},
					&ast.ProcedureDeclaration{
						Kind: ast.SubProcedure, Name: "MutateThenRaise",
						Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
						Body:       parseStatementsForContext("target = target + 1\nmCaptured = target\nErr.Raise 723, \"property.accessor.nested\", \"nested mutation failed\""),
					},
					&ast.ProcedureDeclaration{
						Kind: tt.kind, Name: tt.property, ReturnType: tt.returnType,
						Parameters: tt.parameters, Body: parseStatementsForContext(tt.body),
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
			instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefAccessorOwnHandler"))
			if err != nil {
				t.Fatalf("create class: %v", err)
			}
			if err := ctx.DeclareVariable("item", instance); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			for name, value := range map[string]runtime.Variant{
				"omittedCaptured":    runtime.Long(0),
				"callerAfterOmitted": runtime.Long(0),
				"suppliedCaptured":   runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatal(err)
				}
			}

			program := parseStatementsForContext(
				tt.omittedCall + "\n" +
					"omittedCaptured = item.Captured\n" +
					"callerAfterOmitted = callerValue\n" +
					tt.suppliedCall + "\n" +
					"suppliedCaptured = item.Captured",
			)
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("accessor handler should consume nested errors: %v", err)
			}

			for name, want := range map[string]int64{
				"omittedCaptured":    11,
				"callerAfterOmitted": 30,
				"suppliedCaptured":   31,
				"callerValue":        31,
				"item.HandledNumber": 723,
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
				t.Fatal("accessor handler state leaked into caller")
			}
		})
	}
}
