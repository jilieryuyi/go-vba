package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestInsertContinuationBlockPreservesStatementOrderAndLabels(t *testing.T) {
	first := &ast.BlockStatement{}
	second := &ast.BlockStatement{}
	tail := []ast.Statement{&ast.BlockStatement{}, &ast.BlockStatement{}}
	statements := []ast.Statement{first, second}
	labels := map[string]int{
		"before": 0,
		"target": 1,
	}

	got := insertContinuationBlock(statements, labels, 1, tail)
	if len(got) != 3 {
		t.Fatalf("statement count = %d, want 3", len(got))
	}
	if got[0] != first || got[2] != second {
		t.Fatal("insertion changed the relative order of existing statements")
	}
	block, ok := got[1].(*ast.BlockStatement)
	if !ok {
		t.Fatalf("inserted statement type = %T, want *ast.BlockStatement", got[1])
	}
	if len(block.Statements) != len(tail) {
		t.Fatalf("continuation length = %d, want %d", len(block.Statements), len(tail))
	}
	if block.Statements[0] != tail[0] || block.Statements[1] != tail[1] {
		t.Fatal("continuation statement order was not preserved")
	}
	if labels["before"] != 0 || labels["target"] != 2 {
		t.Fatalf("labels after insertion = %#v, want before=0 target=2", labels)
	}
}

func TestInsertContinuationBlockDoesNotMutateInputOnEmptyOrInvalidInsertion(t *testing.T) {
	statement := &ast.BlockStatement{}
	statements := []ast.Statement{statement}
	labels := map[string]int{"target": 0}

	if got := insertContinuationBlock(statements, labels, 0, nil); len(got) != 1 || got[0] != statement {
		t.Fatal("empty continuation changed the statement stream")
	}
	if got := insertContinuationBlock(statements, labels, 2, []ast.Statement{&ast.BlockStatement{}}); len(got) != 1 || got[0] != statement {
		t.Fatal("out-of-range insertion changed the statement stream")
	}
	if labels["target"] != 0 {
		t.Fatalf("invalid insertion changed labels: %#v", labels)
	}
}
