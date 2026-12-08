package interpreter

import (
    "strings"
    "testing"

    "github.com/jilieryuyi/go-vba/internal/runtime"
    "github.com/jilieryuyi/go-vba/internal/semantic"
)

type hostArrayMemberFixture struct {
    values runtime.Variant
    reads int
    writes int
}

func (h *hostArrayMemberFixture) ReadMember(name string) (runtime.Variant, error) {
    if !strings.EqualFold(name, "Values") { return runtime.Variant{}, ErrUnsupportedMember }
    h.reads++
    return h.values.Clone(), nil
}

func (h *hostArrayMemberFixture) LetMember(name string, value runtime.Variant) error {
    if !strings.EqualFold(name, "Values") { return ErrUnsupportedMember }
    h.writes++
    next := value.Clone()
    if err := runtime.CloseOwnedObjectReferences(h.values); err != nil {
        _ = runtime.CloseOwnedObjectReferences(next)
        return err
    }
    h.values = next
    return nil
}

func TestArrayTransactionsRejectRepeatedHostMemberStorage(t *testing.T) {
    for _, statement := range []string{
        "ReDim obj.Values(0 To 2), obj.Values(0 To 3)",
        "Erase obj.Values, obj.Values",
    } {
        t.Run(statement, func(t *testing.T) {
            initial, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
            if err != nil { t.Fatal(err) }
            if err := initial.SetArrayAt([]int64{0}, runtime.Long(91)); err != nil { t.Fatal(err) }
            host := &hostArrayMemberFixture{values: initial}
            ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
            if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
            if err := ctx.Execute(parseStatementsForContext(statement)); err == nil {
                t.Fatal("repeated Host member storage target must be rejected")
            }
            if host.writes != 0 { t.Fatalf("Host writes = %d, want 0", host.writes) }
            bounds, err := host.values.ArrayBounds()
            if err != nil { t.Fatal(err) }
            if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
                t.Fatalf("Host array bounds changed after rejected transaction: %#v", bounds)
            }
            value, err := host.values.ArrayAt([]int64{0})
            if err != nil { t.Fatal(err) }
            if got, _ := value.Int64(); got != 91 { t.Fatalf("Host array element = %v, want 91", value) }
            if err := runtime.CloseOwnedObjectReferences(value); err != nil { t.Fatal(err) }
            if err := ctx.Close(); err != nil { t.Fatal(err) }
            if err := runtime.CloseOwnedObjectReferences(host.values); err != nil { t.Fatal(err) }
        })
    }
}
