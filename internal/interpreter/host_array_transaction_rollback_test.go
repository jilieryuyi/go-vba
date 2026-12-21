package interpreter

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type failingHostArrayProperties struct {
	values map[string]runtime.Variant
	writes map[string]int
	failAt map[string]map[int]error
	events []string
}

func (h *failingHostArrayProperties) ReadMember(name string) (runtime.Variant, error) {
	value, ok := h.values[strings.ToLower(name)]
	if !ok {
		return runtime.Variant{}, fmt.Errorf("unknown array property %s", name)
	}
	return value.Clone(), nil
}

func (h *failingHostArrayProperties) LetMember(name string, value runtime.Variant) error {
	key := strings.ToLower(name)
	h.writes[key]++
	h.events = append(h.events, fmt.Sprintf("%s#%d", key, h.writes[key]))
	if failure := h.failAt[key][h.writes[key]]; failure != nil {
		return failure
	}
	next := value.Clone()
	if err := runtime.CloseOwnedObjectReferences(h.values[key]); err != nil {
		_ = runtime.CloseOwnedObjectReferences(next)
		return err
	}
	h.values[key] = next
	return nil
}

func newFailingHostArrayProperties(t *testing.T) *failingHostArrayProperties {
	t.Helper()
	values := make(map[string]runtime.Variant, 3)
	for _, name := range []string{"a", "b", "c"} {
		value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{0}, runtime.Long(17)); err != nil {
			t.Fatal(err)
		}
		values[name] = value
	}
	return &failingHostArrayProperties{
		values: values,
		writes: make(map[string]int),
		failAt: make(map[string]map[int]error),
	}
}

func TestMultiTargetHostArrayTransactionsRollbackEarlierWrites(t *testing.T) {
	for _, operation := range []string{
		"ReDim obj.A(0 To 2), obj.B(0 To 2)",
		"Erase obj.A, obj.B",
	} {
		t.Run(operation, func(t *testing.T) {
			host := newFailingHostArrayProperties(t)
			commitFailure := errors.New("second Host property write failed")
			host.failAt["b"] = map[int]error{1: commitFailure}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext(operation))
			if !errors.Is(err, commitFailure) {
				t.Fatalf("transaction error = %v, want original Host write failure", err)
			}
			if got, want := strings.Join(host.events, ","), "a#1,b#1,a#2"; got != want {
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

func TestMultiTargetHostArrayTransactionsJoinRollbackFailure(t *testing.T) {
	for _, operation := range []string{
		"ReDim obj.A(0 To 2), obj.B(0 To 2)",
		"Erase obj.A, obj.B",
	} {
		t.Run(operation, func(t *testing.T) {
			host := newFailingHostArrayProperties(t)
			commitFailure := errors.New("second Host property write failed")
			rollbackFailure := errors.New("first Host property compensation failed")
			host.failAt["b"] = map[int]error{1: commitFailure}
			host.failAt["a"] = map[int]error{2: rollbackFailure}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext(operation))
			if !errors.Is(err, commitFailure) || !errors.Is(err, rollbackFailure) {
				t.Fatalf("transaction error = %v; want both commit and rollback failures", err)
			}
			if got, want := strings.Join(host.events, ","), "a#1,b#1,a#2"; got != want {
				t.Fatalf("Host write/compensation order = %q, want %q", got, want)
			}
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

func assertHostArrayPropertyRestored(t *testing.T, value runtime.Variant, name string) {
	t.Helper()
	bounds, err := value.ArrayBounds()
	if err != nil {
		t.Fatalf("read %s bounds: %v", name, err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("%s bounds = %#v, want original 0 To 1", name, bounds)
	}
	element, err := value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read %s sentinel: %v", name, err)
	}
	defer runtime.CloseOwnedObjectReferences(element)
	if got, _ := element.Int64(); got != 17 {
		t.Fatalf("%s sentinel = %v, want 17", name, element)
	}
}

func TestMultiTargetHostArrayTransactionsAttemptEveryCompensation(t *testing.T) {
	for _, operation := range []string{
		"ReDim obj.A(0 To 2), obj.B(0 To 2), obj.C(0 To 2)",
		"Erase obj.A, obj.B, obj.C",
	} {
		t.Run(operation, func(t *testing.T) {
			host := newFailingHostArrayProperties(t)
			commitFailure := errors.New("third Host property write failed")
			rollbackA := errors.New("first Host property compensation failed")
			rollbackB := errors.New("second Host property compensation failed")
			host.failAt["c"] = map[int]error{1: commitFailure}
			host.failAt["a"] = map[int]error{2: rollbackA}
			host.failAt["b"] = map[int]error{2: rollbackB}

			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext(operation))
			if !errors.Is(err, commitFailure) || !errors.Is(err, rollbackA) || !errors.Is(err, rollbackB) {
				t.Fatalf("transaction error = %v; want commit and both compensation failures", err)
			}
			if got, want := strings.Join(host.events, ","), "a#1,b#1,c#1,b#2,a#2"; got != want {
				t.Fatalf("Host write/compensation order = %q, want %q", got, want)
			}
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
