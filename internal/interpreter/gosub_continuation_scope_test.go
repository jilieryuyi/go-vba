package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A suspended GoSub return stack belongs only to the continuation execution
// that receives it explicitly. An unrelated nested Execute must not inherit it.
func TestUnrelatedExecuteCannotConsumeSuspendedGoSubFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("tail", runtime.Long(0)); err != nil {
		t.Fatalf("declare tail: %v", err)
	}

	suspended := []goSubReturnFrame{{
		statements: parseStatementsForContext("tail = tail + 1"),
		labels:     map[string]int{},
		pc:         0,
	}}

	if err := ctx.Execute(parseStatementsForContext("Return")); !errors.Is(err, runtime.ErrReturnWithoutGoSub) {
		t.Fatalf("unrelated Execute Return error = %v, want ErrReturnWithoutGoSub", err)
	}

	if err := ctx.executeWithGoSubFrames(parseStatementsForContext("Return"), &goSubFrameCursor{frames: suspended}); err != nil {
		t.Fatalf("explicit continuation Return: %v", err)
	}
	value, err := ctx.Resolve("tail")
	if err != nil {
		t.Fatalf("resolve tail: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("tail = %v, %v; want 1", value, valueErr)
	}
}
