package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A nested UDT field reached through an array element must retain its caller
// storage identity for duplicate ByRef arguments, while a ByVal field argument
// is an isolated scalar snapshot.
func TestUDTArrayElementNestedFieldMixedByRefAndByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leaf := runtime.UserDefinedValue("ArrayLeaf", map[string]runtime.Variant{
		"Value": runtime.Long(3),
	})
	record := runtime.UserDefinedValue("ArrayRecord", map[string]runtime.Variant{
		"Payload": leaf,
	})
	if err := ctx.DeclareVariable("records", runtime.Array([]runtime.Variant{record})); err != nil {
		t.Fatalf("declare records: %v", err)
	}
	if err := ctx.DeclareVariable("observedSnapshot", runtime.Long(0)); err != nil {
		t.Fatalf("declare observedSnapshot: %v", err)
	}

	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "UDTArrayElementNestedFieldMixedPassing",
		Declarations: []ast.Declaration{
			procedure("MutateArrayFieldAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
				{Name: "snapshot", Type: longType, Passing: ast.ByVal},
			}, nil, "first = first + 1\nsnapshot = snapshot + 100\nobservedSnapshot = snapshot\nsecond = first + second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute([]ast.Statement{
		&ast.ExpressionStatement{Expression: parseExpressionForContext(
			"MutateArrayFieldAliases records(0).Payload.Value, records(0).Payload.Value, records(0).Payload.Value",
		)},
	}); err != nil {
		t.Fatalf("invoke mixed arguments from UDT array element: %v", err)
	}

	values, err := ctx.Variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	arrayRecord, err := values.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	arrayPayload, err := arrayRecord.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	arrayValue, err := arrayPayload.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := arrayValue.Int64(); valueErr != nil || got != 8 {
		t.Fatalf("records(0).Payload.Value = %v, %v; want 8 after duplicate ByRef writes", arrayValue, valueErr)
	}

	observed, err := ctx.Variables.Get("observedSnapshot")
	if err != nil {
		t.Fatal(err)
	}
	if got, observedErr := observed.Int64(); observedErr != nil || got != 103 {
		t.Fatalf("observedSnapshot = %v, %v; want isolated ByVal value 103", observed, observedErr)
	}
}
