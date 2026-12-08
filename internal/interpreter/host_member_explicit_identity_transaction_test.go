package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// identifiedSliceHost deliberately contains a slice, so its dynamic Go value
// is not comparable. The explicit identity contract lets the interpreter
// recognize repeated references to the same Host storage location.
type identifiedSliceHost struct {
	backing []byte
	values  runtime.Variant
	writes  int
}

func (*identifiedSliceHost) HostObjectIdentity() string { return "identified-slice-host:test-1" }

func (h *identifiedSliceHost) ReadMember(name string) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Values") {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	return h.values.Clone(), nil
}

func (h *identifiedSliceHost) LetMember(name string, value runtime.Variant) error {
	if !strings.EqualFold(name, "Values") {
		return ErrUnsupportedMember
	}
	next := value.Clone()
	if err := runtime.CloseOwnedObjectReferences(h.values); err != nil {
		_ = runtime.CloseOwnedObjectReferences(next)
		return err
	}
	h.values = next
	h.writes++
	return nil
}

func TestArrayTransactionRejectsRepeatedExplicitlyIdentifiedNonComparableHostMember(t *testing.T) {
	for _, statement := range []string{
		"ReDim obj.Values(0 To 2), obj.Values(0 To 3)",
		"Erase obj.Values, obj.Values",
	} {
		t.Run(statement, func(t *testing.T) {
			initial, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
			if err != nil {
				t.Fatal(err)
			}
			if err := initial.SetArrayAt([]int64{0}, runtime.Long(93)); err != nil {
				t.Fatal(err)
			}
			host := &identifiedSliceHost{backing: []byte{1, 2, 3}, values: initial}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(statement)); err == nil {
				t.Fatal("repeated explicitly identified Host storage must be rejected")
			}
			if host.writes != 0 {
				t.Fatalf("Host writes = %d, want 0", host.writes)
			}
			bounds, err := host.values.ArrayBounds()
			if err != nil {
				t.Fatal(err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
				t.Fatalf("Host array bounds changed after rejected transaction: %#v", bounds)
			}
			value, err := host.values.ArrayAt([]int64{0})
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != 93 {
				t.Fatalf("Host array element = %v, want 93", value)
			}
			if err := runtime.CloseOwnedObjectReferences(value); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Close(); err != nil {
				t.Fatal(err)
			}
			if err := runtime.CloseOwnedObjectReferences(host.values); err != nil {
				t.Fatal(err)
			}
		})
	}
}


type identifiedIndexedSliceHost struct {
	backing []byte
	values  runtime.Variant
	writes  int
}

func (*identifiedIndexedSliceHost) HostObjectIdentity() string {
	return "identified-indexed-slice-host:test-1"
}

func (h *identifiedIndexedSliceHost) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Item") || len(arguments) != 1 {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	index, err := arguments[0].Int64()
	if err != nil || index != 0 {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	return h.values.Clone(), nil
}

func (h *identifiedIndexedSliceHost) LetMemberWithArguments(name string, arguments []runtime.Variant, value runtime.Variant) error {
	if !strings.EqualFold(name, "Item") || len(arguments) != 1 {
		return ErrUnsupportedMember
	}
	index, err := arguments[0].Int64()
	if err != nil || index != 0 {
		return ErrUnsupportedMember
	}
	next := value.Clone()
	if err := runtime.CloseOwnedObjectReferences(h.values); err != nil {
		_ = runtime.CloseOwnedObjectReferences(next)
		return err
	}
	h.values = next
	h.writes++
	return nil
}

func TestArrayTransactionRejectsRepeatedExplicitlyIdentifiedNonComparableIndexedHostMember(t *testing.T) {
	for _, statement := range []string{
		"ReDim obj.Item(0)(0 To 2), obj.Item(0)(0 To 3)",
		"Erase obj.Item(0), obj.Item(0)",
	} {
		t.Run(statement, func(t *testing.T) {
			initial, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
			if err != nil {
				t.Fatal(err)
			}
			if err := initial.SetArrayAt([]int64{0}, runtime.Long(94)); err != nil {
				t.Fatal(err)
			}
			host := &identifiedIndexedSliceHost{backing: []byte{4, 5, 6}, values: initial}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(statement)); err == nil {
				t.Fatal("repeated explicitly identified indexed Host storage must be rejected")
			}
			if host.writes != 0 {
				t.Fatalf("Host indexed writes = %d, want 0", host.writes)
			}
			bounds, err := host.values.ArrayBounds()
			if err != nil {
				t.Fatal(err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
				t.Fatalf("indexed Host array bounds changed after rejected transaction: %#v", bounds)
			}
			value, err := host.values.ArrayAt([]int64{0})
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != 94 {
				t.Fatalf("indexed Host array element = %v, want 94", value)
			}
			if err := runtime.CloseOwnedObjectReferences(value); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Close(); err != nil {
				t.Fatal(err)
			}
			if err := runtime.CloseOwnedObjectReferences(host.values); err != nil {
				t.Fatal(err)
			}
		})
	}
}
