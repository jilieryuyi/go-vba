package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestBuiltInDictionaryAndObjectFactoryRegistry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value, err := ctx.Resolve("__new_class__:Scripting.Dictionary")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("dict", value); err != nil {
		t.Fatal(err)
	}
	for _, expression := range []string{
		"dict.Add(\"name\", \"Ada\")",
		"dict.Add(\"language\", \"Go\")",
	} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
	}
	exists, err := ctx.Evaluate(parseExpressionForContext("dict.Exists(\"name\")"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := exists.Bool(); !got {
		t.Fatal("Exists(name) = False, want True")
	}
	item, err := ctx.Evaluate(parseExpressionForContext("dict(\"name\")"))
	if err != nil {
		t.Fatalf("default Item: %v", err)
	}
	if got, _ := item.Text(); got != "Ada" {
		t.Fatalf("dict(name) = %q", got)
	}
	if err := ctx.Execute(parseStatementsForContext("dict(\"name\") = \"Grace\"")); err != nil {
		t.Fatal(err)
	}
	updated, err := ctx.Evaluate(parseExpressionForContext("dict.Item(\"name\")"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := updated.Text(); got != "Grace" {
		t.Fatalf("Item(name) = %q", got)
	}
	count, err := ctx.Evaluate(parseExpressionForContext("dict.Count"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := count.Int64(); got != 2 {
		t.Fatalf("Count = %d, want 2", got)
	}

	if err := ctx.RegisterObjectFactory("Host.Dictionary", func() (runtime.Object, error) {
		return runtime.NewDictionary(), nil
	}); err != nil {
		t.Fatal(err)
	}
	hostValue, err := ctx.Resolve("__new_class__:Host.Dictionary")
	if err != nil {
		t.Fatal(err)
	}
	if hostValue.Kind() != runtime.ObjectKind {
		t.Fatalf("factory result kind = %v", hostValue.Kind())
	}
	if err := ctx.RegisterObjectFactory("host.dictionary", func() (runtime.Object, error) {
		return runtime.NewDictionary(), nil
	}); err == nil {
		t.Fatal("duplicate case-insensitive factory registration should fail")
	}
}

func TestBuiltInDictionaryKeyPropertyRenamesKey(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value, err := ctx.Resolve("__new_class__:Scripting.Dictionary")
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("dict", value); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext(`
dict.Add "old", "retained"
dict.Key("old") = "new"
`)); err != nil {
		t.Fatalf("Key property assignment: %v", err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext(`dict("new")`))
	if err != nil { t.Fatal(err) }
	if got, _ := result.Text(); got != "retained" {
		t.Fatalf("dict(new) = %q, want retained", got)
	}
	exists, err := ctx.Evaluate(parseExpressionForContext(`dict.Exists("old")`))
	if err != nil { t.Fatal(err) }
	if got, _ := exists.Bool(); got { t.Fatal("old key still exists after rename") }
}
