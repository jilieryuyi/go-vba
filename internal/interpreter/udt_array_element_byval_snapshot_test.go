package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Passing a complete UDT array element ByVal must isolate nested value-field
// writes from the array element stored by the caller.
func TestByValUDTArrayElementNestedMutationDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leaf := runtime.UserDefinedValue("ArraySnapshotLeaf", map[string]runtime.Variant{
		"Value": runtime.Long(11),
	})
	record := runtime.UserDefinedValue("ArraySnapshotRecord", map[string]runtime.Variant{
		"Payload": leaf,
	})
	if err := ctx.DeclareVariable("records", runtime.Array([]runtime.Variant{record})); err != nil {
		t.Fatalf("declare records: %v", err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatalf("declare observed: %v", err)
	}

	module := &ast.Module{
		Name: "ByValUDTArrayElementNestedMutation",
		Declarations: []ast.Declaration{
			procedure("MutateArrayRecordSnapshot", ast.SubProcedure, []*ast.Parameter{
				{Name: "record", Passing: ast.ByVal},
			}, nil, "record.Payload.Value = record.Payload.Value + 100\nobserved = record.Payload.Value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute([]ast.Statement{
		&ast.ExpressionStatement{Expression: parseExpressionForContext("MutateArrayRecordSnapshot records(0)")},
	}); err != nil {
		t.Fatalf("invoke ByVal UDT array-element mutator: %v", err)
	}

	values, err := ctx.Variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	callerRecord, err := values.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	callerPayload, err := callerRecord.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	callerValue, err := callerPayload.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := callerValue.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("records(0).Payload.Value = %v, %v; want caller value 11 unchanged", callerValue, valueErr)
	}

	observed, err := ctx.Variables.Get("observed")
	if err != nil {
		t.Fatal(err)
	}
	if got, observedErr := observed.Int64(); observedErr != nil || got != 111 {
		t.Fatalf("observed = %v, %v; want callee-local snapshot value 111", observed, observedErr)
	}
}
