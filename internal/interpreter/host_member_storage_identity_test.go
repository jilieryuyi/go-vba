package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestExternalPropertyReferenceIdentityForHostMembers(t *testing.T) {
	receiver := runtime.Object(&struct{ ID int }{ID: 1})
	otherReceiver := runtime.Object(&struct{ ID int }{ID: 1})

	first := externalPropertyReferenceIdentity(receiver, nil, "Value", nil)
	repeated := externalPropertyReferenceIdentity(receiver, nil, "value", nil)
	differentMember := externalPropertyReferenceIdentity(receiver, nil, "Other", nil)
	differentReceiver := externalPropertyReferenceIdentity(otherReceiver, nil, "Value", nil)
	if first == nil || first != repeated {
		t.Fatal("same comparable receiver/member should share host-member storage identity")
	}
	if first == differentMember {
		t.Fatal("different member names must not share storage identity")
	}
	if first == differentReceiver {
		t.Fatal("different receiver objects must not share storage identity")
	}
}

func TestExternalPropertyReferenceIdentityForIndexedHostMembers(t *testing.T) {
	receiver := runtime.Object(&struct{ ID int }{ID: 1})
	index := func(value int64) []semantic.ExternalArgument {
		return []semantic.ExternalArgument{{Name: "Index", Value: value}}
	}
	first := externalPropertyReferenceIdentity(receiver, nil, "Item", index(3))
	repeated := externalPropertyReferenceIdentity(receiver, nil, "item", index(3))
	differentIndex := externalPropertyReferenceIdentity(receiver, nil, "Item", index(4))
	if first == nil || first != repeated {
		t.Fatal("same indexed host property location should share storage identity")
	}
	if first == differentIndex {
		t.Fatal("different index arguments must not share storage identity")
	}
}

type sliceBackedHostObject []int

func (sliceBackedHostObject) HostObjectIdentity() string { return "host-object-42" }

func TestExternalPropertyReferenceIdentityUsesExplicitNonComparableHostIdentity(t *testing.T) {
	receiver := runtime.Object(sliceBackedHostObject{1, 2, 3})
	first := externalPropertyReferenceIdentity(receiver, nil, "Item", nil)
	repeated := externalPropertyReferenceIdentity(receiver, nil, "item", nil)
	if first == nil || first != repeated {
		t.Fatalf("explicit non-comparable Host identity did not stabilize member identity: %#v / %#v", first, repeated)
	}
}

func TestExternalPropertyReferenceIdentityFallsBackWithoutHostIdentity(t *testing.T) {
	receiver := runtime.Object([]int{1, 2, 3})
	if identity := externalPropertyReferenceIdentity(receiver, nil, "Item", nil); identity != nil {
		t.Fatalf("non-comparable receiver identity = %#v, want nil fallback", identity)
	}
}

type panickingHostIdentityObject []int

func (panickingHostIdentityObject) HostObjectIdentity() string {
	panic("host identity callback failed")
}

func TestExternalPropertyReferenceIdentityContainsHostIdentityPanic(t *testing.T) {
	receiver := runtime.Object(panickingHostIdentityObject{1, 2, 3})
	if identity := externalPropertyReferenceIdentity(receiver, nil, "Item", nil); identity != nil {
		t.Fatalf("identity after HostObjectIdentity panic = %#v, want nil fallback", identity)
	}
}

type sliceHostMember []int

func (sliceHostMember) HostObjectIdentity() string { return "slice-host-member-unique" }
func (sliceHostMember) ReadMember(string) (runtime.Variant, error) { return runtime.Variant{}, nil }
func (sliceHostMember) LetMember(string, runtime.Variant) error { return nil }

func TestHostMemberCellUsesExplicitNonComparableObjectIdentity(t *testing.T) {
	object := runtime.Object(sliceHostMember{1, 2})
	first, err := hostMemberCell(nil, object, "Value")
	if err != nil { t.Fatal(err) }
	repeated, err := hostMemberCell(nil, object, "value")
	if err != nil { t.Fatal(err) }
	if first.referenceIdentity == nil || first.referenceIdentity != repeated.referenceIdentity {
		t.Fatalf("Host member cells did not reuse explicit object identity: %#v / %#v", first.referenceIdentity, repeated.referenceIdentity)
	}
}


func TestExternalPropertyReferenceIdentityForMultiArgumentNamedIndexedHostMembers(t *testing.T) {
	receiver := runtime.Object(&struct{ ID int }{ID: 7})
	arguments := func(row, column int64) []semantic.ExternalArgument {
		return []semantic.ExternalArgument{
			{Name: "Row", Value: row},
			{Name: "Column", Value: column},
		}
	}

	first := externalPropertyReferenceIdentity(receiver, nil, "Cell", arguments(2, 5))
	repeated := externalPropertyReferenceIdentity(receiver, nil, "cell", arguments(2, 5))
	differentRow := externalPropertyReferenceIdentity(receiver, nil, "Cell", arguments(3, 5))
	differentColumn := externalPropertyReferenceIdentity(receiver, nil, "Cell", arguments(2, 6))
	differentArgumentName := externalPropertyReferenceIdentity(receiver, nil, "Cell", []semantic.ExternalArgument{
		{Name: "RowIndex", Value: int64(2)},
		{Name: "Column", Value: int64(5)},
	})

	if first == nil || first != repeated {
		t.Fatal("same receiver, member, and named index arguments should share storage identity")
	}
	if first == differentRow || first == differentColumn {
		t.Fatal("different named index values must not share storage identity")
	}
	if first == differentArgumentName {
		t.Fatal("different named index argument names must not share storage identity")
	}
}

type comparableValueHostObject struct {
	Value int
}

type identifiedValueHostObject struct {
	ID string
}

func (object identifiedValueHostObject) HostObjectIdentity() string {
	return object.ID
}

func TestExternalPropertyReferenceIdentityDoesNotUseComparableValueEquality(t *testing.T) {
	firstReceiver := runtime.Object(comparableValueHostObject{Value: 7})
	secondReceiver := runtime.Object(comparableValueHostObject{Value: 7})
	if identity := externalPropertyReferenceIdentity(firstReceiver, nil, "Value", nil); identity != nil {
		t.Fatalf("value-backed comparable receiver identity = %#v, want nil without explicit identity", identity)
	}
	if identity := externalPropertyReferenceIdentity(secondReceiver, nil, "Value", nil); identity != nil {
		t.Fatalf("second value-backed receiver identity = %#v, want nil without explicit identity", identity)
	}
}

func TestExternalPropertyReferenceIdentityUsesExplicitIdentityForComparableValueReceiver(t *testing.T) {
	firstReceiver := runtime.Object(identifiedValueHostObject{ID: "value-host-1"})
	repeatedReceiver := runtime.Object(identifiedValueHostObject{ID: "value-host-1"})
	otherReceiver := runtime.Object(identifiedValueHostObject{ID: "value-host-2"})

	first := externalPropertyReferenceIdentity(firstReceiver, nil, "Value", nil)
	repeated := externalPropertyReferenceIdentity(repeatedReceiver, nil, "value", nil)
	other := externalPropertyReferenceIdentity(otherReceiver, nil, "Value", nil)
	if first == nil || first != repeated {
		t.Fatalf("same explicit value-backed Host identity should alias: %#v / %#v", first, repeated)
	}
	if first == other {
		t.Fatal("distinct explicit value-backed Host identities must not alias")
	}
}

func TestExternalPropertyReferenceIdentityForArrayValuedIndexArguments(t *testing.T) {
	receiver := runtime.Object(&struct{ ID int }{ID: 11})
	arrayIndex := func(values ...int32) runtime.Variant {
		elements := make([]runtime.Variant, len(values))
		for i, value := range values {
			elements[i] = runtime.Long(int32(value))
		}
		return runtime.Array(elements)
	}
	first := externalPropertyReferenceIdentity(receiver, nil, "Item", []semantic.ExternalArgument{
		{Name: "Index", Value: arrayIndex(2, 5)},
	})
	repeated := externalPropertyReferenceIdentity(receiver, nil, "item", []semantic.ExternalArgument{
		{Name: "index", Value: arrayIndex(2, 5)},
	})
	different := externalPropertyReferenceIdentity(receiver, nil, "Item", []semantic.ExternalArgument{
		{Name: "Index", Value: arrayIndex(2, 6)},
	})
	if first == nil || first != repeated {
		t.Fatalf("equal array-valued index arguments should share identity: %#v / %#v", first, repeated)
	}
	if first == different {
		t.Fatal("different array-valued index arguments must not share identity")
	}
}

func TestExternalPropertyReferenceIdentityForNestedArrayValuedIndexArguments(t *testing.T) {
	receiver := runtime.Object(&struct{ ID int }{ID: 12})
	nestedIndex := func(value int32) runtime.Variant {
		return runtime.Array([]runtime.Variant{
			runtime.Array([]runtime.Variant{runtime.Long(int32(value))}),
		})
	}
	first := externalPropertyReferenceIdentity(receiver, nil, "Item", []semantic.ExternalArgument{
		{Name: "Index", Value: nestedIndex(3)},
	})
	repeated := externalPropertyReferenceIdentity(receiver, nil, "Item", []semantic.ExternalArgument{
		{Name: "Index", Value: nestedIndex(3)},
	})
	if first == nil || first != repeated {
		t.Fatalf("equal nested array-valued index arguments should share identity: %#v / %#v", first, repeated)
	}
}

func TestExternalPropertyReferenceIdentityForUDTValuedIndexArguments(t *testing.T) {
	receiver := runtime.Object(&struct{ ID int }{ID: 13})
	udtIndex := func(first, second int32) runtime.Variant {
		return runtime.UserDefined(map[string]runtime.Variant{
			"First": runtime.Long(int32(first)),
			"Second": runtime.Long(int32(second)),
		})
	}
	first := externalPropertyReferenceIdentity(receiver, nil, "Item", []semantic.ExternalArgument{
		{Name: "Index", Value: udtIndex(4, 9)},
	})
	repeated := externalPropertyReferenceIdentity(receiver, nil, "Item", []semantic.ExternalArgument{
		{Name: "Index", Value: udtIndex(4, 9)},
	})
	different := externalPropertyReferenceIdentity(receiver, nil, "Item", []semantic.ExternalArgument{
		{Name: "Index", Value: udtIndex(4, 10)},
	})
	if first == nil || first != repeated {
		t.Fatalf("equal UDT-valued index arguments should share identity: %#v / %#v", first, repeated)
	}
	if first == different {
		t.Fatal("different UDT-valued index arguments must not share identity")
	}
}

func TestExternalPropertyReferenceIdentityCanonicalizesNamedAndPositionalArguments(t *testing.T) {
	receiver := runtime.Object(&struct{ ID int }{ID: 21})
	bound := &semantic.BoundExternalMember{
		TypeName: "Grid",
		Member: typelib.Member{
			Name: "Cell",
			Parameters: []typelib.Parameter{
				{Name: "Row", Type: "Long"},
				{Name: "Column", Type: "Long"},
			},
		},
	}
	positional := []semantic.ExternalArgument{
		{Value: runtime.Long(2)},
		{Value: runtime.Long(5)},
	}
	named := []semantic.ExternalArgument{
		{Name: "Row", Value: runtime.Long(2)},
		{Name: "Column", Value: runtime.Long(5)},
	}
	reversedNamed := []semantic.ExternalArgument{
		{Name: "Column", Value: runtime.Long(5)},
		{Name: "Row", Value: runtime.Long(2)},
	}
	first := externalPropertyReferenceIdentity(receiver, bound, "Cell", positional)
	second := externalPropertyReferenceIdentity(receiver, bound, "cell", named)
	third := externalPropertyReferenceIdentity(receiver, bound, "Cell", reversedNamed)
	if first == nil || first != second || first != third {
		t.Fatalf("equivalent named/positional property arguments should share identity: %#v / %#v / %#v", first, second, third)
	}
}

func TestExternalPropertyReferenceIdentityKeepsOptionalMissingSlotCanonical(t *testing.T) {
	receiver := runtime.Object(&struct{ ID int }{ID: 22})
	bound := &semantic.BoundExternalMember{
		TypeName: "Grid",
		Member: typelib.Member{
			Name: "Cell",
			Parameters: []typelib.Parameter{
				{Name: "Row", Type: "Long"},
				{Name: "Column", Type: "Long", Optional: true},
			},
		},
	}
	positional := []semantic.ExternalArgument{{Value: runtime.Long(2)}}
	named := []semantic.ExternalArgument{{Name: "Row", Value: runtime.Long(2)}}
	first := externalPropertyReferenceIdentity(receiver, bound, "Cell", positional)
	second := externalPropertyReferenceIdentity(receiver, bound, "Cell", named)
	if first == nil || first != second {
		t.Fatalf("omitted optional slots should canonicalize across call forms: %#v / %#v", first, second)
	}
}

func TestExternalPropertyReferenceIdentityScopesSameNamedTypesByLibraryIdentity(t *testing.T) {
	receiver := runtime.Object(&struct{ ID int }{ID: 31})
	makeBound := func(guid string) *semantic.BoundExternalMember {
		identity := typelib.TypeIdentity{
			Library: typelib.Identity{GUID: guid, Version: "1.0", LCID: "0"},
			GUID: "{11111111-1111-1111-1111-111111111111}",
			Name: "IGrid",
			Kind: typelib.KindDispatch,
		}
		return &semantic.BoundExternalMember{
			LibraryIdentity: identity.Library.Key(),
			TypeName: "IGrid",
			TypeIdentity: identity,
			Member: typelib.Member{Name: "Cell", HasDISPID: true, DISPID: 42},
		}
	}
	first := externalPropertyReferenceIdentity(receiver, makeBound("{AAAAAAAA-AAAA-AAAA-AAAA-AAAAAAAAAAAA}"), "Cell", nil)
	sameLibrary := externalPropertyReferenceIdentity(receiver, makeBound("{aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa}"), "cell", nil)
	otherLibrary := externalPropertyReferenceIdentity(receiver, makeBound("{BBBBBBBB-BBBB-BBBB-BBBB-BBBBBBBBBBBB}"), "Cell", nil)
	if first == nil || first != sameLibrary {
		t.Fatalf("same canonical Type Library type should share identity: %#v / %#v", first, sameLibrary)
	}
	if first == otherLibrary {
		t.Fatal("same-named interfaces from different Type Libraries must not share property identity")
	}
}


// Resolve the same host property through independent AST paths. Identity-only
// helper tests are insufficient here: the actual l-value resolver must attach
// both cells to the same logical Host storage location so ByRef alias
// coalescing can work above this layer.
func TestResolveLValueReconstructedHostMemberCellsShareStorageIdentity(t *testing.T) {
	host := &testHostObject{members: map[string]runtime.Variant{
		"value": runtime.Long(3),
		"other": runtime.Long(8),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}

	first, err := ctx.resolveLValue(parseExpressionForContext("host.Value"))
	if err != nil {
		t.Fatalf("resolve first host property: %v", err)
	}
	reconstructed, err := ctx.resolveLValue(parseExpressionForContext("host.value"))
	if err != nil {
		t.Fatalf("resolve reconstructed host property: %v", err)
	}
	different, err := ctx.resolveLValue(parseExpressionForContext("host.Other"))
	if err != nil {
		t.Fatalf("resolve different host property: %v", err)
	}

	if first.storageIdentity() != reconstructed.storageIdentity() {
		t.Fatal("independently reconstructed references to the same Host member must share storage identity")
	}
	if first.storageIdentity() == different.storageIdentity() {
		t.Fatal("different Host members must not share storage identity")
	}
	if err := first.assignValue(runtime.Long(21), ast.LetAssignment); err != nil {
		t.Fatalf("write through first Host property cell: %v", err)
	}
	value, err := reconstructed.currentValue()
	if err != nil {
		t.Fatalf("read through reconstructed Host property cell: %v", err)
	}
	if got, _ := value.Int64(); got != 21 {
		t.Fatalf("reconstructed Host property read = %d, want 21", got)
	}
	if first.revisionCounter().Load() != 1 || reconstructed.revisionCounter().Load() != 1 {
		t.Fatalf("same Host storage must share revision after first write: first=%d reconstructed=%d",
			first.revisionCounter().Load(), reconstructed.revisionCounter().Load())
	}
	if err := reconstructed.assignValue(runtime.Long(22), ast.LetAssignment); err != nil {
		t.Fatalf("write through reconstructed Host property cell: %v", err)
	}
	if first.revisionCounter().Load() != 2 || reconstructed.revisionCounter().Load() != 2 {
		t.Fatalf("revision after reconstructed write = first:%d reconstructed:%d, want both 2",
			first.revisionCounter().Load(), reconstructed.revisionCounter().Load())
	}
	if different.revisionCounter().Load() != 0 {
		t.Fatalf("unrelated Host member revision = %d, want 0", different.revisionCounter().Load())
	}
	other, err := different.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := other.Int64(); got != 8 {
		t.Fatalf("unrelated Host property changed to %d, want 8", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestHostMemberRevisionProviderDetectsOutOfBandMutation(t *testing.T) {
	host := &testHostObject{members: map[string]runtime.Variant{"value": runtime.Long(1)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cell, err := hostMemberCell(ctx, host, "Value")
	if err != nil { t.Fatal(err) }

	initial, err := cell.currentDispatchRevision()
	if err != nil { t.Fatalf("read initial Host revision: %v", err) }
	if initial != 0 { t.Fatalf("initial Host revision = %d, want 0", initial) }

	// Simulate a Host-side update that does not pass through variable.assignValue.
	if err := host.LetMember("value", runtime.Long(99)); err != nil { t.Fatal(err) }
	current, err := cell.currentDispatchRevision()
	if err != nil { t.Fatalf("read Host revision after out-of-band mutation: %v", err) }
	if current != initial+1 {
		t.Fatalf("Host revision after external mutation = %d, want %d", current, initial+1)
	}

	// Writes made through the interpreter must also be reflected by the same
	// Host-owned revision contract, not just by the interpreter-local counter.
	if err := cell.assignValue(runtime.Long(100), ast.LetAssignment); err != nil { t.Fatal(err) }
	afterInterpreterWrite, err := cell.currentDispatchRevision()
	if err != nil { t.Fatalf("read Host revision after interpreter write: %v", err) }
	if afterInterpreterWrite != current+1 {
		t.Fatalf("Host revision after interpreter write = %d, want %d", afterInterpreterWrite, current+1)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}


func TestHostMemberLocationRevisionUsesArgumentSpecificSnapshot(t *testing.T) {
	host := &testHostObject{revisions: map[string]uint64{
		"item|row=1|column=4": 7,
		"item|row=2|column=4": 12,
	}}
	arguments := []runtime.NamedArgument{
		{Name: "Row", Value: runtime.Long(1)},
		{Name: "Column", Value: runtime.Long(4)},
	}
	cell := bindHostMemberLocationRevision(host, "Item", arguments, &variable{})
	// Mutating the caller's slice after binding must not change the location
	// represented by the already-created proxy.
	arguments[0].Value = runtime.Long(2)

	first, err := cell.currentDispatchRevision()
	if err != nil { t.Fatalf("read first indexed revision: %v", err) }
	if first != 7 { t.Fatalf("revision for Item(Row:=1, Column:=4) = %d, want 7", first) }

	other := bindHostMemberLocationRevision(host, "Item", []runtime.NamedArgument{
		{Name: "Row", Value: runtime.Long(2)},
		{Name: "Column", Value: runtime.Long(4)},
	}, &variable{})
	second, err := other.currentDispatchRevision()
	if err != nil { t.Fatalf("read second indexed revision: %v", err) }
	if second != 12 { t.Fatalf("revision for Item(Row:=2, Column:=4) = %d, want 12", second) }
	if first == second { t.Fatal("different indexed locations unexpectedly share a Host revision") }
}


func TestHostMemberLocationSnapshotPairsValueAndRevision(t *testing.T) {
	host := &testHostObject{
		members: map[string]runtime.Variant{"value": runtime.Long(41)},
		revisions: map[string]uint64{"value": 9},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cell, err := hostMemberCell(ctx, host, "Value")
	if err != nil { t.Fatal(err) }
	if cell.readDispatchSnapshot == nil {
		t.Fatal("Host snapshot provider was not bound to the member proxy")
	}
	value, revision, err := cell.readDispatchSnapshot()
	if err != nil { t.Fatalf("read atomic Host snapshot: %v", err) }
	number, err := value.Int64()
	if err != nil { t.Fatal(err) }
	if number != 41 || revision != 9 {
		t.Fatalf("atomic snapshot = (%d, %d), want (41, 9)", number, revision)
	}

	// A later Host write must be visible as a new pair, not mixed with the
	// earlier value or revision.
	if err := host.LetMember("value", runtime.Long(42)); err != nil { t.Fatal(err) }
	value, revision, err = cell.readDispatchSnapshot()
	if err != nil { t.Fatalf("read updated atomic Host snapshot: %v", err) }
	number, err = value.Int64()
	if err != nil { t.Fatal(err) }
	if number != 42 || revision != 10 {
		t.Fatalf("updated atomic snapshot = (%d, %d), want (42, 10)", number, revision)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestAttachProxyRevisionRejectsNonComparableNestedStoragePath(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	cell := &variable{
		name: "nested proxy",
		referenceIdentity: variableStoragePath{
			parent:  []int{1, 2, 3},
			segment: "field:value",
		},
	}
	if got := context.attachProxyRevision(cell); got != cell {
		t.Fatal("attachProxyRevision should preserve the supplied proxy cell")
	}
	if cell.sharedDispatchRevision != nil {
		t.Fatal("non-comparable nested parent must not enter the shared revision map")
	}
}

func TestAttachProxyRevisionRejectsNonComparableDeepStoragePath(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	cell := &variable{
		name: "deep proxy",
		referenceIdentity: variableStoragePath{
			parent: variableStoragePath{
				parent:  map[string]int{"index": 1},
				segment: "array:0",
			},
			segment: "field:value",
		},
	}
	context.attachProxyRevision(cell)
	if cell.sharedDispatchRevision != nil {
		t.Fatal("non-comparable deeply nested parent must not enter the shared revision map")
	}
}

func TestAttachProxyRevisionAcceptsComparableNestedStoragePath(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	parent := &struct{ ID int }{ID: 9}
	cell := &variable{
		name: "comparable proxy",
		referenceIdentity: variableStoragePath{
			parent:  variableStoragePath{parent: parent, segment: "array:0"},
			segment: "field:value",
		},
	}
	context.attachProxyRevision(cell)
	if cell.sharedDispatchRevision == nil {
		t.Fatal("comparable nested storage path should receive a shared revision counter")
	}
}

func TestSharedProxyRevisionRejectsNonComparableIdentityDirectly(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	identity := variableStoragePath{
		parent:  []int{4, 5},
		segment: "array:0",
	}
	if revision := context.sharedProxyRevision(identity); revision != nil {
		t.Fatal("sharedProxyRevision must reject non-comparable identities even when called directly")
	}
	if len(context.proxyRevisions) != 0 {
		t.Fatalf("proxy revision registry contains %d entries after rejected identity", len(context.proxyRevisions))
	}
}

func TestSharedProxyRevisionRejectsDeepNonComparableIdentityDirectly(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	identity := variableStoragePath{
		parent: variableStoragePath{
			parent:  map[string]int{"row": 2},
			segment: "array:1",
		},
		segment: "field:value",
	}
	if revision := context.sharedProxyRevision(identity); revision != nil {
		t.Fatal("sharedProxyRevision must reject deeply non-comparable identities")
	}
	if len(context.proxyRevisions) != 0 {
		t.Fatalf("proxy revision registry contains %d entries after rejected identity", len(context.proxyRevisions))
	}
}
