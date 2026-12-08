package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassMethodStaticLocalsAreIsolatedPerInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "InstanceStaticCounter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.FunctionProcedure,
				Name: "NextValue",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext(
					"Static count As Long\n" +
						"count = count + 1\n" +
						"NextValue = count",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim first As InstanceStaticCounter\n" +
			"Dim second As InstanceStaticCounter\n" +
			"Set first = New InstanceStaticCounter\n" +
			"Set second = New InstanceStaticCounter",
	)); err != nil {
		t.Fatalf("create instances: %v", err)
	}

	for _, scenario := range []struct {
		expression string
		want int64
	}{
		{"first.NextValue()", 1},
		{"first.NextValue()", 2},
		{"second.NextValue()", 1},
		{"first.NextValue()", 3},
		{"second.NextValue()", 2},
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(scenario.expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", scenario.expression, err)
		}
		if value, convErr := got.Int64(); convErr != nil || value != scenario.want {
			t.Fatalf("%s = %v, %v; want %d",
				scenario.expression, got, convErr, scenario.want)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
