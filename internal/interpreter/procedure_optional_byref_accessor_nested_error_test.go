package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Optional ByRef defaults must remain accessor-local when a nested procedure
// mutates the argument and raises. Explicit caller variables must retain their
// alias and expose the mutation even though the caller handles the error.
func TestOptionalByRefAccessorNestedMutationBeforeErrorRespectsStorageBoundary(t *testing.T) {
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	tests := []struct {
		name       string
		kind       ast.ProcedureKind
		property   string
		callOmit   string
		callSupplied string
		parameters []*ast.Parameter
	}{
		{
			name: "Property Get", kind: ast.PropertyGetProcedure, property: "Value",
			callOmit: "observed = item.Value", callSupplied: "observed = item.Value(callerValue)",
			parameters: []*ast.Parameter{{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef}},
		},
		{
			name: "Property Let", kind: ast.PropertyLetProcedure, property: "Value",
			callOmit: "item.Value = 1", callSupplied: "item.Value(callerValue) = 1",
			parameters: []*ast.Parameter{
				{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
				{Name: "newValue", Type: longType, Passing: ast.ByVal},
			},
		},
		{
			name: "Property Set", kind: ast.PropertySetProcedure, property: "Child",
			callOmit: "Set item.Child = child", callSupplied: "Set item.Child(index:=callerValue) = child",
			parameters: []*ast.Parameter{
				{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
				{Name: "newValue", Type: objectType, Passing: ast.ByVal},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			var returnType *ast.TypeReference
			if tt.kind == ast.PropertyGetProcedure { returnType = variantType }
			module := &ast.Module{
				Name: "OptionalByRefAccessorNestedError",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "captured", Type: variantType}}},
					&ast.ProcedureDeclaration{
						Kind: ast.SubProcedure, Name: "MutateForwardedThenRaise",
						Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
						Body: parseStatementsForContext("target = target + 1\ncaptured = target\nErr.Raise 721, \"nested.optional.byref.accessor\", \"nested mutation then failure\""),
					},
					&ast.ProcedureDeclaration{
						Kind: tt.kind, Name: tt.property, Parameters: tt.parameters,
						ReturnType: returnType,
						Body: parseStatementsForContext("MutateForwardedThenRaise index\n" + func() string {
							if tt.kind == ast.PropertyGetProcedure { return tt.property + " = captured" }
							return ""
						}()),
					},
					&ast.ProcedureDeclaration{
						Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: variantType,
						Body: parseStatementsForContext("Captured = captured"),
					},
				},
			}
			if err := ctx.RegisterClassModule(module); err != nil { t.Fatalf("register class: %v", err) }
			instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefAccessorNestedError"))
			if err != nil { t.Fatal(err) }
			if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
			if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil { t.Fatal(err) }
			for _, name := range []string{"observed", "omittedCaptured", "callerAfterOmitted", "suppliedCaptured"} {
				if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil { t.Fatal(err) }
			}
			if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil { t.Fatal(err) }

			source := "On Error Resume Next\n" + tt.callOmit + "\nomittedCaptured = item.Captured\ncallerAfterOmitted = callerValue\n" +
				tt.callSupplied + "\nsuppliedCaptured = item.Captured"
			if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
				t.Fatalf("caller Resume Next should handle both accessor errors: %v", err)
			}

			assertLong := func(name string, want int64) {
				t.Helper()
				value, readErr := ctx.Evaluate(parseExpressionForContext(name))
				if readErr != nil { t.Fatalf("read %s: %v", name, readErr) }
				if got, convErr := value.Int64(); convErr != nil || got != want {
					t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
				}
			}
			assertLong("omittedCaptured", 11)
			assertLong("callerAfterOmitted", 30)
			assertLong("suppliedCaptured", 31)
			assertLong("callerValue", 31)
			assertErrMetadata(t, ctx, 721, "nested mutation then failure", "nested.optional.byref.accessor")
			assertProcedureFrameRestored(t, ctx)
		})
	}
}


// An intermediate procedure's own handler must receive a nested failure
// without losing the forwarded Optional ByRef storage identity.
func TestOptionalByRefNestedMutationUsesIntermediateErrorHandler(t *testing.T) {
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "OptionalByRefIntermediateHandler",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "captured", Type: variantType},
				{Name: "handledNumber", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "afterCall", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "MutateForwardedThenRaise",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = target + 1\ncaptured = target\nErr.Raise 722, \"nested.optional.byref.intermediate\", \"intermediate handler test\""),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ForwardOptionalByRef",
				Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef}},
				Body: parseStatementsForContext("On Error GoTo Handler\nMutateForwardedThenRaise value\nafterCall = afterCall + 1\nExit Sub\nHandler:\nhandledNumber = Err.Number\nResume Next"),
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("ForwardOptionalByRef\nForwardOptionalByRef callerValue")); err != nil {
		t.Fatalf("intermediate handlers should consume both nested errors: %v", err)
	}
	assertLong := func(name string, want int64) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil { t.Fatalf("read %s: %v", name, err) }
		if got, convErr := value.Int64(); convErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
		}
	}
	assertLong("captured", 31)
	assertLong("callerValue", 31)
	assertLong("handledNumber", 722)
	assertLong("afterCall", 2)
	assertProcedureFrameRestored(t, ctx)
}
