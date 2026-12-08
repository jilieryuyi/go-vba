package interpreter

import (
    "testing"

    "github.com/jilieryuyi/go-vba/internal/runtime"
    "github.com/jilieryuyi/go-vba/internal/semantic"
    "github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestExternalBoundPropertyArgumentsIdentityCanonicalizesNamedOrder(t *testing.T) {
    bound := &semantic.BoundExternalMember{
        TypeName: "IIndexedProperties",
        Member: typelib.Member{Name: "Item", InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{
            {Name: "row", Type: "Long", Optional: true},
            {Name: "column", Type: "Long", Optional: true},
        }},
    }
    first, ok := externalBoundPropertyArgumentsIdentity(bound, []semantic.ExternalArgument{
        {Name: "row", Value: runtime.Long(4)},
        {Name: "column", Value: runtime.Long(9)},
    })
    if !ok { t.Fatal("first named argument tuple did not produce an identity") }
    reordered, ok := externalBoundPropertyArgumentsIdentity(bound, []semantic.ExternalArgument{
        {Name: "COLUMN", Value: runtime.Long(9)},
        {Name: "ROW", Value: runtime.Long(4)},
    })
    if !ok { t.Fatal("reordered named argument tuple did not produce an identity") }
    if first != reordered {
        t.Fatalf("named argument order changed property identity:\nfirst:    %s\nreordered: %s", first, reordered)
    }
}

func TestExternalBoundPropertyArgumentsIdentityCanonicalizesOptionalHoles(t *testing.T) {
    bound := &semantic.BoundExternalMember{
        TypeName: "IIndexedProperties",
        Member: typelib.Member{Name: "Item", InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{
            {Name: "row", Type: "Variant", Optional: true},
            {Name: "column", Type: "Long", Optional: true},
        }},
    }
    omitted, ok := externalBoundPropertyArgumentsIdentity(bound, nil)
    if !ok { t.Fatal("omitted Optional arguments did not produce an identity") }
    explicitHoles, ok := externalBoundPropertyArgumentsIdentity(bound, []semantic.ExternalArgument{
        {Name: "row", Missing: true},
        {Name: "column", Missing: true},
    })
    if !ok { t.Fatal("explicit Optional holes did not produce an identity") }
    if omitted != explicitHoles {
        t.Fatalf("omitted and explicit Missing Optional slots differ:\nomitted: %s\nexplicit: %s", omitted, explicitHoles)
    }
}

func TestExternalBoundPropertyArgumentsIdentityDistinguishesOptionalValues(t *testing.T) {
    bound := &semantic.BoundExternalMember{
        TypeName: "IIndexedProperties",
        Member: typelib.Member{Name: "Item", InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{
            {Name: "row", Type: "Long", Optional: true},
        }},
    }
    first, ok := externalBoundPropertyArgumentsIdentity(bound, []semantic.ExternalArgument{{Name: "row", Value: runtime.Long(1)}})
    if !ok { t.Fatal("first value did not produce an identity") }
    second, ok := externalBoundPropertyArgumentsIdentity(bound, []semantic.ExternalArgument{{Name: "row", Value: runtime.Long(2)}})
    if !ok { t.Fatal("second value did not produce an identity") }
    if first == second { t.Fatal("different Optional index values must not share property identity") }
}