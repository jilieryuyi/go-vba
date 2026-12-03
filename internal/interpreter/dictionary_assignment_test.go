package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestDictionaryDefaultMemberLetAssignmentEndToEnd(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	dictionary := runtime.NewDictionary()
	if err := ctx.DeclareVariable("dict", runtime.ObjectValue(dictionary)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("dict(\"answer\") = 42")); err != nil {
		t.Fatalf("Let dictionary default member: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("dict(\"answer\")"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 42 {
		t.Fatalf("dict(answer) = %v (%v), want 42", value, err)
	}

	if dictionary.Count() != 1 {
		t.Fatalf("Dictionary.Count = %d, want 1", dictionary.Count())
	}
}

func TestDictionaryDefaultMemberSetAssignmentPreservesObjectAndNothing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	dictionary := runtime.NewDictionary()
	child := &testHostObject{}
	if err := ctx.DeclareVariable("dict", runtime.ObjectValue(dictionary)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(child)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set dict(\"child\") = child")); err != nil {
		t.Fatalf("Set dictionary default member: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("dict(\"child\")"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	if got != child {
		t.Fatalf("dictionary object identity = %p, want %p", got, child)
	}

	if err := ctx.Execute(parseStatementsForContext("Set dict(\"nothing\") = Nothing")); err != nil {
		t.Fatalf("Set dictionary default member to Nothing: %v", err)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("dict(\"nothing\")"))
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != runtime.NothingKind {
		t.Fatalf("dictionary Nothing value kind = %s, want Nothing", value.Kind())
	}
	if dictionary.Count() != 2 {
		t.Fatalf("Dictionary.Count = %d, want 2", dictionary.Count())
	}
}
