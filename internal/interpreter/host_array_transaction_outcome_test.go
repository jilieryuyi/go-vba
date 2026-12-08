package interpreter

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type outcomeHostArrayProperties struct {
	values map[string]runtime.Variant
	writes map[string]int
	events []string
}

func (h *outcomeHostArrayProperties) ReadMember(name string) (runtime.Variant, error) {
	value, ok := h.values[strings.ToLower(name)]
	if !ok {
		return runtime.Variant{}, fmt.Errorf("unknown property %s", name)
	}
	return value.Clone(), nil
}

func (h *outcomeHostArrayProperties) LetMemberWithOutcome(name string, value runtime.Variant) (bool, error) {
	key := strings.ToLower(name)
	h.writes[key]++
	h.events = append(h.events, fmt.Sprintf("%s#%d", key, h.writes[key]))
	next := value.Clone()
	if err := runtime.CloseOwnedObjectReferences(h.values[key]); err != nil {
		_ = runtime.CloseOwnedObjectReferences(next)
		return false, err
	}
	h.values[key] = next
	if key == "b" && h.writes[key] == 1 {
		return true, errors.New("Host setter reported failure after publishing B")
	}
	return true, nil
}

func newOutcomeHostArrayProperties(t *testing.T) *outcomeHostArrayProperties {
	t.Helper()
	values := make(map[string]runtime.Variant, 2)
	for _, name := range []string{"a", "b"} {
		value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{0}, runtime.Long(23)); err != nil {
			t.Fatal(err)
		}
		values[name] = value
	}
	return &outcomeHostArrayProperties{values: values, writes: make(map[string]int)}
}

func TestMultiTargetHostArrayTransactionsCompensateCommittedErrorOutcome(t *testing.T) {
	for _, statement := range []string{
		"ReDim obj.A(0 To 2), obj.B(0 To 2)",
		"Erase obj.A, obj.B",
	} {
		t.Run(statement, func(t *testing.T) {
			host := newOutcomeHostArrayProperties(t)
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext(statement))
			if err == nil || !strings.Contains(err.Error(), "after publishing B") {
				t.Fatalf("execution error = %v, want post-publication Host error", err)
			}
			if got, want := strings.Join(host.events, ","), "a#1,b#1,b#2,a#2"; got != want {
				t.Fatalf("Host write/compensation order = %q, want %q", got, want)
			}
			assertHostArrayPropertyRestored(t, host.values["a"], "a")
			assertHostArrayPropertyRestored(t, host.values["b"], "b")
			if err := ctx.Close(); err != nil {
				t.Fatal(err)
			}
			for _, value := range host.values {
				if err := runtime.CloseOwnedObjectReferences(value); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
