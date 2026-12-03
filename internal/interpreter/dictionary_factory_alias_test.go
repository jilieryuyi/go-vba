package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestBuiltInDictionaryAliasesUseConfiguredHostComparer(t *testing.T) {
	for _, activationName := range []string{"Dictionary", "Scripting.Dictionary"} {
		t.Run(activationName, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.SetDictionaryKeyComparer(interpreterDictionaryHostComparer{}); err != nil {
				t.Fatal(err)
			}
			value, err := ctx.Resolve("__new_class__:" + activationName)
			if err != nil {
				t.Fatal(err)
			}
			if value.Kind() != runtime.ObjectKind {
				t.Fatalf("%s factory returned %v, want Object", activationName, value.Kind())
			}
			if err := ctx.DeclareVariable("dict", value); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext("dict.CompareMode = 1033\ndict.Add \"alias\", 29")); err != nil {
				t.Fatalf("%s configured host comparer: %v", activationName, err)
			}
			result, err := ctx.Evaluate(parseExpressionForContext("dict(\"ALIAS\")"))
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := result.Int64(); got != 29 {
				t.Fatalf("%s Item = %d, want 29", activationName, got)
			}
		})
	}
}
