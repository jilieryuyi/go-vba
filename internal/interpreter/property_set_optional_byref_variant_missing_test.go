package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Property Set must preserve an omitted Optional Variant ByRef index as
// Missing, while explicit Empty and Nothing remain supplied values.
func TestPropertySetOptionalByRefVariantPreservesMissingState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalByRefVariantPropertySetMissing",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "omitted", Type: booleanType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "WasOmitted",
				ReturnType: booleanType,
				Body: parseStatementsForContext("WasOmitted = omitted"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("omitted = IsMissing(index)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional ByRef Variant Property Set: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantPropertySetMissing"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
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
		{name: "omitted", stmt: "Set item.Child = sourceObject", want: true},
		{name: "named omitted placeholder", stmt: "Set item.Child(index:=) = sourceObject", want: true},
		{name: "explicit Empty", stmt: "Set item.Child(index:=emptyValue) = sourceObject", want: false},
		{name: "explicit Nothing", stmt: "Set item.Child(index:=nothingValue) = sourceObject", want: false},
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
