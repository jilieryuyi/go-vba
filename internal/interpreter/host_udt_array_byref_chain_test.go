package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// nestedRecordHost exposes a UDT as a Host member. The test exercises a
// single l-value chain across Host member -> UDT field -> array element ->
// nested UDT fields, including duplicate ByRef aliases.
type countingNestedMemberHost struct {
	members map[string]runtime.Variant
	reads   map[string]int
}

func (h *countingNestedMemberHost) ReadMember(name string) (runtime.Variant, error) {
	key := strings.ToLower(name)
	value, ok := h.members[key]
	if !ok {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	if h.reads == nil {
		h.reads = make(map[string]int)
	}
	h.reads[key]++
	return value.Clone(), nil
}

func (h *countingNestedMemberHost) LetMember(name string, value runtime.Variant) error {
	key := strings.ToLower(name)
	if _, ok := h.members[key]; !ok {
		return ErrUnsupportedMember
	}
	h.members[key] = value.Clone()
	return nil
}

func (h *countingNestedMemberHost) SetMember(name string, value runtime.Variant) error {
	return h.LetMember(name, value)
}

func (h *countingNestedMemberHost) HostObjectIdentity() string {
	return "counting-nested-member-host"
}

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
	if got, valueErr := storedValue.Int64(); valueErr != nil || got != 6 {
		t.Fatalf("Host Record.Items(0).Payload.Value = %v (%v), want 6", storedValue, valueErr)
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
	if got, valueErr := storedValue.Int64(); valueErr != nil || got != 6 {
		t.Fatalf("Host Record.Items(1, -1).Payload.Value = %v (%v), want 6", storedValue, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


type indexedUDTPropertyHost struct {
	record runtime.Variant
	gets   int
	puts   int
	putErr error
}

func (*indexedUDTPropertyHost) VBATypeName() string { return "IIndexedUDTPropertyHost" }

func (h *indexedUDTPropertyHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if !strings.EqualFold(request.MemberName, "Item") || len(request.Arguments) == 0 {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	index, err := request.Arguments[0].Value.Int64()
	if err != nil || index != 0 {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	switch request.InvokeKind {
	case runtime.DispatchInvokePropertyGet:
		h.gets++
		return h.record.Clone(), nil
	case runtime.DispatchInvokePropertyPut:
		h.puts++
		if h.putErr != nil {
			return runtime.Variant{}, h.putErr
		}
		h.record = request.Arguments[len(request.Arguments)-1].Value.Clone()
		return runtime.Empty(), nil
	default:
		return runtime.Variant{}, ErrUnsupportedMember
	}
}

// An indexed Automation Property Get returning a UDT is the outer boundary
// of a ByRef chain. Separately captured nested UDT-field references must still
// share identity, and writes must flow back through the matching indexed Put.
func TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	leafType := &ast.TypeReference{Name: "LeafRecord"}

	module := &ast.Module{
		Name: "IndexedExternalPropertyUDTByRefChain",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: longType}}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{{Name: "Payload", Type: leafType}}},
			procedure("MutateIndexedPropertyUDTAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = first + second"),
			procedure("ForwardIndexedPropertyUDTAliasesInner", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil, "MutateIndexedPropertyUDTAliases first, second"),
			procedure("ForwardIndexedPropertyUDTAliasesOuter", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"If depth > 1 Then ForwardIndexedPropertyUDTAliasesOuter first, second, depth - 1\n"+
					"If depth = 1 Then ForwardIndexedPropertyUDTAliasesInner first, second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INDEXED-UDT-BYREF-CHAIN}", Version: "1.0", LCID: "0"},
		Name: "IndexedUDTByRefChain",
		Types: []typelib.Type{{Name: "IIndexedUDTPropertyHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Variant", DISPID: 17, HasDISPID: true,
				Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, DISPID: 17, HasDISPID: true,
				Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}, {Name: "rhs", Type: "Variant", Direction: typelib.DirectionIn}}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register indexed Property %v: %v", member.InvokeKind, err)
		}
	}

	leaf := runtime.UserDefinedValueWithIdentity("LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(2)})
	item := runtime.UserDefinedValueWithIdentity("ItemRecord", ctx.userTypeIdentity("ItemRecord"),
		map[string]runtime.Variant{"Payload": leaf})
	host := &indexedUDTPropertyHost{record: item}
	root := &countingNestedMemberHost{members: map[string]runtime.Variant{"child": runtime.ObjectValue(host)}}
	if err := ctx.DeclareVariable("root", runtime.ObjectValue(root)); err != nil {
		t.Fatalf("declare root: %v", err)
	}

	source := "ForwardIndexedPropertyUDTAliasesOuter root.Child.Item(0).Payload.Value, root.Child.Item(0).Payload.Value, 3"
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(source)); err != nil {
		t.Fatalf("mutate indexed external Property UDT aliases: %v", err)
	}
	if root.reads["child"] != 2 {
		t.Fatalf("Host Child getter reads = %d, want 2 explicit source occurrences", root.reads["child"])
	}
	if host.gets != 2 {
		t.Fatalf("indexed Property Get calls = %d, want 2 explicit source occurrences", host.gets)
	}
	if host.puts != 2 {
		t.Fatalf("indexed Property Put calls = %d, want 2 writes from the two ByRef assignments", host.puts)
	}
	storedPayload, err := host.record.Field("Payload")
	if err != nil {
		t.Fatalf("read stored Payload: %v", err)
	}
	storedValue, err := storedPayload.Field("Value")
	if err != nil {
		t.Fatalf("read stored Value: %v", err)
	}
	if got, valueErr := storedValue.Int64(); valueErr != nil || got != 6 {
		t.Fatalf("indexed Item(0).Payload.Value = %v (%v), want 6", storedValue, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// A failed indexed Property Put while committing a nested UDT-field ByRef
// write must reach the caller's VBA error handler without retrying the Put,
// running subsequent mutations, or corrupting the stored UDT value.
func TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext(t *testing.T) {
	putErr := runtime.NewHostError(
		4631, "The indexed UDT property is protected", "IndexedUDTHost.Item", "host-help.chm", 17,
		errors.New("indexed property put rejected"),
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	leafType := &ast.TypeReference{Name: "LeafRecord"}

	module := &ast.Module{
		Name: "IndexedExternalPropertyUDTByRefPutFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: longType}}},
			&ast.UserTypeDeclaration{Name: "ItemRecord", Fields: []*ast.VariableDeclarator{{Name: "Payload", Type: leafType}}},
			procedure("MutateIndexedPropertyUDTForFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = first + second"),
			procedure("ForwardIndexedPropertyUDTFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"If depth > 1 Then ForwardIndexedPropertyUDTFailure first, second, depth - 1\n"+
					"If depth = 1 Then MutateIndexedPropertyUDTForFailure first, second"),
			procedure("RunIndexedPropertyUDTFailure", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"ForwardIndexedPropertyUDTFailure root.Child.Item(0).Payload.Value, root.Child.Item(0).Payload.Value, 3\n"+
					"capturedError = Err.Number\n"+
					"continued = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INDEXED-UDT-BYREF-PUT-FAILURE}", Version: "1.0", LCID: "0"},
		Name: "IndexedUDTByRefPutFailure",
		Types: []typelib.Type{{Name: "IIndexedUDTPropertyHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "Variant", DISPID: 19, HasDISPID: true,
				Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, DISPID: 19, HasDISPID: true,
				Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}, {Name: "rhs", Type: "Variant", Direction: typelib.DirectionIn}}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register indexed Property %v: %v", member.InvokeKind, err)
		}
	}
	leaf := runtime.UserDefinedValueWithIdentity("LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(2)})
	item := runtime.UserDefinedValueWithIdentity("ItemRecord", ctx.userTypeIdentity("ItemRecord"),
		map[string]runtime.Variant{"Payload": leaf})
	host := &indexedUDTPropertyHost{record: item, putErr: putErr}
	root := &countingNestedMemberHost{members: map[string]runtime.Variant{"child": runtime.ObjectValue(host)}}
	for name, value := range map[string]runtime.Variant{
		"root": runtime.ObjectValue(root),
		"capturedError": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunIndexedPropertyUDTFailure")); err != nil {
		t.Fatalf("Resume Next should handle indexed Property Put failure: %v", err)
	}
	if root.reads["child"] != 2 || host.gets != 2 {
		t.Fatalf("receiver/Get counts = Child:%d Get:%d, want 2/2", root.reads["child"], host.gets)
	}
	if host.puts != 1 {
		t.Fatalf("indexed Property Put calls = %d, want exactly 1 failed commit", host.puts)
	}
	captured, err := ctx.Resolve("capturedError")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 4631 {
		t.Fatalf("captured Err.Number = %v (%v), want 4631", captured, valueErr)
	}
	continued, err := ctx.Resolve("continued")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := continued.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("continued = %v (%v), want 1 after Resume Next", continued, valueErr)
	}
	storedPayload, err := host.record.Field("Payload")
	if err != nil {
		t.Fatalf("read stored Payload: %v", err)
	}
	storedValue, err := storedPayload.Field("Value")
	if err != nil {
		t.Fatalf("read stored Value: %v", err)
	}
	if got, valueErr := storedValue.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("stored Item(0).Payload.Value = %v (%v), want unchanged 2 after rejected Put", storedValue, valueErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}

	// The same EvaluationContext must remain usable after the failed nested
	// Property Put has unwound through all recursive ByRef forwarding frames.
	// Make the Host writable and repeat the call to detect stale error/frame
	// state or references retained from the failed invocation.
	host.putErr = nil
	if err := ctx.Execute(parseStatementsForContext("RunIndexedPropertyUDTFailure")); err != nil {
		t.Fatalf("reuse context after handled indexed Property Put failure: %v", err)
	}
	if root.reads["child"] != 4 || host.gets != 4 {
		t.Fatalf("receiver/Get counts after context reuse = Child:%d Get:%d, want 4/4", root.reads["child"], host.gets)
	}
	if host.puts != 3 {
		t.Fatalf("indexed Property Put calls after context reuse = %d, want 3 (one failed plus two successful)", host.puts)
	}
	storedPayload, err = host.record.Field("Payload")
	if err != nil {
		t.Fatalf("read stored Payload after context reuse: %v", err)
	}
	storedValue, err = storedPayload.Field("Value")
	if err != nil {
		t.Fatalf("read stored Value after context reuse: %v", err)
	}
	if got, valueErr := storedValue.Int64(); valueErr != nil || got != 6 {
		t.Fatalf("stored Item(0).Payload.Value after context reuse = %v (%v), want 6", storedValue, valueErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked after context reuse: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// Repeated source-level ByRef aliases must stage UDT graphs that contain
// owned Class references, then release the invocation-owned stage without
// disposing the object that remains stored in the caller's UDT.
func TestSourceByRefAliasStageRetainsNestedUDTObjectGraph(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	className := "SourceByRefAliasOwnedObject"
	if err := ctx.RegisterClassModule(&ast.Module{Name: className, Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	recordType := &ast.TypeReference{Name: "SourceByRefAliasOwnedRecord"}
	module := &ast.Module{
		Name: "SourceByRefAliasOwnedGraph",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: recordType.Name, Fields: []*ast.VariableDeclarator{
				{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "Child", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "source", Type: recordType}}},
			procedure("MutateSourceByRefAliasOwnedGraph", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: recordType, Passing: ast.ByRef},
				{Name: "second", Type: recordType, Passing: ast.ByRef},
			}, nil, "first.Count = first.Count + 1\nsecond.Count = first.Count + second.Count"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"source.Count = 2\nSet source.Child = New " + className,
	)); err != nil {
		t.Fatalf("initialize caller UDT: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"MutateSourceByRefAliasOwnedGraph source, source",
	)); err != nil {
		t.Fatalf("invoke aliased ByRef UDT procedure: %v", err)
	}
	stored, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
	if err != nil {
		t.Fatalf("read stored UDT: %v", err)
	}
	count, err := stored.Field("Count")
	if err != nil {
		t.Fatalf("read stored Count: %v", err)
	}
	if got, valueErr := count.Int64(); valueErr != nil || got != 6 {
		t.Fatalf("stored Count = %v (%v), want 6", count, valueErr)
	}
	child, err := stored.Field("Child")
	if err != nil {
		t.Fatalf("read stored Child: %v", err)
	}
	object, err := child.Object()
	if err != nil {
		t.Fatalf("read stored Child object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("stored Child object type = %T, want *classInstance", object)
	}
	if instance.isDisposed() {
		t.Fatal("source ByRef alias stage disposed the object still owned by the caller UDT")
	}
	if err := runtime.CloseOwnedObjectReferences(child); err != nil {
		t.Fatalf("release Child inspection snapshot: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(stored); err != nil {
		t.Fatalf("release UDT inspection snapshot: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("caller-owned UDT object remains alive after Context.Close")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after teardown = %d, want 0", got)
	}
}
