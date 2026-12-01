package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestUDTFieldExpressionReadAndAssignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(4),
		"Name":  runtime.String("before"),
	})
	if err := ctx.DeclareVariable("record", record); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("record.Count = 9: record.Name = \"after\"")); err != nil {
		t.Fatalf("assign UDT fields: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("record.count + 1"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != 10 {
		t.Fatalf("record.Count + 1 = %d, want 10", n)
	}
	name, err := ctx.Evaluate(parseExpressionForContext("record.NAME"))
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := name.Text(); text != "after" {
		t.Fatalf("record.Name = %q, want after", text)
	}
}

func TestNestedUDTFieldAssignmentWritesBackThroughParents(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	customer := runtime.UserDefinedValue("Customer", map[string]runtime.Variant{
		"Name": runtime.String("old"),
	})
	order := runtime.UserDefinedValue("Order", map[string]runtime.Variant{
		"Customer": customer,
	})
	if err := ctx.DeclareVariable("order", order); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("order.Customer.Name = \"new\"")); err != nil {
		t.Fatalf("nested assignment: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("order.customer.name"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Text(); value != "new" {
		t.Fatalf("nested field = %q, want new", value)
	}
}

func TestUDTFieldAssignmentRejectsSetAndUnknownField(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value := runtime.UserDefinedValue("Record", map[string]runtime.Variant{"Count": runtime.Long(1)})
	if err := ctx.DeclareVariable("record", value); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set record.Count = Nothing")); err == nil {
		t.Fatal("expected Set assignment to UDT value field to fail")
	}
	if err := ctx.Execute(parseStatementsForContext("record.Missing = 2")); err == nil {
		t.Fatal("expected unknown UDT field assignment to fail")
	}
}
