package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// An Optional Variant without a default starts as Missing, but it still owns
// local storage when omitted. Forwarding it ByRef must preserve that storage
// identity without accidentally creating an alias to any caller variable.
func TestOptionalVariantMissingStorageSurvivesNestedByRefForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	module := &ast.Module{
		Name: "OptionalMissingByRefForwarding",
		Declarations: []ast.Declaration{
			procedure("ReplaceForwardedValue", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Type: variantType, Passing: ast.ByRef},
			}, nil, "target = 42"),
			procedure("ForwardOptionalMissing", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: variantType, Passing: ast.ByRef, Optional: true},
			}, nil,
				"missingBefore = IsMissing(value)\n"+
					"ReplaceForwardedValue value\n"+
					"missingAfter = IsMissing(value)\n"+
					"forwardedValue = value"),
			procedure("ObserveOptionalMissing", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "value", Type: variantType, Passing: ast.ByRef, Optional: true},
			}, booleanType, "ObserveOptionalMissing = IsMissing(value)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("missingBefore", runtime.Boolean(false)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("missingAfter", runtime.Boolean(false)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("forwardedValue", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"ForwardOptionalMissing",
	)); err != nil {
		t.Fatalf("execute nested Optional ByRef calls: %v", err)
	}

	for name, want := range map[string]bool{"missingBefore": true, "missingAfter": false} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, boolErr := value.Bool(); boolErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %v", name, got, boolErr, want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardOptionalMissing value:=")); err != nil {
		t.Fatalf("execute named-omitted Optional ByRef call: %v", err)
	}
	for name, want := range map[string]bool{"missingBefore": true, "missingAfter": false} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s after named omission: %v", name, err)
		}
		if got, boolErr := value.Bool(); boolErr != nil || got != want {
			t.Errorf("%s after named omission = %v (%v), want %v", name, got, boolErr, want)
		}
	}
	forwarded, err := ctx.Evaluate(parseExpressionForContext("forwardedValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := forwarded.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("forwardedValue = %v (%v), want 42 after nested ByRef mutation", forwarded, valueErr)
	}
	callerValue, err := ctx.Evaluate(parseExpressionForContext("callerValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := callerValue.Int64(); valueErr != nil || got != 30 {
		t.Fatalf("callerValue = %v (%v), want 30 after omitted Optional forwarding", callerValue, valueErr)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardOptionalMissing callerValue")); err != nil {
		t.Fatalf("forward explicitly supplied ByRef variable: %v", err)
	}
	callerValue, err = ctx.Evaluate(parseExpressionForContext("callerValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := callerValue.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("callerValue = %v (%v), want 42 after explicitly supplied ByRef forwarding", callerValue, valueErr)
	}

	omitted, err := ctx.Evaluate(parseExpressionForContext("ObserveOptionalMissing()"))
	if err != nil {
		t.Fatalf("observe omitted Optional Variant: %v", err)
	}
	if got, boolErr := omitted.Bool(); boolErr != nil || !got {
		t.Fatalf("omitted Optional Variant IsMissing = %v (%v), want true", got, boolErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}
