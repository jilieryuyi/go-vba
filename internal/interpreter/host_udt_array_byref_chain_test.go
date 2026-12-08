package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// nestedRecordHost exposes a UDT as a Host member. The test exercises a
// single l-value chain across Host member -> UDT field -> array element ->
// nested UDT fields, including duplicate ByRef aliases.
type nestedRecordHost struct {
	record runtime.Variant
	reads  int
	writes int
}

func (h *nestedRecordHost) ReadMember(name string) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Record") {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	h.reads++
	return h.record.Clone(), nil
}

func (h *nestedRecordHost) LetMember(name string, value runtime.Variant) error {
	if !strings.EqualFold(name, "Record") {
		return ErrUnsupportedMember
	}
	h.writes++
	h.record = value.Clone()
	return nil
}

func (h *nestedRecordHost) SetMember(name string, value runtime.Variant) error {
	return h.LetMember(name, value)
}

func (h *nestedRecordHost) HostObjectIdentity() string { return "nested-record-host/byref-chain" }

func TestHostMemberUDTArrayNestedFieldByRefAliasChain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	leafType := &ast.TypeReference{Name: "LeafRecord"}
	itemType := &ast.TypeReference{Name: "ItemRecord"}
	recordType := &ast.TypeReference{Name: "RootRecord"}
	module := &ast.Module{
		Name: "HostUDTArrayByRefChain",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: longType}}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{{Name: "Payload", Type: leafType}}},
			&ast.UserTypeDeclaration{Name: "RootRecord", Fields: []*ast.VariableDeclarator{{Name: "Items", Type: itemType, IsArray: true}}},
			procedure("MutateHostUDTArrayAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = first + second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	leaf := runtime.UserDefinedValueWithIdentity("LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(2)})
	item := runtime.UserDefinedValueWithIdentity("ItemRecord", ctx.userTypeIdentity("ItemRecord"),
		map[string]runtime.Variant{"Payload": leaf})
	items := runtime.Array([]runtime.Variant{item})
	record := runtime.UserDefinedValueWithIdentity("RootRecord", ctx.userTypeIdentity("RootRecord"),
		map[string]runtime.Variant{"Items": items})
	host := &nestedRecordHost{record: record}
	root := &countingNestedMemberHost{members: map[string]runtime.Variant{"child": runtime.ObjectValue(host)}}
	if err := ctx.DeclareVariable("root", runtime.ObjectValue(root)); err != nil {
		t.Fatalf("declare root: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"MutateHostUDTArrayAliases root.Child.Record.Items(0).Payload.Value, root.Child.Record.Items(0).Payload.Value",
	)); err != nil {
		t.Fatalf("mutate mixed Host/UDT/array ByRef aliases: %v", err)
	}

	if root.reads["child"] != 2 {
		t.Fatalf("outer Host Child getter reads = %d, want 2 explicit source occurrences", root.reads["child"])
	}
	if host.reads != 2 {
		t.Fatalf("Host Record getter reads = %d, want 2 explicit source occurrences", host.reads)
	}
	if host.writes != 1 {
		t.Fatalf("Host Record setter writes = %d, want one committed write-back", host.writes)
	}
	storedItems, err := host.record.Field("Items")
	if err != nil {
		t.Fatalf("read stored Items field: %v", err)
	}
	storedItem, err := storedItems.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read stored Items(0): %v", err)
	}
	storedPayload, err := storedItem.Field("Payload")
	if err != nil {
		t.Fatalf("read stored Payload field: %v", err)
	}
	storedValue, err := storedPayload.Field("Value")
	if err != nil {
		t.Fatalf("read stored Value field: %v", err)
	}
	if got, valueErr := storedValue.Int64(); valueErr != nil || got != 8 {
		t.Fatalf("Host Record.Items(0).Payload.Value = %v (%v), want 8", storedValue, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// The same mixed Host/UDT l-value must retain identity when the UDT array
// field is multidimensional and uses non-zero/negative lower bounds.
func TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	leafType := &ast.TypeReference{Name: "LeafRecord"}
	itemType := &ast.TypeReference{Name: "ItemRecord"}
	module := &ast.Module{
		Name: "HostMultidimensionalUDTArrayByRefChain",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: longType}}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{{Name: "Payload", Type: leafType}}},
			&ast.UserTypeDeclaration{Name: "RootRecord", Fields: []*ast.VariableDeclarator{{Name: "Items", Type: itemType, IsArray: true}}},
			procedure("MutateHostMultidimensionalAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = first + second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	leaf := runtime.UserDefinedValueWithIdentity("LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(2)})
	item := runtime.UserDefinedValueWithIdentity("ItemRecord", ctx.userTypeIdentity("ItemRecord"),
		map[string]runtime.Variant{"Payload": leaf})
	items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{
		{Lower: 1, Upper: 1},
		{Lower: -1, Upper: 0},
	}, item)
	if err != nil {
		t.Fatalf("create multidimensional Items array: %v", err)
	}
	record := runtime.UserDefinedValueWithIdentity("RootRecord", ctx.userTypeIdentity("RootRecord"),
		map[string]runtime.Variant{"Items": items})
	host := &nestedRecordHost{record: record}
	root := &countingNestedMemberHost{members: map[string]runtime.Variant{"child": runtime.ObjectValue(host)}}
	if err := ctx.DeclareVariable("root", runtime.ObjectValue(root)); err != nil {
		t.Fatalf("declare root: %v", err)
	}

	source := "MutateHostMultidimensionalAliases root.Child.Record.Items(1, -1).Payload.Value, root.Child.Record.Items(1, -1).Payload.Value"
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(source)); err != nil {
		t.Fatalf("mutate multidimensional Host/UDT/array aliases: %v", err)
	}
	if root.reads["child"] != 2 {
		t.Fatalf("outer Host Child getter reads = %d, want 2", root.reads["child"])
	}
	if host.reads != 2 {
		t.Fatalf("Host Record getter reads = %d, want 2", host.reads)
	}
	if host.writes != 1 {
		t.Fatalf("Host Record setter writes = %d, want 1", host.writes)
	}

	storedItems, err := host.record.Field("Items")
	if err != nil {
		t.Fatalf("read stored Items: %v", err)
	}
	storedItem, err := storedItems.ArrayAt([]int64{1, -1})
	if err != nil {
		t.Fatalf("read multidimensional Items(1, -1): %v", err)
	}
	storedPayload, err := storedItem.Field("Payload")
	if err != nil {
		t.Fatalf("read stored Payload: %v", err)
	}
	storedValue, err := storedPayload.Field("Value")
	if err != nil {
		t.Fatalf("read stored Value: %v", err)
	}
	if got, valueErr := storedValue.Int64(); valueErr != nil || got != 8 {
		t.Fatalf("Host Record.Items(1, -1).Payload.Value = %v (%v), want 8", storedValue, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
