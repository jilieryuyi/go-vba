package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type udtByValHostCounter struct {
	calls int
}

func (c *udtByValHostCounter) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Increment") {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	if len(arguments) != 0 {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	c.calls++
	return runtime.Long(int64(c.calls)), nil
}

func TestByValVariantUDTClonesValuesButPreservesHostObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	counter := &udtByValHostCounter{}
	payload := runtime.UserDefinedValue("Payload", map[string]runtime.Variant{
		"Count": runtime.Long(3),
		"Ref":   runtime.ObjectValue(counter),
	})
	if err := ctx.DeclareVariable("payload", payload); err != nil {
		t.Fatal(err)
	}

	module := &ast.Module{
		Name: "UDTByValObjectIdentity",
		Declarations: []ast.Declaration{
			procedure("TouchPayload", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "item", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				}}, nil, "item.Count = item.Count + 1: item.Ref.Increment"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute([]ast.Statement{
		&ast.ExpressionStatement{Expression: parseExpressionForContext("TouchPayload(payload)")},
	}); err != nil {
		t.Fatalf("call ByVal Variant with UDT payload: %v", err)
	}

	got, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 3 {
		t.Fatalf("caller payload.Count = %d, want 3 (ByVal value copy)", n)
	}
	ref, err := got.Field("Ref")
	if err != nil {
		t.Fatal(err)
	}
	object, err := ref.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != counter {
		t.Fatal("caller UDT field no longer references the original host object")
	}
	if counter.calls != 1 {
		t.Fatalf("host object Increment calls = %d, want 1 (reference identity preserved)", counter.calls)
	}
}
