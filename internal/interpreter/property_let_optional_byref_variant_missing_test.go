package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Property Let must preserve the Missing sentinel for an omitted Optional
// Variant ByRef index. Explicit Empty and Nothing are supplied values, not
// omission, and must therefore make IsMissing return False.
func TestPropertyLetOptionalByRefVariantPreservesMissingState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefVariantPropertyLetMissing",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "omitted", Type: booleanType,
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "WasOmitted",
				ReturnType: booleanType,
				Body: parseStatementsForContext("WasOmitted = omitted"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("omitted = IsMissing(index)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional ByRef Variant Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantPropertyLetMissing"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("emptyValue", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("nothingValue", runtime.Nothing()); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		stmt string
		want bool
	}{
		{name: "omitted", stmt: "item.Value = 1", want: true},
		{name: "named omitted placeholder", stmt: "item.Value(index:=) = 1", want: true},
		{name: "explicit Empty", stmt: "item.Value(index:=emptyValue) = 1", want: false},
		{name: "explicit Nothing", stmt: "item.Value(index:=nothingValue) = 1", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ctx.Execute(parseStatementsForContext(tc.stmt)); err != nil {
				t.Fatalf("%s: %v", tc.stmt, err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("item.WasOmitted"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := value.Bool()
			if err != nil || got != tc.want {
				t.Fatalf("WasOmitted = %v (%v), want %v", got, err, tc.want)
			}
		})
	}
}
