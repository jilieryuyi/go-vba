package govba

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/interpreter"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestPublicSessionRegistersAndInvokesClassObject(t *testing.T) {
	session := NewSession()
	source := `Private mValue As Long
Public Property Get Value() As Long
    Value = mValue
End Property
Public Property Let Value(newValue As Long)
    mValue = newValue
End Property
Public Function Add(amount As Long) As Long
    Add = mValue + amount
End Function`

	if err := session.RegisterClassModule("Counter", source); err != nil {
		t.Fatalf("register class: %v", err)
	}
	object, err := session.NewObject("Counter")
	if err != nil {
		t.Fatalf("create object: %v", err)
	}
	if object.VBATypeName() != "Counter" {
		t.Fatalf("type name = %q", object.VBATypeName())
	}
	objectValue := Object(object)
	roundTrip, err := objectValue.AsHostObject()
	if err != nil {
		t.Fatalf("unwrap public HostObject value: %v", err)
	}
	if roundTrip.VBATypeName() != "Counter" {
		t.Fatalf("round-trip object type = %q", roundTrip.VBATypeName())
	}
	if err := object.LetMember("Value", Long(40)); err != nil {
		t.Fatalf("set Value: %v", err)
	}
	value, err := object.ReadMember("Value")
	if err != nil {
		t.Fatalf("read Value: %v", err)
	}
	if got, err := value.Int64(); err != nil || got != 40 {
		t.Fatalf("Value = %d, err = %v; want 40", got, err)
	}
	result, err := object.InvokeMember("Add", []Value{Long(2)})
	if err != nil {
		t.Fatalf("invoke Add: %v", err)
	}
	if got, err := result.Int64(); err != nil || got != 42 {
		t.Fatalf("Add result = %d, err = %v; want 42", got, err)
	}
}

func TestPublicSessionReportsInvalidClassSource(t *testing.T) {
	session := NewSession()
	if err := session.RegisterClassModule("Broken", "Public Sub Work(\nEnd Sub"); err == nil {
		t.Fatal("expected malformed class source to fail")
	}
}

func TestPublicAssignmentKindValidation(t *testing.T) {
	if _, err := AssignmentKind(99).internal(); err == nil {
		t.Fatal("expected invalid assignment kind error")
	}
}

func TestPublicValuePreservesArrayBoundsAndElements(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{
		{Lower: 1, Upper: 2},
		{Lower: 3, Upper: 4},
	}, Long(0))
	if err != nil {
		t.Fatalf("allocate array: %v", err)
	}
	if err := value.SetArrayAt([]int64{2, 4}, Long(99)); err != nil {
		t.Fatalf("set array element: %v", err)
	}
	got, err := value.ArrayAt([]int64{2, 4})
	if err != nil {
		t.Fatalf("read array element: %v", err)
	}
	if number, err := got.Int64(); err != nil || number != 99 {
		t.Fatalf("array value = %d, err = %v; want 99", number, err)
	}
	bounds, err := value.ArrayBounds()
	if err != nil || len(bounds) != 2 || bounds[0].Lower != 1 || bounds[1].Upper != 4 {
		t.Fatalf("array bounds = %#v, err = %v", bounds, err)
	}
}

func TestPublicValueExposesDateAndUDTFields(t *testing.T) {
	fields := UserDefinedValue("Record", map[string]Value{"Count": Long(7)})
	got, err := fields.Fields()
	if err != nil {
		t.Fatalf("read UDT fields: %v", err)
	}
	if number, err := got["Count"].Int64(); err != nil || number != 7 {
		t.Fatalf("UDT field = %d, err = %v; want 7", number, err)
	}

	date := Date(time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC))
	if value, err := date.Time(); err != nil || value.Year() != 2026 || value.Month() != time.December {
		t.Fatalf("date = %v, err = %v", value, err)
	}
}

type testPublicHostObject struct {
	value int64
	defaultInvokeArguments []CallArgument
	defaultAssignmentArguments []CallArgument
	defaultAssignmentKinds []AssignmentKind
}

func (o *testPublicHostObject) VBATypeName() string { return "ExternalWidget" }
func (o *testPublicHostObject) ImplementsVBAType(name string) bool { return false }
func (o *testPublicHostObject) ReadMember(name string) (Value, error) {
	if name == "Value" { return Long(int32(o.value)), nil }
	return Value{}, fmt.Errorf("unknown member %s", name)
}
func (o *testPublicHostObject) ReadMemberWithNamedArguments(name string, arguments []CallArgument) (Value, []CallArgument, error) {
	if name != "Item" || len(arguments) != 1 {
		return Value{}, nil, fmt.Errorf("unsupported parameterized read %s", name)
	}
	if arguments[0].Name != "" && !strings.EqualFold(arguments[0].Name, "Index") {
		return Value{}, nil, fmt.Errorf("unknown Item argument %q", arguments[0].Name)
	}
	index, err := arguments[0].Value.Int64()
	if err != nil { return Value{}, nil, err }
	return Long(int32(o.value + index)), arguments, nil
}

func (o *testPublicHostObject) LetMember(name string, value Value) error {
	if name != "Value" { return fmt.Errorf("unknown member %s", name) }
	number, err := value.Int64()
	if err != nil { return err }
	o.value = number
	return nil
}
func (o *testPublicHostObject) SetMember(name string, value Value) error {
	return fmt.Errorf("member %s is not an object property", name)
}
func (o *testPublicHostObject) LetMemberWithArguments(name string, indices []Value, value Value) error {
	return fmt.Errorf("member %s is not indexed", name)
}
func (o *testPublicHostObject) SetMemberWithArguments(name string, indices []Value, value Value) error {
	return fmt.Errorf("member %s is not indexed", name)
}
func (o *testPublicHostObject) InvokeMember(name string, arguments []Value) (Value, error) {
	if name != "Add" || len(arguments) != 1 { return Value{}, fmt.Errorf("unsupported call %s", name) }
	amount, err := arguments[0].Int64()
	if err != nil { return Value{}, err }
	return Long(int32(o.value + amount)), nil
}
func (o *testPublicHostObject) InvokeMemberWithNamedArguments(name string, arguments []CallArgument) (Value, []CallArgument, error) {
	values := make([]Value, len(arguments))
	for i, argument := range arguments { values[i] = argument.Value }
	value, err := o.InvokeMember(name, values)
	return value, arguments, err
}
func (o *testPublicHostObject) AssignPropertyWithNamedArguments(name string, arguments []CallArgument, kind AssignmentKind) ([]CallArgument, error) {
	if len(arguments) == 0 { return nil, fmt.Errorf("missing value") }
	err := o.LetMember(name, arguments[len(arguments)-1].Value)
	return arguments, err
}
func (o *testPublicHostObject) DefaultMemberName() (string, error) { return "Item", nil }
func (o *testPublicHostObject) InvokeDefaultMemberWithNamedArguments(arguments []CallArgument) (Value, []CallArgument, error) {
	o.defaultInvokeArguments = append([]CallArgument(nil), arguments...)
	if len(arguments) != 1 { return Value{}, nil, fmt.Errorf("Item expects one index") }
	index, err := arguments[0].Value.Int64()
	if err != nil { return Value{}, nil, err }
	return Long(int32(o.value + index)), arguments, nil
}
func (o *testPublicHostObject) AssignDefaultPropertyWithNamedArguments(arguments []CallArgument, kind AssignmentKind) ([]CallArgument, error) {
	o.defaultAssignmentArguments = append([]CallArgument(nil), arguments...)
	o.defaultAssignmentKinds = append(o.defaultAssignmentKinds, kind)
	if len(arguments) != 2 { return nil, fmt.Errorf("Item assignment expects index and value") }
	value, err := arguments[1].Value.Int64()
	if err != nil { return nil, err }
	o.value = value
	return arguments, nil
}

type returnedByRefDefaultPublicHost struct { *testPublicHostObject }

func (o *returnedByRefDefaultPublicHost) InvokeDefaultMemberWithNamedArguments(arguments []CallArgument) (Value, []CallArgument, error) {
	updated := append([]CallArgument(nil), arguments...)
	if len(updated) != 1 { return Value{}, nil, fmt.Errorf("expected one default index") }
	n, err := updated[0].Value.Int64()
	if err != nil { return Value{}, nil, err }
	updated[0].Value = Long(int32(n + 2))
	return Long(89), updated, nil
}

type byRefDefaultPublicHost struct { *testPublicHostObject }

func (o *byRefDefaultPublicHost) InvokeDefaultMemberWithNamedArguments(arguments []CallArgument) (Value, []CallArgument, error) {
	if len(arguments) != 1 { return Value{}, nil, fmt.Errorf("expected one default index") }
	if arguments[0].Reference != nil {
		current, err := arguments[0].Reference.Read()
		if err != nil { return Value{}, nil, err }
		n, err := current.Int64()
		if err != nil { return Value{}, nil, err }
		if err := arguments[0].Reference.Write(Long(int32(n + 1))); err != nil { return Value{}, nil, err }
	}
	return Long(88), arguments, nil
}

type testPublicArgumentReference struct { value Value }

func (r *testPublicArgumentReference) Read() (Value, error) { return r.value, nil }
func (r *testPublicArgumentReference) Write(value Value) error { r.value = value; return nil }

type testRuntimeArgumentReference struct { value runtime.Variant }

func (r *testRuntimeArgumentReference) Read() (runtime.Variant, error) { return r.value.Clone(), nil }
func (r *testRuntimeArgumentReference) Write(value runtime.Variant) error { r.value = value.Clone(); return nil }

type testAdvancedRuntimeArgumentReference struct {
	value runtime.Variant
	leases int
}

func (r *testAdvancedRuntimeArgumentReference) Read() (runtime.Variant, error) { return r.value.Clone(), nil }
func (r *testAdvancedRuntimeArgumentReference) Write(value runtime.Variant) error { r.value = value.Clone(); return nil }
func (r *testAdvancedRuntimeArgumentReference) ArgumentReferenceIdentity() string { return "cell:A1" }
func (r *testAdvancedRuntimeArgumentReference) HostArgumentTransactionIdentity() string { return "workbook:1" }
func (r *testAdvancedRuntimeArgumentReference) AcquireArgumentLease() (func() error, error) {
	r.leases++
	return func() error { r.leases--; return nil }, nil
}
func (r *testAdvancedRuntimeArgumentReference) ReadWithVersion() (runtime.Variant, string, error) {
	return r.value.Clone(), "v1", nil
}
func (r *testAdvancedRuntimeArgumentReference) CompareAndWrite(expected string, value runtime.Variant) (string, error) {
	if expected != "v1" { return "", runtime.ErrHostArgumentVersionConflict }
	r.value = value.Clone()
	return "v2", nil
}

type testRuntimeIdentityOnlyReference struct { runtime.ArgumentReference }
func (*testRuntimeIdentityOnlyReference) ArgumentReferenceIdentity() string { return "identity-only" }

type testRuntimeLeaseOnlyReference struct { runtime.ArgumentReference }
func (*testRuntimeLeaseOnlyReference) AcquireArgumentLease() (func() error, error) { return func() error { return nil }, nil }

type testRuntimeVersionOnlyReference struct { runtime.ArgumentReference }
func (*testRuntimeVersionOnlyReference) ReadWithVersion() (runtime.Variant, string, error) { return Long(1).inner, "v1", nil }
func (*testRuntimeVersionOnlyReference) CompareAndWrite(string, runtime.Variant) (string, error) { return "v2", nil }

type testRuntimeIdentityLeaseReference struct {
	runtime.ArgumentReference
}
func (*testRuntimeIdentityLeaseReference) ArgumentReferenceIdentity() string { return "identity-lease" }
func (*testRuntimeIdentityLeaseReference) AcquireArgumentLease() (func() error, error) { return func() error { return nil }, nil }

type testRuntimeIdentityVersionReference struct { runtime.ArgumentReference }
func (*testRuntimeIdentityVersionReference) ArgumentReferenceIdentity() string { return "identity-version" }
func (*testRuntimeIdentityVersionReference) ReadWithVersion() (runtime.Variant, string, error) { return Long(2).inner, "v1", nil }
func (*testRuntimeIdentityVersionReference) CompareAndWrite(string, runtime.Variant) (string, error) { return "v2", nil }

type testRuntimeLeaseVersionReference struct { runtime.ArgumentReference }
func (*testRuntimeLeaseVersionReference) AcquireArgumentLease() (func() error, error) { return func() error { return nil }, nil }
func (*testRuntimeLeaseVersionReference) ReadWithVersion() (runtime.Variant, string, error) { return Long(3).inner, "v1", nil }
func (*testRuntimeLeaseVersionReference) CompareAndWrite(string, runtime.Variant) (string, error) { return "v2", nil }

type testRuntimeTransaction struct {
	value runtime.Variant
	reads, stages, commits, rollbacks, closes int
}
func (t *testRuntimeTransaction) Read(_ context.Context, _ runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	t.reads++
	return t.value.Clone(), nil
}
func (t *testRuntimeTransaction) Stage(_ context.Context, _ runtime.HostArgumentTransactionLocation, value runtime.Variant) error {
	t.stages++
	t.value = value.Clone()
	return nil
}
func (t *testRuntimeTransaction) Commit(context.Context) error { t.commits++; return nil }
func (t *testRuntimeTransaction) Rollback(context.Context) error { t.rollbacks++; return nil }
func (t *testRuntimeTransaction) Close() error { t.closes++; return nil }

type testRuntimeTransactionCoordinator struct {
	tx *testRuntimeTransaction
	identity string
	domain string
	locations []runtime.HostArgumentTransactionLocation
}
func (c *testRuntimeTransactionCoordinator) Identity() string { return c.identity }
func (c *testRuntimeTransactionCoordinator) Begin(_ context.Context, domain string, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.domain = domain
	c.locations = append([]runtime.HostArgumentTransactionLocation(nil), locations...)
	return c.tx, nil
}

type testRuntimeTransactionalReference struct {
	*testAdvancedRuntimeArgumentReference
	coordinator runtime.HostArgumentTransactionCoordinator
	handle any
}
func (r *testRuntimeTransactionalReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return runtime.HostArgumentTransactionDescriptor{
		Coordinator: r.coordinator,
		CoordinatorID: r.coordinator.Identity(),
		DomainIdentity: "workbook-domain",
		Location: runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: r.handle},
	}, nil
}

func TestPublicArgumentReferenceBridgesRuntimeTransactionDescriptorAndLifecycle(t *testing.T) {
	handle := &struct{ marker string }{marker: "opaque"}
	tx := &testRuntimeTransaction{value: Long(7).inner}
	coordinator := &testRuntimeTransactionCoordinator{tx: tx, identity: "runtime-coordinator"}
	reference := &testRuntimeTransactionalReference{
		testAdvancedRuntimeArgumentReference: &testAdvancedRuntimeArgumentReference{value: Long(7).inner},
		coordinator: coordinator,
		handle: handle,
	}
	publicReference := publicArgumentReference(reference)
	transactional, ok := publicReference.(HostArgumentTransactionReference)
	if !ok { t.Fatal("public reference does not expose HostArgumentTransactionReference") }
	if identity, ok := publicReference.(HostArgumentReferenceIdentity); !ok || identity.ArgumentReferenceIdentity() != "sheet1!A1" {
		t.Fatalf("transactional reference identity capability missing or not canonical: %#v", publicReference)
	}
	if _, ok := publicReference.(HostArgumentLease); !ok { t.Fatal("transactional reference masked its lease capability") }
	if _, ok := publicReference.(VersionedHostArgumentReference); !ok { t.Fatal("transactional reference masked its versioned capability") }
	publicCoordinator, domain, location, err := transactional.HostArgumentTransactionDescriptor()
	if err != nil { t.Fatalf("descriptor conversion: %v", err) }
	if publicCoordinator.Identity() != "runtime-coordinator" || domain != "workbook-domain" {
		t.Fatalf("descriptor coordinator/domain = %q/%q", publicCoordinator.Identity(), domain)
	}
	if location.Identity() != "sheet1!A1" || location.Handle() != handle {
		t.Fatalf("descriptor location = %q/%v; opaque handle not preserved", location.Identity(), location.Handle())
	}
	publicTx, err := publicCoordinator.Begin(context.Background(), domain, []HostArgumentLocation{location})
	if err != nil { t.Fatalf("begin transaction: %v", err) }
	got, err := publicTx.Read(context.Background(), location)
	if err != nil { t.Fatalf("transaction read: %v", err) }
	if n, _ := got.Int64(); n != 7 { t.Fatalf("read value = %d, want 7", n) }
	if err := publicTx.Stage(context.Background(), location, Long(19)); err != nil { t.Fatalf("transaction stage: %v", err) }
	if err := publicTx.Commit(context.Background()); err != nil { t.Fatalf("transaction commit: %v", err) }
	if err := publicTx.Rollback(context.Background()); err != nil { t.Fatalf("transaction rollback: %v", err) }
	if err := publicTx.Close(); err != nil { t.Fatalf("transaction close: %v", err) }
	if coordinator.domain != domain || len(coordinator.locations) != 1 ||
		coordinator.locations[0].Identity != "sheet1!A1" || coordinator.locations[0].Handle != handle {
		t.Fatalf("runtime Begin received wrong domain/locations: %q %#v", coordinator.domain, coordinator.locations)
	}
	if tx.reads != 1 || tx.stages != 1 || tx.commits != 1 || tx.rollbacks != 1 || tx.closes != 1 {
		t.Fatalf("transaction lifecycle counts = read:%d stage:%d commit:%d rollback:%d close:%d",
			tx.reads, tx.stages, tx.commits, tx.rollbacks, tx.closes)
	}
}

func TestPublicArgumentReferencePreservesPartialCapabilitySets(t *testing.T) {
	cases := []struct {
		name string
		reference runtime.ArgumentReference
		identity, lease, versioned bool
	}{
		{"identity-only", &testRuntimeIdentityOnlyReference{}, true, false, false},
		{"lease-only", &testRuntimeLeaseOnlyReference{}, false, true, false},
		{"versioned-only", &testRuntimeVersionOnlyReference{}, false, false, true},
		{"identity-and-lease", &testRuntimeIdentityLeaseReference{}, true, true, false},
		{"identity-and-versioned", &testRuntimeIdentityVersionReference{}, true, false, true},
		{"lease-and-versioned", &testRuntimeLeaseVersionReference{}, false, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := publicArgumentReference(tc.reference)
			_, hasIdentity := got.(HostArgumentReferenceIdentity)
			_, hasLease := got.(HostArgumentLease)
			_, hasVersioned := got.(VersionedHostArgumentReference)
			if hasIdentity != tc.identity || hasLease != tc.lease || hasVersioned != tc.versioned {
				t.Fatalf("capabilities=(identity:%v lease:%v versioned:%v), want (%v,%v,%v)",
					hasIdentity, hasLease, hasVersioned, tc.identity, tc.lease, tc.versioned)
			}
		})
	}
}

func TestPublicArgumentReferencePreservesOptionalCapabilities(t *testing.T) {
	internal := &testAdvancedRuntimeArgumentReference{value: Long(12).inner}
	public := publicArgumentReference(internal)
	if got := public.(HostArgumentReferenceIdentity).ArgumentReferenceIdentity(); got != "cell:A1" {
		t.Fatalf("identity=%q; want cell:A1", got)
	}
	versioned, ok := public.(VersionedHostArgumentReference)
	if !ok { t.Fatal("public reference lost versioned capability") }
	value, version, err := versioned.ReadWithVersion()
	if err != nil { t.Fatal(err) }
	if got, _ := value.Int64(); got != 12 || version != "v1" {
		t.Fatalf("ReadWithVersion=(%d,%q); want (12,v1)", got, version)
	}
	if next, err := versioned.CompareAndWrite(version, Long(19)); err != nil || next != "v2" {
		t.Fatalf("CompareAndWrite=(%q,%v); want (v2,nil)", next, err)
	}
	lease, ok := public.(HostArgumentLease)
	if !ok { t.Fatal("public reference lost lease capability") }
	release, err := lease.AcquireArgumentLease()
	if err != nil { t.Fatal(err) }
	if internal.leases != 1 { t.Fatalf("active leases=%d; want 1", internal.leases) }
	if err := release(); err != nil { t.Fatal(err) }
	if internal.leases != 0 { t.Fatalf("active leases after release=%d; want 0", internal.leases) }
}

func TestPublicCallArgumentConversionsPreserveByRefReferences(t *testing.T) {
	publicRef := &testPublicArgumentReference{value: Long(10)}
	internalArgs := []interpreter.HostCallArgument{{
		Name: "amount", Value: Long(10).inner,
		Reference: &publicHostArgumentReference{reference: publicRef},
	}}
	publicArgs := publicCallArguments(internalArgs)
	if len(publicArgs) != 1 || publicArgs[0].Reference == nil {
		t.Fatalf("public arguments lost ByRef reference: %#v", publicArgs)
	}
	if err := publicArgs[0].Reference.Write(Long(21)); err != nil { t.Fatal(err) }
	if got, _ := publicRef.value.Int64(); got != 21 { t.Fatalf("public reference value=%d; want 21", got) }

	roundTrip := internalPublicArguments(publicArgs)
	if len(roundTrip) != 1 || roundTrip[0].Reference == nil {
		t.Fatalf("round-trip arguments lost ByRef reference: %#v", roundTrip)
	}
	if err := roundTrip[0].Reference.Write(Long(34).inner); err != nil { t.Fatal(err) }
	if got, _ := publicRef.value.Int64(); got != 34 { t.Fatalf("round-trip public reference value=%d; want 34", got) }

	runtimeRef := &testRuntimeArgumentReference{value: Long(5).inner}
	exposed := (&internalHostArgumentReference{reference: runtimeRef})
	if err := exposed.Write(Long(8)); err != nil { t.Fatal(err) }
	if got, _ := runtimeRef.value.Int64(); got != 8 { t.Fatalf("runtime reference value=%d; want 8", got) }
}
func TestPublicHostAdapterBridgesNamedDefaultMemberGetLetAndSet(t *testing.T) {
	object := &testPublicHostObject{value: 40}
	adapter := &publicHostAdapter{object: object}

	got, err := adapter.InvokeDefaultWithNamedArguments([]runtime.NamedArgument{{Name: "Index", Value: Long(2).inner}})
	if err != nil { t.Fatalf("named default Get: %v", err) }
	if n, err := got.Int64(); err != nil || n != 42 { t.Fatalf("named default Get = %d, %v; want 42", n, err) }
	if len(object.defaultInvokeArguments) != 1 || object.defaultInvokeArguments[0].Name != "Index" {
		t.Fatalf("public default Get arguments = %#v; want Index named argument", object.defaultInvokeArguments)
	}

	if err := adapter.LetDefaultWithNamedArguments([]runtime.NamedArgument{{Name: "Index", Value: Long(1).inner}}, Long(55).inner); err != nil {
		t.Fatalf("named default Let: %v", err)
	}
	if object.value != 55 || object.defaultAssignmentKinds[len(object.defaultAssignmentKinds)-1] != LetAssignment {
		t.Fatalf("named default Let value/kind = %d/%v; want 55/Let", object.value, object.defaultAssignmentKinds)
	}
	if len(object.defaultAssignmentArguments) != 2 || object.defaultAssignmentArguments[0].Name != "Index" {
		t.Fatalf("public default Let arguments = %#v; want named index followed by value", object.defaultAssignmentArguments)
	}

	if err := adapter.SetDefaultWithNamedArguments([]runtime.NamedArgument{{Name: "Index", Value: Long(3).inner}}, Long(66).inner); err != nil {
		t.Fatalf("named default Set: %v", err)
	}
	if object.value != 66 || object.defaultAssignmentKinds[len(object.defaultAssignmentKinds)-1] != SetAssignment {
		t.Fatalf("named default Set value/kind = %d/%v; want 66/Set", object.value, object.defaultAssignmentKinds)
	}
	if len(object.defaultAssignmentArguments) != 2 || object.defaultAssignmentArguments[0].Name != "Index" {
		t.Fatalf("public default Set arguments = %#v; want named index followed by value", object.defaultAssignmentArguments)
	}
}

func TestPublicHostAdapterWritesBackReturnedDefaultMemberByRefArguments(t *testing.T) {
	host := &returnedByRefDefaultPublicHost{testPublicHostObject: &testPublicHostObject{value: 10}}
	adapter := &publicHostAdapter{object: host}
	reference := &testRuntimeArgumentReference{value: Long(12).inner}
	value, err := adapter.InvokeDefaultWithArgumentReferences([]runtime.NamedArgument{{Value: Long(12).inner, Reference: reference}})
	if err != nil { t.Fatalf("invoke default member with returned ByRef value: %v", err) }
	if got, err := value.Int64(); err != nil || got != 89 { t.Fatalf("default member result = %v, %v; want 89", got, err) }
	if got, err := reference.value.Int64(); err != nil || got != 14 { t.Fatalf("caller reference after returned Host update = %v, %v; want 14", got, err) }
}

func TestPublicHostAdapterBridgesDefaultMemberByRefIndexReference(t *testing.T) {
	host := &byRefDefaultPublicHost{testPublicHostObject: &testPublicHostObject{value: 10}}
	adapter := &publicHostAdapter{object: host}
	reference := &testRuntimeArgumentReference{value: Long(6).inner}
	value, err := adapter.InvokeDefaultWithArgumentReferences([]runtime.NamedArgument{{Value: Long(6).inner, Reference: reference}})
	if err != nil { t.Fatalf("invoke default member with ByRef reference: %v", err) }
	if got, err := value.Int64(); err != nil || got != 88 { t.Fatalf("default member result = %v, %v; want 88", got, err) }
	if got, err := reference.value.Int64(); err != nil || got != 7 { t.Fatalf("caller reference after Host ByRef update = %v, %v; want 7", got, err) }
}

func TestPublicHostAdapterSupportsOptionalNamedArgumentPropertyReads(t *testing.T) {
	object := &testPublicHostObject{value: 40}
	adapter := &publicHostAdapter{object: object}

	value, updated, err := adapter.ReadMemberWithNamedArguments("Item", []runtime.NamedArgument{{Name: "Index", Value: Long(2).inner}})
	if err != nil { t.Fatalf("parameterized property read: %v", err) }
	if got, err := value.Int64(); err != nil || got != 42 { t.Fatalf("Item(Index:=2) = %d, err=%v; want 42", got, err) }
	if len(updated) != 1 || updated[0].Name != "Index" { t.Fatalf("updated arguments = %#v; want original named argument", updated) }

	plain, _, err := adapter.ReadMemberWithNamedArguments("Value", nil)
	if err != nil { t.Fatalf("legacy zero-argument property read: %v", err) }
	if got, err := plain.Int64(); err != nil || got != 40 { t.Fatalf("Value = %d, err=%v; want 40", got, err) }
}

func TestPublicHostAdapterParameterizedGetterPreservesByRefReference(t *testing.T) {
	object := &testPublicHostObject{value: 40}
	adapter := &publicHostAdapter{object: object}
	reference := &testRuntimeArgumentReference{value: Long(3).inner}
	_, updated, err := adapter.ReadMemberWithNamedArguments("Item", []runtime.NamedArgument{{
		Name: "Index", Value: Long(2).inner, Reference: reference,
	}})
	if err != nil { t.Fatalf("parameterized getter with ByRef: %v", err) }
	if len(updated) != 1 || updated[0].Reference != reference {
		t.Fatalf("updated getter arguments did not preserve reference: %#v", updated)
	}
}

func TestPublicHostAdapterRejectsNamedGetterArgumentsWithoutCapability(t *testing.T) {
	object := legacyPublicHostObject{HostObject: &testPublicHostObject{value: 7}}
	adapter := &publicHostAdapter{object: object}
	_, _, err := adapter.ReadMemberWithNamedArguments("Value", []runtime.NamedArgument{{Value: Long(1).inner}})
	if !errors.Is(err, ErrHostMemberNamedArgumentsUnsupported) {
		t.Fatalf("named getter error = %v; want ErrHostMemberNamedArgumentsUnsupported", err)
	}
}

type legacyPublicHostObject struct { HostObject }

func TestPublicObjectFactoryBridgesHostObjectIntoVBA(t *testing.T) {
	session := NewSession()
	var created []*testPublicHostObject
	if err := session.RegisterObjectFactory("ExternalWidget", func() (HostObject, error) {
		object := &testPublicHostObject{value: 40}
		created = append(created, object)
		return object, nil
	}); err != nil {
		t.Fatalf("register host factory: %v", err)
	}
	hostSource := `Public Function ReadHostValue() As Long
    Dim host As Object
    Set host = New ExternalWidget
    ReadHostValue = host.Value
End Function
Public Function CallHostMethod() As Long
    Dim host As Object
    Set host = New ExternalWidget
    CallHostMethod = host.Add(2)
End Function
Public Function ReadDefaultMember() As Long
    Dim host As Object
    Set host = New ExternalWidget
    ReadDefaultMember = host(2)
End Function
Public Sub WriteHostValue()
    Dim host As Object
    Set host = New ExternalWidget
    host.Value = 42
End Sub
Public Sub WriteDefaultMember()
    Dim host As Object
    Set host = New ExternalWidget
    host(0) = 55
End Sub`
	if err := session.RegisterClassModule("HostConsumer", hostSource); err != nil {
		t.Fatalf("register consumer class: %v", err)
	}
	consumer, err := session.NewObject("HostConsumer")
	if err != nil {
		t.Fatalf("create consumer: %v", err)
	}
	value, err := consumer.InvokeMember("ReadHostValue", nil)
	if err != nil {
		t.Fatalf("read host property from VBA: %v", err)
	}
	if got, err := value.Int64(); err != nil || got != 40 {
		t.Fatalf("host property value = %d, err = %v; want 40", got, err)
	}
	value, err = consumer.InvokeMember("CallHostMethod", nil)
	if err != nil {
		t.Fatalf("call host method from VBA: %v", err)
	}
	if got, err := value.Int64(); err != nil || got != 42 {
		t.Fatalf("host method result = %d, err = %v; want 42", got, err)
	}
	if _, err := consumer.InvokeMember("WriteHostValue", nil); err != nil {
		t.Fatalf("write host property from VBA: %v", err)
	}
	if got := created[len(created)-1].value; got != 42 {
		t.Fatalf("host property after VBA assignment = %d; want 42", got)
	}
	defaultResult, err := consumer.InvokeMember("ReadDefaultMember", nil)
	if err != nil {
		t.Fatalf("invoke host default member from VBA: %v", err)
	}
	if got, err := defaultResult.Int64(); err != nil || got != 42 {
		t.Fatalf("default member result = %d, err = %v; want 42", got, err)
	}
	if _, err := consumer.InvokeMember("WriteDefaultMember", nil); err != nil {
		t.Fatalf("assign host default member from VBA: %v", err)
	}
	if got := created[len(created)-1].value; got != 55 {
		t.Fatalf("host value after default-member assignment = %d; want 55", got)
	}
}

func TestPublicSessionRegistersStandardModuleAndPreservesByRef(t *testing.T) {
	session := NewSession()
	source := `Public Count As Long
Public Sub Add(ByRef target As Long, ByVal amount As Long)
    target = target + amount
End Sub
Public Function ReadCount() As Long
    ReadCount = Count
End Function`
	if err := session.RegisterModule("Numbers", source); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	reference, err := session.ReferenceModuleVariable("Numbers", "Count")
	if err != nil {
		t.Fatalf("reference module variable: %v", err)
	}
	if _, err := session.InvokePublicProcedure("Numbers", "Add", []ProcedureArgument{
		{Reference: reference},
		{Value: Long(7)},
	}); err != nil {
		t.Fatalf("invoke public ByRef procedure: %v", err)
	}
	result, err := session.InvokePublicProcedure("Numbers", "ReadCount", nil)
	if err != nil {
		t.Fatalf("read module variable: %v", err)
	}
	if got, err := result.Int64(); err != nil || got != 7 {
		t.Fatalf("module Count = %d, err = %v; want 7", got, err)
	}
}

func TestPublicSessionInvokesReferencedProjectProcedure(t *testing.T) {
	library := NewSession()
	if err := library.SetProjectIdentity("Example.Library"); err != nil {
		t.Fatalf("set library identity: %v", err)
	}
	if err := library.RegisterModule("Math", `Public Function Twice(ByVal value As Long) As Long
    Twice = value * 2
End Function`); err != nil {
		t.Fatalf("register library module: %v", err)
	}
	client := NewSession()
	if err := client.SetProjectIdentity("Example.Client"); err != nil {
		t.Fatalf("set client identity: %v", err)
	}
	if err := client.RegisterProjectReference("Lib", library); err != nil {
		t.Fatalf("register project reference: %v", err)
	}
	if err := client.RegisterModule("Caller", `Public Function ViaSource() As Long
    ViaSource = Lib.Math.Twice(21)
End Function`); err != nil {
		t.Fatalf("register caller module: %v", err)
	}
	sourceResult, err := client.InvokePublicProcedure("Caller", "ViaSource", nil)
	if err != nil {
		t.Fatalf("invoke source-level project-qualified call: %v", err)
	}
	if got, err := sourceResult.Int64(); err != nil || got != 42 {
		t.Fatalf("source-level project result = %d, err = %v; want 42", got, err)
	}
	result, err := client.InvokeReferencedPublicProcedure("Lib", "Math", "Twice", []ProcedureArgument{
		{Value: Long(21)},
	})
	if err != nil {
		t.Fatalf("invoke referenced procedure: %v", err)
	}
	if got, err := result.Int64(); err != nil || got != 42 {
		t.Fatalf("referenced result = %d, err = %v; want 42", got, err)
	}
}

func TestPublicSessionRejectsInvalidVariableReference(t *testing.T) {
	session := NewSession()
	if _, err := session.InvokePublicProcedure("Missing", "Run", []ProcedureArgument{{Reference: &VariableReference{}}}); err == nil {
		t.Fatal("expected invalid session/reference error")
	}
}

func TestPublicObjectValuePreservesVBAIdentity(t *testing.T) {
	host := &testPublicHostObject{value: 1}
	left := Object(host)
	right := Object(host)
	same, err := left.Is(right)
	if err != nil || !same {
		t.Fatalf("same host object identity = %v, err = %v; want true", same, err)
	}
	other, err := Object(&testPublicHostObject{value: 1}).Is(left)
	if err != nil || other {
		t.Fatalf("distinct host object identity = %v, err = %v; want false", other, err)
	}
	nothing, err := Nothing().Is(Nothing())
	if err != nil || !nothing {
		t.Fatalf("Nothing identity = %v, err = %v; want true", nothing, err)
	}
}

func TestPublicObjectFactoryRejectsTypedNil(t *testing.T) {
	session := NewSession()
	var object *testPublicHostObject
	if err := session.RegisterObjectFactory("NilWidget", func() (HostObject, error) {
		return object, nil
	}); err != nil {
		t.Fatalf("register nil host factory: %v", err)
	}
	if _, err := session.NewObject("NilWidget"); err == nil {
		t.Fatal("expected typed-nil factory result to be rejected")
	}
}


type publicHostByRefCell struct {
	value   int64
	identity string
	held    bool
	reads   int
	writes  int
}

func (r *publicHostByRefCell) Read() (Value, error) {
	if !r.held {
		return Value{}, fmt.Errorf("ByRef read occurred without invocation lease")
	}
	r.reads++
	return Long(int32(r.value)), nil
}

func (r *publicHostByRefCell) Write(value Value) error {
	if !r.held {
		return fmt.Errorf("ByRef write occurred without invocation lease")
	}
	number, err := value.Int64()
	if err != nil {
		return err
	}
	r.value = number
	r.writes++
	return nil
}

func (r *publicHostByRefCell) ArgumentReferenceIdentity() string { return r.identity }

func (r *publicHostByRefCell) AcquireArgumentLease() (func() error, error) {
	if r.held {
		return nil, fmt.Errorf("cell lease already held")
	}
	r.held = true
	return func() error {
		r.held = false
		return nil
	}, nil
}

func TestPublicSessionInvokesProcedureWithHostOwnedByRefAndLease(t *testing.T) {
	session := NewSession()
	source := `Public Sub Add(ByRef target As Long, ByVal amount As Long)
    target = target + amount
End Sub`
	if err := session.RegisterModule("HostCalls", source); err != nil {
		t.Fatalf("register module: %v", err)
	}

	cell := &publicHostByRefCell{value: 40, identity: "counter/value"}
	result, updated, err := session.InvokePublicProcedureWithHostArguments(
		"HostCalls",
		"Add",
		[]HostProcedureArgument{
			{Value: Long(40), Reference: cell},
			{Value: Long(2)},
		},
	)
	if err != nil {
		t.Fatalf("invoke with Host ByRef: %v", err)
	}
	if result.Kind() != EmptyValueKind {
		t.Fatalf("Sub result kind = %s; want Empty", result.Kind())
	}
	if cell.value != 42 {
		t.Fatalf("Host cell = %d; want 42", cell.value)
	}
	if cell.held {
		t.Fatal("Host lease remains held after invocation")
	}
	if cell.reads != 1 || cell.writes != 1 {
		t.Fatalf("Host reads/writes = %d/%d; want 1/1", cell.reads, cell.writes)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d; want 2", len(updated))
	}
	if got, err := updated[0].Value.Int64(); err != nil || got != 42 {
		t.Fatalf("updated ByRef value = %d, err = %v; want 42", got, err)
	}
}


type publicHostArrayCell struct {
	value Value
	metadata HostArrayArgumentMetadata
	reads int
	writes int
}

func (r *publicHostArrayCell) Read() (Value, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *publicHostArrayCell) Write(value Value) error {
	if value.Kind() != ArrayValueKind {
		return fmt.Errorf("Host array write received %s", value.Kind())
	}
	r.value = value.Clone()
	r.writes++
	bounds, err := value.ArrayBounds()
	if err != nil {
		return err
	}
	r.metadata.Bounds = bounds
	return nil
}

func (r *publicHostArrayCell) ArrayMetadata() (HostArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}

func TestPublicSessionInvokesProcedureWithHostOwnedArrayByRef(t *testing.T) {
	session := NewSession()
	source := `Public Sub SetFirst(ByRef values() As Long)
    values(0) = 9
End Sub`
	if err := session.RegisterModule("HostArrayCalls", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatalf("create Host array: %v", err)
	}
	cell := &publicHostArrayCell{
		value: initial,
		metadata: HostArrayArgumentMetadata{
			ElementDefault: Long(0),
			Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		},
	}
	_, updated, err := session.InvokePublicProcedureWithHostArguments(
		"HostArrayCalls",
		"SetFirst",
		[]HostProcedureArgument{{Value: initial, Reference: cell}},
	)
	if err != nil {
		t.Fatalf("invoke with Host array ByRef: %v", err)
	}
	first, err := cell.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read Host array element: %v", err)
	}
	if got, err := first.Int64(); err != nil || got != 9 {
		t.Fatalf("Host array first element = %d, err = %v; want 9", got, err)
	}
	if cell.reads != 1 || cell.writes != 1 {
		t.Fatalf("Host array reads/writes = %d/%d; want 1/1", cell.reads, cell.writes)
	}
	if len(updated) != 1 || updated[0].Value.Kind() != ArrayValueKind {
		t.Fatalf("updated Host array argument = %#v; want one Array value", updated)
	}
}


type publicVersionedHostArrayCell struct {
	identity string
	transaction string
	value Value
	metadata HostArrayArgumentMetadata
	version string
	snapshots int
	compares int
	failCASAt int
	leases int
	snapshotMetadataOverride *HostArrayArgumentMetadata
	snapshotValueOverride *Value
}

func (r *publicVersionedHostArrayCell) HostArgumentTransactionIdentity() string {
	if r.transaction != "" { return r.transaction }; return "tx:public-array:items"
}
func (r *publicVersionedHostArrayCell) AcquireArgumentLease() (func() error, error) {
	r.leases++
	return func() error { r.leases--; return nil }, nil
}
func (r *publicVersionedHostArrayCell) Read() (Value, error) {
	return r.value.Clone(), nil
}
func (r *publicVersionedHostArrayCell) Write(value Value) error {
	r.value = value.Clone()
	bounds, err := value.ArrayBounds()
	if err != nil { return err }
	r.metadata.Bounds = bounds
	return nil
}
func (r *publicVersionedHostArrayCell) ArrayMetadata() (HostArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}
func (r *publicVersionedHostArrayCell) ArgumentReferenceIdentity() string {
	if r.identity != "" { return r.identity }; return "public-array:items"
}
func (r *publicVersionedHostArrayCell) ArrayStorageIdentity() string { return r.ArgumentReferenceIdentity() }
func (r *publicVersionedHostArrayCell) ReadArrayWithMetadataAndVersion() (Value, HostArrayArgumentMetadata, string, error) {
	r.snapshots++
	metadata := r.metadata.Clone()
	if r.snapshotMetadataOverride != nil { metadata = r.snapshotMetadataOverride.Clone() }
	value := r.value.Clone()
	if r.snapshotValueOverride != nil { value = r.snapshotValueOverride.Clone() }
	return value, metadata, r.version, nil
}
func (r *publicVersionedHostArrayCell) CompareAndWriteArray(expected string, value Value, metadata HostArrayArgumentMetadata) (string, error) {
	r.compares++
	if r.failCASAt > 0 && r.compares == r.failCASAt {
		return r.version, ErrHostArrayVersionConflict
	}
	if expected != r.version {
		return r.version, fmt.Errorf("stale public array version")
	}
	r.value = value.Clone()
	r.metadata = metadata.Clone()
	r.version += "-next"
	return r.version, nil
}

func TestPublicSessionInvokesProcedureWithVersionedHostArrayByRef(t *testing.T) {
	session := NewSession()
	source := `Public Sub ResizeAndSet(ByRef values() As Long)
    ReDim Preserve values(-1 To 3)
    values(3) = 44
End Sub`
	if err := session.RegisterModule("VersionedHostArrayCalls", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	// ReDim Preserve may change only the final upper bound; the existing
	// lower bound must match the requested -1 To 3 bounds.
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: -1, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	cell := &publicVersionedHostArrayCell{
		value: initial,
		metadata: HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: -1, Upper: 1}}},
		version: "v1",
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"VersionedHostArrayCalls", "ResizeAndSet",
		[]HostProcedureArgument{{Value: initial, Reference: cell}},
	)
	if err != nil { t.Fatalf("invoke versioned Host array: %v", err) }
	if cell.snapshots != 1 || cell.compares != 1 {
		t.Fatalf("versioned array snapshot/CAS = %d/%d; want 1/1", cell.snapshots, cell.compares)
	}
	if cell.version != "v1-next" { t.Fatalf("version = %q; want v1-next", cell.version) }
	if cell.leases != 0 { t.Fatalf("Host array lease count after invocation = %d; want released", cell.leases) }
	bounds, err := cell.value.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 1 || bounds[0] != (ArrayBound{Lower: -1, Upper: 3}) {
		t.Fatalf("Host bounds = %#v; want [-1,3]", bounds)
	}
	got, err := cell.value.ArrayAt([]int64{3})
	if err != nil { t.Fatal(err) }
	if n, err := got.Int64(); err != nil || n != 44 {
		t.Fatalf("Host values(3) = %d, err=%v; want 44", n, err)
	}
}


type publicHostArrayAliasBase struct {
	cell *publicVersionedHostArrayCell
	transaction string
}
func (r *publicHostArrayAliasBase) Read() (Value, error) {
	return r.cell.Read()
}
func (r *publicHostArrayAliasBase) Write(value Value) error {
	return r.cell.Write(value)
}
func (r *publicHostArrayAliasBase) ArrayMetadata() (HostArrayArgumentMetadata, error) {
	return r.cell.ArrayMetadata()
}
func (r *publicHostArrayAliasBase) ArgumentReferenceIdentity() string {
	return "public-array:shared-alias"
}
func (r *publicHostArrayAliasBase) ArrayStorageIdentity() string {
	return "public-array:shared-alias"
}
func (r *publicHostArrayAliasBase) HostArgumentTransactionIdentity() string {
	if r.transaction != "" { return r.transaction }
	return "tx:public-array:shared-alias"
}

type publicHostArrayLeaseAlias struct {
	*publicHostArrayAliasBase
}
func (r *publicHostArrayLeaseAlias) AcquireArgumentLease() (func() error, error) {
	r.cell.leases++
	return func() error { r.cell.leases--; return nil }, nil
}

type publicVersionedHostArrayAlias struct {
	*publicHostArrayAliasBase
	forceConflict bool
}
func (r *publicVersionedHostArrayAlias) ReadArrayWithMetadataAndVersion() (Value, HostArrayArgumentMetadata, string, error) {
	return r.cell.ReadArrayWithMetadataAndVersion()
}
func (r *publicVersionedHostArrayAlias) CompareAndWriteArray(expected string, value Value, metadata HostArrayArgumentMetadata) (string, error) {
	if r.forceConflict { return r.cell.version, ErrHostArrayVersionConflict }
	return r.cell.CompareAndWriteArray(expected, value, metadata)
}

func TestPublicSessionComposesLeaseAndVersionedArrayAcrossAliasWrappers(t *testing.T) {
	session := NewSession()
	source := `Public Sub MutateAliases(ByRef first() As Long, ByRef second() As Long)
    ReDim Preserve first(0 To 2)
    first(2) = 44
    second(1) = 55
End Sub`
	if err := session.RegisterModule("HostArrayAliasCalls", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	cell := &publicVersionedHostArrayCell{
		value: initial,
		metadata: HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}},
		version: "alias-v1",
	}
	base := &publicHostArrayAliasBase{cell: cell}
	leaseAlias := &publicHostArrayLeaseAlias{publicHostArrayAliasBase: base}
	versionedAlias := &publicVersionedHostArrayAlias{publicHostArrayAliasBase: base}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"HostArrayAliasCalls", "MutateAliases",
		[]HostProcedureArgument{
			{Name: "first", Value: initial, Reference: leaseAlias},
			{Name: "second", Value: initial, Reference: versionedAlias},
		},
	)
	if err != nil { t.Fatalf("invoke with split Host array capabilities: %v", err) }
	if cell.leases != 0 { t.Fatalf("Host array alias lease count = %d; want released", cell.leases) }
	if cell.snapshots != 1 || cell.compares != 1 {
		t.Fatalf("versioned alias snapshot/CAS = %d/%d; want 1/1", cell.snapshots, cell.compares)
	}
	if cell.version != "alias-v1-next" { t.Fatalf("version = %q; want alias-v1-next", cell.version) }
	bounds, err := cell.value.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 1 || bounds[0] != (ArrayBound{Lower: 0, Upper: 2}) {
		t.Fatalf("shared Host bounds = %#v; want [0,2]", bounds)
	}
	for index, want := range map[int64]int64{1: 55, 2: 44} {
		value, err := cell.value.ArrayAt([]int64{index})
		if err != nil { t.Fatalf("read shared array index %d: %v", index, err) }
		if got, err := value.Int64(); err != nil || got != want {
			t.Fatalf("shared array index %d = %d, err=%v; want %d", index, got, err, want)
		}
	}
}


func TestPublicSessionRejectsMismatchedHostArrayAliasTransactions(t *testing.T) {
	session := NewSession()
	source := `Public Sub MutateAliases(ByRef first() As Long, ByRef second() As Long)
    first(0) = 77
    second(1) = 88
End Sub`
	if err := session.RegisterModule("HostArrayAliasMismatchCalls", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	cell := &publicVersionedHostArrayCell{
		value: initial,
		metadata: HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}},
		version: "mismatch-v1",
	}
	leaseBase := &publicHostArrayAliasBase{cell: cell}
	versionedBase := &publicHostArrayAliasBase{cell: cell, transaction: "tx:different-domain"}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"HostArrayAliasMismatchCalls", "MutateAliases",
		[]HostProcedureArgument{
			{Name: "first", Value: initial, Reference: &publicHostArrayLeaseAlias{publicHostArrayAliasBase: leaseBase}},
			{Name: "second", Value: initial, Reference: &publicVersionedHostArrayAlias{publicHostArrayAliasBase: versionedBase}},
		},
	)
	if err == nil || !strings.Contains(err.Error(), "same non-empty transaction identity") {
		t.Fatalf("mismatched transaction identities error = %v; want transaction identity rejection", err)
	}
	if cell.leases != 0 {
		t.Fatalf("lease count after rejected invocation = %d; want released", cell.leases)
	}
	if cell.snapshots != 0 || cell.compares != 0 {
		t.Fatalf("versioned array callbacks after transaction rejection = snapshot %d, CAS %d; want 0/0", cell.snapshots, cell.compares)
	}
}


func TestPublicSessionRejectsEmptyVersionedHostArrayToken(t *testing.T) {
	session := NewSession()
	source := `Public Sub Touch(ByRef values() As Long)
    values(0) = 12
End Sub`
	if err := session.RegisterModule("EmptyArrayTokenCalls", source); err != nil { t.Fatal(err) }
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	cell := &publicVersionedHostArrayCell{
		value: initial,
		metadata: HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}},
		version: "",
	}
	alias := &publicVersionedHostArrayAlias{publicHostArrayAliasBase: &publicHostArrayAliasBase{cell: cell}}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"EmptyArrayTokenCalls", "Touch",
		[]HostProcedureArgument{{Name: "values", Value: initial, Reference: alias}},
	)
	if !errors.Is(err, ErrHostArrayVersionTokenInvalid) {
		t.Fatalf("empty array token error = %v; want ErrHostArrayVersionTokenInvalid", err)
	}
	if cell.snapshots != 1 || cell.compares != 0 {
		t.Fatalf("empty token snapshot/CAS = %d/%d; want 1/0", cell.snapshots, cell.compares)
	}
}

func TestPublicSessionPreservesHostArrayVersionConflictSentinel(t *testing.T) {
	session := NewSession()
	source := `Public Sub Touch(ByRef values() As Long)
    values(0) = 12
End Sub`
	if err := session.RegisterModule("ArrayConflictCalls", source); err != nil { t.Fatal(err) }
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	cell := &publicVersionedHostArrayCell{
		value: initial,
		metadata: HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}},
		version: "conflict-v1",
	}
	alias := &publicVersionedHostArrayAlias{
		publicHostArrayAliasBase: &publicHostArrayAliasBase{cell: cell},
		forceConflict: true,
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"ArrayConflictCalls", "Touch",
		[]HostProcedureArgument{{Name: "values", Value: initial, Reference: alias}},
	)
	if !errors.Is(err, ErrHostArrayVersionConflict) {
		t.Fatalf("array CAS conflict error = %v; want ErrHostArrayVersionConflict", err)
	}
	if cell.compares != 0 || cell.value.Kind() != ArrayValueKind {
		t.Fatalf("failed CAS must not mutate through cell implementation; CAS calls=%d", cell.compares)
	}
	value, err := cell.value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if got, err := value.Int64(); err != nil || got != 0 {
		t.Fatalf("array value after CAS conflict = %d, err=%v; want unchanged 0", got, err)
	}
}


func TestPublicSessionRejectsHostArrayMetadataDriftBeforeExecution(t *testing.T) {
	session := NewSession()
	source := `Public Sub Touch(ByRef values() As Long)
    values(0) = 99
End Sub`
	if err := session.RegisterModule("ArrayMetadataDriftCalls", source); err != nil { t.Fatal(err) }
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	cell := &publicVersionedHostArrayCell{
		value: initial,
		metadata: HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}},
		version: "drift-v1",
		snapshotMetadataOverride: &HostArrayArgumentMetadata{
			ElementDefault: Long(0),
			Bounds: []ArrayBound{{Lower: 0, Upper: 2}},
		},
		snapshotValueOverride: func() *Value {
			snapshot, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 2}}, Long(0))
			if err != nil { t.Fatalf("create drifted snapshot: %v", err) }
			return &snapshot
		}(),
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"ArrayMetadataDriftCalls", "Touch",
		[]HostProcedureArgument{{Name: "values", Value: initial, Reference: cell}},
	)
	if err == nil || !strings.Contains(err.Error(), "metadata changed after declaration preflight") {
		t.Fatalf("metadata drift error = %v; want preflight/snapshot mismatch", err)
	}
	if cell.snapshots != 1 || cell.compares != 0 {
		t.Fatalf("metadata drift snapshot/CAS = %d/%d; want 1/0", cell.snapshots, cell.compares)
	}
	value, err := cell.value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if got, err := value.Int64(); err != nil || got != 0 {
		t.Fatalf("Host value after metadata drift = %d, err=%v; want unchanged 0", got, err)
	}
}


type publicFailingHostScalarCell struct {
	value Value
	writes int
	failAt int
}
func (r *publicFailingHostScalarCell) Read() (Value, error) { return r.value.Clone(), nil }
func (r *publicFailingHostScalarCell) Write(value Value) error {
	r.writes++
	if r.failAt == 0 || r.writes == r.failAt {
		return fmt.Errorf("simulated scalar Host write failure")
	}
	r.value = value.Clone()
	return nil
}

func TestPublicSessionCompensatesVersionedHostArrayWhenLaterScalarWriteFails(t *testing.T) {
	session := NewSession()
	source := `Public Sub Update(ByRef values() As Long, ByRef amount As Long)
    values(1) = 42
    amount = 99
End Sub`
	if err := session.RegisterModule("ArrayScalarCompensationCalls", source); err != nil { t.Fatal(err) }
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	originalMetadata := HostArrayArgumentMetadata{
		ElementDefault: Long(0),
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
	}
	arrayCell := &publicVersionedHostArrayCell{
		value: initial,
		metadata: originalMetadata.Clone(),
		version: "compensate-v1",
	}
	scalarCell := &publicFailingHostScalarCell{value: Long(7)}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"ArrayScalarCompensationCalls", "Update",
		[]HostProcedureArgument{
			{Name: "values", Value: initial, Reference: arrayCell},
			{Name: "amount", Value: Long(7), Reference: scalarCell},
		},
	)
	if err == nil || !strings.Contains(err.Error(), "simulated scalar Host write failure") {
		t.Fatalf("invocation error = %v; want scalar write failure", err)
	}
	if arrayCell.compares != 2 {
		t.Fatalf("array CAS count = %d; want forward write + compensation", arrayCell.compares)
	}
	if arrayCell.version != "compensate-v1-next-next" {
		t.Fatalf("array version after compensation = %q; want compensate-v1-next-next", arrayCell.version)
	}
	if !equalArrayArgumentMetadata(arrayCell.metadata, originalMetadata) {
		t.Fatalf("array metadata after compensation = %#v; want original %#v", arrayCell.metadata, originalMetadata)
	}
	got, err := arrayCell.value.ArrayAt([]int64{1})
	if err != nil { t.Fatal(err) }
	if n, err := got.Int64(); err != nil || n != 0 {
		t.Fatalf("array element after compensation = %d, err=%v; want original 0", n, err)
	}
	if scalarCell.writes != 2 {
		t.Fatalf("scalar failed write/compensation calls = %d; want 2", scalarCell.writes)
	}
	if arrayCell.leases != 0 {
		t.Fatalf("array lease count after compensation = %d; want released", arrayCell.leases)
	}
}

func equalArrayArgumentMetadata(left, right HostArrayArgumentMetadata) bool {
	if left.Fixed != right.Fixed || left.ElementTypeIdentity != right.ElementTypeIdentity ||
		left.ObjectTypeName != right.ObjectTypeName || left.ObjectTypeIdentity != right.ObjectTypeIdentity ||
		len(left.Bounds) != len(right.Bounds) {
		return false
	}
	for i := range left.Bounds { if left.Bounds[i] != right.Bounds[i] { return false } }
	leftDefault, leftErr := left.ElementDefault.Int64()
	rightDefault, rightErr := right.ElementDefault.Int64()
	return leftErr == nil && rightErr == nil && leftDefault == rightDefault
}


func TestPublicSessionReportsVersionedArrayCompensationConflict(t *testing.T) {
	session := NewSession()
	source := `Public Sub Update(ByRef values() As Long, ByRef amount As Long)
    values(1) = 42
    amount = 99
End Sub`
	if err := session.RegisterModule("ArrayCompensationConflictCalls", source); err != nil { t.Fatal(err) }
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	arrayCell := &publicVersionedHostArrayCell{
		value: initial,
		metadata: HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}},
		version: "compensate-conflict-v1",
		failCASAt: 2,
	}
	scalarCell := &publicFailingHostScalarCell{value: Long(7), failAt: 1}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"ArrayCompensationConflictCalls", "Update",
		[]HostProcedureArgument{
			{Name: "values", Value: initial, Reference: arrayCell},
			{Name: "amount", Value: Long(7), Reference: scalarCell},
		},
	)
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) {
		t.Fatalf("write-back error = %v; want *HostArgumentWriteError", err)
	}
	if !writeFailure.StorageMayBeInconsistent() {
		t.Fatalf("StorageMayBeInconsistent() = false; want true after failed compensation")
	}
	if !errors.Is(err, ErrHostArrayVersionConflict) {
		t.Fatalf("write-back error = %v; want compensation conflict sentinel", err)
	}
	if writeFailure.InputIndex != 2 {
		t.Fatalf("primary failing input index = %d; want 2", writeFailure.InputIndex)
	}
	if len(writeFailure.RollbackErrors) != 1 {
		t.Fatalf("rollback errors = %d; want 1", len(writeFailure.RollbackErrors))
	}
	if writeFailure.RollbackErrors[0].InputIndex != 1 {
		t.Fatalf("rollback error input index = %d; want 1", writeFailure.RollbackErrors[0].InputIndex)
	}
	if arrayCell.compares != 2 {
		t.Fatalf("array CAS attempts = %d; want forward commit + failed compensation", arrayCell.compares)
	}
	if arrayCell.version != "compensate-conflict-v1-next" {
		t.Fatalf("array version = %q; want forward commit retained", arrayCell.version)
	}
	if arrayCell.leases != 0 {
		t.Fatalf("array lease count = %d; want released", arrayCell.leases)
	}
}


func TestPublicSessionCompensatesEarlierArrayWhenLaterArrayCASConflicts(t *testing.T) {
	session := NewSession()
	source := `Public Sub Update(ByRef first() As Long, ByRef second() As Long)
    first(0) = 11
    second(0) = 22
End Sub`
	if err := session.RegisterModule("TwoArrayCompensationCalls", source); err != nil { t.Fatal(err) }
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	metadata := HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}}
	first := &publicVersionedHostArrayCell{
		identity: "array:first", transaction: "tx:first",
		value: initial.Clone(), metadata: metadata.Clone(), version: "first-v1",
	}
	second := &publicVersionedHostArrayCell{
		identity: "array:second", transaction: "tx:second",
		value: initial.Clone(), metadata: metadata.Clone(), version: "second-v1",
		failCASAt: 1,
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"TwoArrayCompensationCalls", "Update",
		[]HostProcedureArgument{
			{Name: "first", Value: initial, Reference: first},
			{Name: "second", Value: initial, Reference: second},
		},
	)
	if !errors.Is(err, ErrHostArrayVersionConflict) {
		t.Fatalf("invocation error = %v; want second-array CAS conflict", err)
	}
	if first.compares != 2 {
		t.Fatalf("first array CAS attempts = %d; want commit + reverse compensation", first.compares)
	}
	if second.compares != 1 {
		t.Fatalf("second array CAS attempts = %d; want failed commit only", second.compares)
	}
	if first.version != "first-v1-next-next" {
		t.Fatalf("first array version after compensation = %q; want first-v1-next-next", first.version)
	}
	if second.version != "second-v1" {
		t.Fatalf("second array version = %q; failed CAS must leave it unchanged", second.version)
	}
	for name, cell := range map[string]*publicVersionedHostArrayCell{"first": first, "second": second} {
		if cell.leases != 0 { t.Fatalf("%s array lease count = %d; want released", name, cell.leases) }
		value, err := cell.value.ArrayAt([]int64{0})
		if err != nil { t.Fatalf("%s array read: %v", name, err) }
		if got, err := value.Int64(); err != nil || got != 0 {
			t.Fatalf("%s array value after failed multi-array write = %d, err=%v; want original 0", name, got, err)
		}
		if !equalArrayArgumentMetadata(cell.metadata, metadata) {
			t.Fatalf("%s array metadata after rollback = %#v; want original %#v", name, cell.metadata, metadata)
		}
	}
}


func TestPublicSessionPreservesReverseOrderForMultipleArrayRollbackFailures(t *testing.T) {
	session := NewSession()
	source := `Public Sub Update(ByRef first() As Long, ByRef second() As Long, ByRef third() As Long)
    first(0) = 11
    second(0) = 22
    third(0) = 33
End Sub`
	if err := session.RegisterModule("MultipleArrayRollbackFailures", source); err != nil { t.Fatal(err) }
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	metadata := HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}}
	makeCell := func(id string, failAt int) *publicVersionedHostArrayCell {
		return &publicVersionedHostArrayCell{
			identity: "array:" + id, transaction: "tx:" + id,
			value: initial.Clone(), metadata: metadata.Clone(), version: id + "-v1",
			failCASAt: failAt,
		}
	}
	first, second, third := makeCell("first", 2), makeCell("second", 2), makeCell("third", 1)
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"MultipleArrayRollbackFailures", "Update",
		[]HostProcedureArgument{
			{Name: "first", Value: initial, Reference: first},
			{Name: "second", Value: initial, Reference: second},
			{Name: "third", Value: initial, Reference: third},
		},
	)
	var writeFailure *HostArgumentWriteError
	if !errors.As(err, &writeFailure) {
		t.Fatalf("invocation error = %v; want structured Host write error", err)
	}
	if len(writeFailure.RollbackErrors) != 2 {
		t.Fatalf("rollback error count = %d; want 2", len(writeFailure.RollbackErrors))
	}
	if got := []int{writeFailure.RollbackErrors[0].InputIndex, writeFailure.RollbackErrors[1].InputIndex}; got[0] != 2 || got[1] != 1 {
		t.Fatalf("rollback error input order = %v; want reverse commit order [2 1]", got)
	}
	if !writeFailure.StorageMayBeInconsistent() {
		t.Fatal("StorageMayBeInconsistent() = false; want true")
	}
	if first.compares != 2 || second.compares != 2 || third.compares != 1 {
		t.Fatalf("CAS counts first/second/third = %d/%d/%d; want 2/2/1", first.compares, second.compares, third.compares)
	}
	if first.leases != 0 || second.leases != 0 || third.leases != 0 {
		t.Fatalf("lease counts after failed rollback = %d/%d/%d; want 0/0/0", first.leases, second.leases, third.leases)
	}
}


type publicLeaseReleaseFailureCell struct {
	value Value
	releases int
}

func (r *publicLeaseReleaseFailureCell) Read() (Value, error) { return r.value.Clone(), nil }
func (r *publicLeaseReleaseFailureCell) Write(value Value) error {
	r.value = value.Clone()
	return nil
}
func (r *publicLeaseReleaseFailureCell) AcquireArgumentLease() (func() error, error) {
	return func() error {
		r.releases++
		return errors.New("simulated Host lease release failure")
	}, nil
}

func TestPublicSessionExposesHostLeaseReleaseError(t *testing.T) {
	session := NewSession()
	source := `Public Sub Increment(ByRef amount As Long)
    amount = amount + 1
End Sub`
	if err := session.RegisterModule("LeaseReleaseErrorCalls", source); err != nil { t.Fatal(err) }
	cell := &publicLeaseReleaseFailureCell{value: Long(8)}
	_, _, err := session.InvokePublicProcedureWithHostArguments(
		"LeaseReleaseErrorCalls", "Increment",
		[]HostProcedureArgument{{Name: "amount", Value: Long(8), Reference: cell}},
	)
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) {
		t.Fatalf("invocation error = %v; want *HostArgumentLeaseReleaseError", err)
	}
	if !releaseErr.WritesCommitted {
		t.Fatal("WritesCommitted = false; want true because Host write completed before lease release")
	}
	if cell.releases != 1 {
		t.Fatalf("lease release count = %d; want 1", cell.releases)
	}
	if got, valueErr := cell.value.Int64(); valueErr != nil || got != 9 {
		t.Fatalf("Host value after release failure = %d, err=%v; want committed value 9", got, valueErr)
	}
}


type publicLeaseAcquireFailureCell struct {
	value Value
	identity string
	events *[]string
	acquireErr error
	releaseErr error
	partialCleanup bool
	reads int
	writes int
}

func (r *publicLeaseAcquireFailureCell) Read() (Value, error) {
	r.reads++
	return r.value.Clone(), nil
}
func (r *publicLeaseAcquireFailureCell) Write(value Value) error {
	r.writes++
	r.value = value.Clone()
	return nil
}
func (r *publicLeaseAcquireFailureCell) ArgumentReferenceIdentity() string { return r.identity }
func (r *publicLeaseAcquireFailureCell) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:"+r.identity)
	if r.acquireErr != nil {
		if !r.partialCleanup {
			return nil, r.acquireErr
		}
		return func() error {
			*r.events = append(*r.events, "partial-cleanup:"+r.identity)
			return r.releaseErr
		}, r.acquireErr
	}
	return func() error {
		*r.events = append(*r.events, "release:"+r.identity)
		return r.releaseErr
	}, nil
}

func TestPublicSessionCleansUpEarlierLeasesWhenLaterAcquisitionFails(t *testing.T) {
	session := NewSession()
	source := `Public Sub Update(ByRef first As Long, ByRef second As Long)
    first = first + 1
    second = second + 1
End Sub`
	if err := session.RegisterModule("LeaseAcquireFailureCalls", source); err != nil {
		t.Fatal(err)
	}
	var events []string
	first := &publicLeaseAcquireFailureCell{
		value: Long(1), identity: "a:first", events: &events,
	}
	acquireFailure := errors.New("second lease acquisition failed")
	cleanupFailure := errors.New("partial second lease cleanup failed")
	second := &publicLeaseAcquireFailureCell{
		value: Long(2), identity: "b:second", events: &events,
		acquireErr: acquireFailure, releaseErr: cleanupFailure, partialCleanup: true,
	}

	_, _, err := session.InvokePublicProcedureWithHostArguments(
		"LeaseAcquireFailureCalls", "Update",
		[]HostProcedureArgument{
			{Name: "first", Value: Long(1), Reference: first},
			{Name: "second", Value: Long(2), Reference: second},
		},
	)
	var acquireErr *HostArgumentLeaseAcquireError
	if !errors.As(err, &acquireErr) {
		t.Fatalf("invocation error = %v; want *HostArgumentLeaseAcquireError", err)
	}
	if !errors.Is(err, acquireFailure) {
		t.Fatalf("invocation error %v does not preserve acquisition failure", err)
	}
	if !errors.Is(err, cleanupFailure) {
		t.Fatalf("invocation error %v does not preserve partial cleanup failure", err)
	}
	wantEvents := []string{"acquire:a:first", "acquire:b:second", "partial-cleanup:b:second", "release:a:first"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("lease lifecycle events = %#v; want %#v", events, wantEvents)
	}
	if first.reads != 0 || second.reads != 0 || first.writes != 0 || second.writes != 0 {
		t.Fatalf("Host callbacks occurred after lease acquisition failed: first reads/writes=%d/%d, second=%d/%d",
			first.reads, first.writes, second.reads, second.writes)
	}
}

type publicLeaseAcquirePanicCell struct {
	value Value
	identity string
	acquires int
	releases int
	panicValue any
	releaseErr error
}

func (r *publicLeaseAcquirePanicCell) Read() (Value, error) { return r.value.Clone(), nil }
func (r *publicLeaseAcquirePanicCell) Write(value Value) error {
	r.value = value.Clone()
	return nil
}
func (r *publicLeaseAcquirePanicCell) ArgumentReferenceIdentity() string { return r.identity }
func (r *publicLeaseAcquirePanicCell) AcquireArgumentLease() (func() error, error) {
	r.acquires++
	if r.panicValue != nil {
		panic(r.panicValue)
	}
	return func() error {
		r.releases++
		return r.releaseErr
	}, nil
}

func TestPublicSessionExposesLeaseAcquisitionPanicAndEarlierCleanupFailure(t *testing.T) {
	session := NewSession()
	source := `Public Sub Update(ByRef first As Long, ByRef second As Long)
    first = first + 1
    second = second + 1
End Sub`
	if err := session.RegisterModule("PublicLeaseAcquirePanic", source); err != nil {
		t.Fatal(err)
	}
	cleanupFailure := errors.New("public first lease cleanup failed")
	acquirePanic := errors.New("public second lease acquisition panicked")
	first := &publicLeaseAcquirePanicCell{
		value: Long(1), identity: "a:first", releaseErr: cleanupFailure,
	}
	second := &publicLeaseAcquirePanicCell{
		value: Long(2), identity: "z:second", panicValue: acquirePanic,
	}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _, _ = session.InvokePublicProcedureWithHostArguments(
			"PublicLeaseAcquirePanic", "Update",
			[]HostProcedureArgument{
				{Name: "first", Value: Long(1), Reference: first},
				{Name: "second", Value: Long(2), Reference: second},
			},
		)
	}()
	panicErr, ok := recovered.(*HostArgumentLeaseAcquirePanicError)
	if !ok {
		t.Fatalf("recovered panic = %T (%v); want public HostArgumentLeaseAcquirePanicError", recovered, recovered)
	}
	if panicErr.Key != "z:second" {
		t.Fatalf("panic key = %q; want public Host identity z:second", panicErr.Key)
	}
	if !errors.Is(panicErr, acquirePanic) {
		t.Fatalf("panic error chain does not preserve acquisition panic %q: %v", acquirePanic, panicErr)
	}
	if !errors.Is(panicErr.CleanupError, cleanupFailure) {
		t.Fatalf("cleanup error = %v; want earlier lease release failure", panicErr.CleanupError)
	}
	if first.acquires != 1 || first.releases != 1 || second.acquires != 1 {
		t.Fatalf("lease acquire/release counts = first %d/%d, second %d; want 1/1 and 1",
			first.acquires, first.releases, second.acquires)
	}
}

type publicPanickingHostIdentityCell struct {
	value Value
	panicValue error
	identityCalls int
	reads int
	writes int
}

func (r *publicPanickingHostIdentityCell) Read() (Value, error) {
	r.reads++
	return r.value.Clone(), nil
}
func (r *publicPanickingHostIdentityCell) Write(value Value) error {
	r.writes++
	r.value = value.Clone()
	return nil
}
func (r *publicPanickingHostIdentityCell) ArgumentReferenceIdentity() string {
	r.identityCalls++
	panic(r.panicValue)
}

func TestPublicSessionExposesHostIdentityCapabilityPanic(t *testing.T) {
	session := NewSession()
	source := `Public Sub Update(ByRef amount As Long)
    amount = amount + 1
End Sub`
	if err := session.RegisterModule("PublicIdentityCapabilityPanic", source); err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("public identity callback panic")
	cell := &publicPanickingHostIdentityCell{value: Long(5), panicValue: panicCause}
	_, _, err := session.InvokePublicProcedureWithHostArguments(
		"PublicIdentityCapabilityPanic", "Update",
		[]HostProcedureArgument{{Name: "amount", Value: Long(5), Reference: cell}},
	)
	var capabilityErr *HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityErr) {
		t.Fatalf("invocation error = %T (%v); want public HostArgumentCapabilityPanicError", err, err)
	}
	if capabilityErr.Capability != "identity" || !errors.Is(err, panicCause) {
		t.Fatalf("capability panic = %#v; want identity capability and original panic cause", capabilityErr)
	}
	if cell.identityCalls != 1 || cell.reads != 0 || cell.writes != 0 {
		t.Fatalf("Host callback counts identity/read/write = %d/%d/%d; want 1/0/0",
			cell.identityCalls, cell.reads, cell.writes)
	}
}

type publicPanickingTransactionIdentityAlias struct {
	*publicHostArrayLeaseAlias
	panicValue error
	calls int
}

func (r *publicPanickingTransactionIdentityAlias) HostArgumentTransactionIdentity() string {
	r.calls++
	panic(r.panicValue)
}

type publicNilReleaseArrayLeaseAlias struct {
	*publicHostArrayLeaseAlias
	calls int
}

func (r *publicNilReleaseArrayLeaseAlias) AcquireArgumentLease() (func() error, error) {
	r.calls++
	return nil, nil
}

func TestPublicSessionExposesTransactionIdentityCallbackPanicBeforeLeaseOrSnapshot(t *testing.T) {
	session := NewSession()
	source := `Public Sub MutateAliases(ByRef first() As Long, ByRef second() As Long)
    first(0) = 77
    second(1) = 88
End Sub`
	if err := session.RegisterModule("TransactionIdentityPanicCalls", source); err != nil {
		t.Fatal(err)
	}
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	cell := &publicVersionedHostArrayCell{
		value: initial,
		metadata: HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}},
		version: "panic-v1",
	}
	base := &publicHostArrayAliasBase{cell: cell}
	panicCause := errors.New("public transaction identity callback panic")
	leaseAlias := &publicPanickingTransactionIdentityAlias{
		publicHostArrayLeaseAlias: &publicHostArrayLeaseAlias{publicHostArrayAliasBase: base},
		panicValue: panicCause,
	}
	versionedAlias := &publicVersionedHostArrayAlias{publicHostArrayAliasBase: base}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"TransactionIdentityPanicCalls", "MutateAliases",
		[]HostProcedureArgument{
			{Name: "first", Value: initial, Reference: leaseAlias},
			{Name: "second", Value: initial, Reference: versionedAlias},
		},
	)
	var capabilityErr *HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityErr) {
		t.Fatalf("invocation error = %T (%v); want HostArgumentCapabilityPanicError", err, err)
	}
	if capabilityErr.Capability != "transaction identity" || !errors.Is(err, panicCause) {
		t.Fatalf("capability error = %#v; want transaction identity and original panic cause", capabilityErr)
	}
	if leaseAlias.calls != 1 || cell.leases != 0 || cell.snapshots != 0 || cell.compares != 0 {
		t.Fatalf("callback/side-effect counts = identity %d, leases %d, snapshots %d, CAS %d; want 1/0/0/0",
			leaseAlias.calls, cell.leases, cell.snapshots, cell.compares)
	}
}

func TestPublicSessionRejectsNilHostLeaseReleaseCallback(t *testing.T) {
	session := NewSession()
	source := `Public Sub Touch(ByRef values() As Long)
    values(0) = 12
End Sub`
	if err := session.RegisterModule("NilHostLeaseRelease", source); err != nil {
		t.Fatal(err)
	}
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	cell := &publicVersionedHostArrayCell{
		value: initial,
		metadata: HostArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}},
		version: "nil-release-v1",
	}
	leaseAlias := &publicNilReleaseArrayLeaseAlias{
		publicHostArrayLeaseAlias: &publicHostArrayLeaseAlias{
			publicHostArrayAliasBase: &publicHostArrayAliasBase{cell: cell},
		},
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"NilHostLeaseRelease", "Touch",
		[]HostProcedureArgument{{Name: "values", Value: initial, Reference: leaseAlias}},
	)
	var acquireErr *HostArgumentLeaseAcquireError
	if !errors.As(err, &acquireErr) {
		t.Fatalf("invocation error = %T (%v); want HostArgumentLeaseAcquireError", err, err)
	}
	if acquireErr.Key == "" || !strings.Contains(err.Error(), "nil release function") {
		t.Fatalf("lease acquisition error = %#v (%v); want nil release diagnostic", acquireErr, err)
	}
	if leaseAlias.calls != 1 || cell.leases != 0 || cell.snapshots != 0 || cell.compares != 0 {
		t.Fatalf("callback/side-effect counts = acquire %d, leases %d, snapshots %d, CAS %d; want 1/0/0/0",
			leaseAlias.calls, cell.leases, cell.snapshots, cell.compares)
	}
}


func TestPublicSessionRecordsLastDllErrorForVBAAndClearResetsIt(t *testing.T) {
	first := NewSession()
	second := NewSession()

	if err := first.RecordLastDllError(5); err != nil {
		t.Fatalf("record LastDllError: %v", err)
	}
	if err := first.RecordLastDllError(-2147024891); err != nil {
		t.Fatalf("record signed LastDllError: %v", err)
	}
	for _, session := range []*Session{first, second} {
		if err := session.RegisterModule("ErrProbe", `Public Function ReadLastDllError() As Long
    ReadLastDllError = Err.LastDllError
End Function
Public Sub ClearErr()
    Err.Clear
End Sub`); err != nil {
			t.Fatalf("register Err probe: %v", err)
		}
	}
	for session, want := range map[*Session]int64{first: -2147024891, second: 0} {
		value, err := session.InvokePublicProcedure("ErrProbe", "ReadLastDllError", nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("Err.LastDllError = %d, %v; want %d", got, err, want)
		}
	}
	if _, err := first.InvokePublicProcedure("ErrProbe", "ClearErr", nil); err != nil {
		t.Fatalf("Err.Clear: %v", err)
	}
	value, err := first.InvokePublicProcedure("ErrProbe", "ReadLastDllError", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("Err.LastDllError after Clear = %d, want 0", got)
	}
}

func TestPublicSessionRecordLastDllErrorRejectsNilSession(t *testing.T) {
	var session *Session
	if err := session.RecordLastDllError(5); err == nil {
		t.Fatal("expected nil Session error")
	}
}


type outcomePublicHostObject struct {
	*testPublicHostObject
	committed bool
	writeErr error
	setCalls int
	lastValue Value
}

func (o *outcomePublicHostObject) SetMemberWithOutcome(name string, value Value) (bool, error) {
	o.setCalls++
	o.lastValue = value.Clone()
	return o.committed, o.writeErr
}

func TestPublicHostAdapterPreservesOptionalPropertySetOutcome(t *testing.T) {
	writeErr := errors.New("public Host Set published before failure")
	host := &outcomePublicHostObject{
		testPublicHostObject: &testPublicHostObject{},
		committed: true,
		writeErr: writeErr,
	}
	value := Object(host)
	object, err := value.inner.Object()
	if err != nil {
		t.Fatal(err)
	}
	writer, ok := object.(runtime.MemberSetWriterWithOutcome)
	if !ok {
		t.Fatal("public adapter masked HostMemberSetOutcome")
	}
	committed, err := writer.SetMemberWithOutcome("Child", runtime.Nothing())
	if !committed || !errors.Is(err, writeErr) {
		t.Fatalf("SetMemberWithOutcome = (%v, %v), want (true, original error)", committed, err)
	}
	if host.setCalls != 1 || host.lastValue.Kind() != NothingValueKind {
		t.Fatalf("Host Set calls/value = %d/%s, want 1/Nothing", host.setCalls, host.lastValue.Kind())
	}
}

func TestPublicHostAdapterDoesNotAdvertiseMissingSetOutcome(t *testing.T) {
	value := Object(&testPublicHostObject{})
	object, err := value.inner.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object.(runtime.MemberSetWriterWithOutcome); ok {
		t.Fatal("legacy public HostObject unexpectedly advertises outcome-aware Property Set")
	}
}


type indexedAndDefaultOutcomePublicHost struct {
	*testPublicHostObject
	indexedCommitted bool
	defaultCommitted bool
	writeErr error
	indexedCalls int
	defaultCalls int
	lastIndexed []CallArgument
	lastDefault []CallArgument
}

func (o *indexedAndDefaultOutcomePublicHost) SetMemberWithNamedArgumentsWithOutcome(name string, arguments []CallArgument, value Value) (bool, error) {
	o.indexedCalls++
	o.lastIndexed = append(append([]CallArgument(nil), arguments...), CallArgument{Value: value.Clone()})
	return o.indexedCommitted, o.writeErr
}

func (o *indexedAndDefaultOutcomePublicHost) SetDefaultWithArgumentsWithOutcome(arguments []CallArgument, value Value) (bool, error) {
	o.defaultCalls++
	o.lastDefault = append(append([]CallArgument(nil), arguments...), CallArgument{Value: value.Clone()})
	return o.defaultCommitted, o.writeErr
}

func TestPublicHostAdapterPreservesIndexedAndDefaultSetOutcomes(t *testing.T) {
	writeErr := errors.New("indexed/default property published before failure")
	host := &indexedAndDefaultOutcomePublicHost{
		testPublicHostObject: &testPublicHostObject{},
		indexedCommitted: true,
		defaultCommitted: false,
		writeErr: writeErr,
	}
	objectValue := Object(host)
	object, err := objectValue.inner.Object()
	if err != nil { t.Fatal(err) }

	positional, ok := object.(runtime.IndexedMemberSetWriterWithOutcome)
	if !ok { t.Fatal("public adapter did not expose indexed lvalue outcome capability") }
	committed, err := positional.SetMemberWithArgumentsWithOutcome("Item", []runtime.Variant{Long(2).inner}, String("positional").inner)
	if !committed || !errors.Is(err, writeErr) {
		t.Fatalf("positional indexed outcome=(%v,%v), want (true, original error)", committed, err)
	}
	if host.indexedCalls != 1 || len(host.lastIndexed) != 2 || host.lastIndexed[0].Name != "" {
		t.Fatalf("positional indexed arguments not preserved: calls=%d args=%#v", host.indexedCalls, host.lastIndexed)
	}

	indexed, ok := object.(runtime.NamedIndexedMemberSetWriterWithOutcome)
	if !ok { t.Fatal("public adapter masked indexed outcome capability") }
	committed, err = indexed.SetMemberWithNamedArgumentsWithOutcome("Item", []runtime.NamedArgument{
		{Name: "Index", Value: Long(3).inner},
	}, String("child").inner)
	if !committed || !errors.Is(err, writeErr) {
		t.Fatalf("indexed outcome=(%v,%v), want (true, original error)", committed, err)
	}
	if host.indexedCalls != 2 || len(host.lastIndexed) != 2 ||
		host.lastIndexed[0].Name != "Index" || host.lastIndexed[1].Value.Kind() != StringValueKind {
		t.Fatalf("indexed arguments not preserved: calls=%d args=%#v", host.indexedCalls, host.lastIndexed)
	}

	defaultWriter, ok := object.(runtime.DefaultMemberSetWriterWithOutcome)
	if !ok { t.Fatal("public adapter masked default-member outcome capability") }
	committed, err = defaultWriter.SetDefaultWithArgumentsWithOutcome([]runtime.Variant{Long(4).inner}, Nothing().inner)
	if committed || !errors.Is(err, writeErr) {
		t.Fatalf("default outcome=(%v,%v), want (false, original error)", committed, err)
	}
	if host.defaultCalls != 1 || len(host.lastDefault) != 2 ||
		host.lastDefault[0].Value.Kind() != LongValueKind || host.lastDefault[1].Value.Kind() != NothingValueKind {
		t.Fatalf("default arguments not preserved: calls=%d args=%#v", host.defaultCalls, host.lastDefault)
	}
}

func TestPublicHostAdapterDoesNotAdvertiseAbsentIndexedOrDefaultOutcome(t *testing.T) {
	objectValue := Object(&testPublicHostObject{})
	object, err := objectValue.inner.Object()
	if err != nil { t.Fatal(err) }
	if _, ok := object.(runtime.NamedIndexedMemberSetWriterWithOutcome); ok {
		t.Fatal("legacy public HostObject unexpectedly advertises indexed outcome support")
	}
	if _, ok := object.(runtime.DefaultMemberSetWriterWithOutcome); ok {
		t.Fatal("legacy public HostObject unexpectedly advertises default outcome support")
	}
}


func TestPublicClassObjectExposesHostByRefRecoveryManager(t *testing.T) {
	session := NewSession()
	source := `Public Sub Touch(ByRef value As Long)
    value = value + 1
End Sub`
	if err := session.RegisterClassModule("RecoverySurface", source); err != nil {
		t.Fatalf("register class: %v", err)
	}
	object, err := session.NewObject("RecoverySurface")
	if err != nil {
		t.Fatalf("create class object: %v", err)
	}
	manager, ok := object.(HostByRefRecoveryManager)
	if !ok {
		t.Fatalf("class object %T does not expose HostByRefRecoveryManager", object)
	}
	if got := manager.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("initial pending compensation count = %d, want 0", got)
	}
	if tasks := manager.HostByRefCompensationTasks(); len(tasks) != 0 {
		t.Fatalf("initial task snapshot = %+v, want empty", tasks)
	}
	// Exercise the queue-statistics capability through the public class wrapper.
	_ = manager.HostByRefCompensationQueueStats()
	if err := manager.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry with empty queue: %v", err)
	}
	if err := manager.RetryHostByRefCompensationTask(99); !errors.Is(err, ErrHostByRefCompensationTaskNotFound) {
		t.Fatalf("targeted retry on empty queue = %v, want task-not-found", err)
	}
}

func TestPublicHostObjectReportsUnsupportedByRefRecovery(t *testing.T) {
	object := &hostObject{inner: &publicHostAdapter{object: &testPublicHostObject{}}}
	manager, ok := any(object).(HostByRefRecoveryManager)
	if !ok {
		t.Fatal("public HostObject wrapper does not implement recovery manager capability")
	}
	if err := manager.RetryHostByRefCompensation(); !errors.Is(err, ErrHostByRefRecoveryUnsupported) {
		t.Fatalf("retry error = %v, want ErrHostByRefRecoveryUnsupported", err)
	}
	if err := manager.RetryHostByRefCompensationTask(7); !errors.Is(err, ErrHostByRefRecoveryUnsupported) {
		t.Fatalf("targeted retry error = %v, want ErrHostByRefRecoveryUnsupported", err)
	}
}


func TestPublicSessionExposesContextWideHostByRefRecovery(t *testing.T) {
	session := NewSession()
	stats := session.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 0 || stats.Queue.Total != 0 {
		t.Fatalf("initial session recovery stats = %+v, want empty", stats)
	}
	if err := session.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry empty session recovery queues: %v", err)
	}
	var nilSession *Session
	if err := nilSession.RetryHostByRefCompensations(); err == nil {
		t.Fatal("nil Session recovery retry unexpectedly succeeded")
	}
}


func TestPublicSessionCloseIsIdempotentAndRejectsFurtherExecution(t *testing.T) {
	session := NewSession()
	if err := session.RegisterModule("Lifecycle", "Public Sub Ready()\nEnd Sub"); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("second Close should be idempotent: %v", err)
	}
	if err := session.RegisterModule("AfterClose", "Public Sub Ready()\nEnd Sub"); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("RegisterModule after Close = %v, want ErrSessionClosed", err)
	}
	if err := session.RetryHostByRefCompensations(); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("recovery after completed Close = %v, want ErrSessionClosed", err)
	}
	var nilSession *Session
	if err := nilSession.Close(); err == nil {
		t.Fatal("nil Session Close unexpectedly succeeded")
	}
}

func TestHostArgumentTransactionCallbacksConvertPanicsToErrors(t *testing.T) {
	panicCause := errors.New("injected transaction callback panic")
	stageCases := []struct {
		name string
		callback HostArgumentTransactionStageFunc
	}{
		{name: "error panic", callback: func(context.Context) (HostArgumentTransactionPublishFunc, error) { panic(panicCause) }},
		{name: "nil panic", callback: func(context.Context) (HostArgumentTransactionPublishFunc, error) { panic(nil) }},
	}
	for _, tc := range stageCases {
		t.Run("stage/"+tc.name, func(t *testing.T) {
			publish, err := callHostArgumentTransactionStage(tc.callback, context.Background())
			if err == nil || publish != nil {
				t.Fatalf("stage panic result = (%v, %v), want nil publisher and error", publish, err)
			}
			if tc.name == "error panic" && !strings.Contains(err.Error(), panicCause.Error()) {
				t.Fatalf("stage panic error = %v, want original panic payload", err)
			}
		})
	}
	publishCases := []struct {
		name string
		callback HostArgumentTransactionPublishFunc
	}{
		{name: "error panic", callback: func(context.Context) (string, error) { panic(panicCause) }},
		{name: "nil panic", callback: func(context.Context) (string, error) { panic(nil) }},
	}
	for _, tc := range publishCases {
		t.Run("publish/"+tc.name, func(t *testing.T) {
			token, err := callHostArgumentTransactionPublish(tc.callback, context.Background())
			if err == nil || token != "" {
				t.Fatalf("publish panic result = (%q, %v), want empty token and error", token, err)
			}
			if tc.name == "error panic" && !strings.Contains(err.Error(), panicCause.Error()) {
				t.Fatalf("publish panic error = %v, want original panic payload", err)
			}
		})
	}
}


// TestHostArgumentTransactionLegacyPanicNilHelper runs in a subprocess with
// GODEBUG=panicnil=1 so the recovery wrappers are exercised when recover()
// returns nil for panic(nil), as on legacy Go runtime behavior.
func TestHostArgumentTransactionLegacyPanicNilHelper(t *testing.T) {
	if os.Getenv("GOVBA_LEGACY_PANICNIL_HELPER") != "1" {
		return
	}
	_, stageErr := callHostArgumentTransactionStage(func(context.Context) (HostArgumentTransactionPublishFunc, error) {
		panic(nil)
	}, context.Background())
	if stageErr == nil {
		t.Fatal("stage panic(nil) was not converted to an error")
	}
	_, publishErr := callHostArgumentTransactionPublish(func(context.Context) (string, error) {
		panic(nil)
	}, context.Background())
	if publishErr == nil {
		t.Fatal("publish panic(nil) was not converted to an error")
	}
}

func TestHostArgumentTransactionCallbacksRecoverLegacyNilPanics(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHostArgumentTransactionLegacyPanicNilHelper$")
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "GODEBUG=") || strings.HasPrefix(entry, "GOVBA_LEGACY_PANICNIL_HELPER=") {
			continue
		}
		env = append(env, entry)
	}
	cmd.Env = append(env, "GODEBUG=panicnil=1", "GOVBA_LEGACY_PANICNIL_HELPER=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("legacy panicnil subprocess failed: %v\n%s", err, output)
	}
}


// TestFileHostArgumentTransactionRegistryCanonicalizesSymlinkedPaths ensures
// directory and file symlink aliases share one process-local lock, preventing
// concurrent snapshot writers from bypassing each other's serialization.
func TestFileHostArgumentTransactionRegistryCanonicalizesSymlinkedPaths(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("symlink creation may require platform privileges on Windows")
	}
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	aliasDir := filepath.Join(root, "alias")
	if err := os.Mkdir(realDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, aliasDir); err != nil {
		t.Fatal(err)
	}
	registryPath := filepath.Join(realDir, "registry.json")
	first, err := OpenFileHostArgumentTransactionOperationRegistry(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	second, err := OpenFileHostArgumentTransactionOperationRegistry(filepath.Join(aliasDir, "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	if first.lock != second.lock {
		t.Fatal("directory symlink alias selected a different registry lock")
	}

	// Existing file symlinks must resolve to the same canonical lock key too.
	fileAlias := filepath.Join(root, "registry-alias.json")
	if err := os.Symlink(registryPath, fileAlias); err != nil {
		t.Fatal(err)
	}
	third, err := OpenFileHostArgumentTransactionOperationRegistry(fileAlias)
	if err != nil {
		t.Fatal(err)
	}
	if first.lock != third.lock {
		t.Fatal("file symlink alias selected a different registry lock")
	}
}

// TestHostArgumentTransactionWALCanonicalizesSymlinkedPaths keeps WAL writer
// leases and process-local serialization keyed by the underlying journal path.
func TestHostArgumentTransactionWALCanonicalizesSymlinkedPaths(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("symlink creation may require platform privileges on Windows")
	}
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	aliasDir := filepath.Join(root, "alias")
	if err := os.Mkdir(realDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, aliasDir); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(realDir, "operations.wal")
	first, err := OpenHostArgumentTransactionRegistryWAL(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := OpenHostArgumentTransactionRegistryWAL(filepath.Join(aliasDir, "operations.wal"))
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if first.lock != second.lock {
		t.Fatal("directory symlink alias selected a different WAL lock")
	}
	if first.writerLease != second.writerLease {
		t.Fatal("directory symlink alias acquired a different WAL writer lease")
	}

	// Once the journal exists, an alias to the file itself must resolve to the
	// same canonical path and share the already-held writer lease.
	fileAlias := filepath.Join(root, "operations-alias.wal")
	if err := os.Symlink(walPath, fileAlias); err != nil {
		t.Fatal(err)
	}
	third, err := OpenHostArgumentTransactionRegistryWAL(fileAlias)
	if err != nil {
		t.Fatal(err)
	}
	defer third.Close()
	if first.lock != third.lock {
		t.Fatal("file symlink alias selected a different WAL lock")
	}
	if first.writerLease != third.writerLease {
		t.Fatal("file symlink alias acquired a different WAL writer lease")
	}
}
