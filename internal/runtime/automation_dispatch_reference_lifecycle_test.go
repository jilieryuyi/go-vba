package runtime

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Source: internal/runtime/automation_dispatch_reference_lifecycle_test.go
// A native adapter may invalidate an invocation-scoped reference as soon as
// Invoke returns. WriteBack must revalidate the scope before touching caller
// storage, rather than relying only on the validation performed by Bind.
func TestAutomationDispatchReferenceSetRejectsExpiredScopeBeforeWriteBack(t *testing.T) {
	storage := Long(17)
	reference := &lifecycleAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{
			identity: "invoke-scoped-cell", value: &storage,
		},
		valid: true,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "value", ByReference: true, Reference: reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil {
		t.Fatalf("bind live invocation reference: %v", err)
	}
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil {
		t.Fatalf("stage native result: %v", err)
	}

	// Simulate the adapter's invocation scope ending before write-back begins.
	reference.valid = false
	err = set.WriteBack()
	if err == nil || !strings.Contains(err.Error(), "reference is no longer valid") {
		t.Fatalf("WriteBack error = %v, want expired-scope diagnostic", err)
	}
	if got, _ := storage.Int64(); got != 17 {
		t.Fatalf("expired caller storage changed to %d, want original 17", got)
	}
	if reference.writes != 0 {
		t.Fatalf("expired reference Write calls = %d, want 0", reference.writes)
	}
	if got := set.Status(); got.Outcome != AutomationDispatchReferenceSetBound || got.PendingCompensations != 0 {
		t.Fatalf("status after preflight rejection = %+v, want still bound with no compensation", got)
	}
}

// Source: internal/runtime/automation_dispatch_reference_lease_test.go
type leasedAutomationDispatchReference struct {
	*automationDispatchReferenceStub
	validations int
	failLease bool
	expireAtLeaseAcquisition bool
	order []string
	beginCalls int
	closeCalls int
	panicWriteAt int
	leaseWriteCalls int
	closeErrorAt int
	panicCloseAt int
	panicLeaseValidation bool
}

func (r *leasedAutomationDispatchReference) ValidateDispatchReference() error {
	r.validations++
	if r.failLease {
		return errors.New("reference scope has expired")
	}
	return nil
}

func (r *leasedAutomationDispatchReference) BeginDispatchReferenceWrite() (DispatchReferenceWriteLease, error) {
	r.beginCalls++
	r.order = append(r.order, "begin")
	if r.expireAtLeaseAcquisition {
		// The lease provider observes invalidation at the atomic acquisition
		// boundary, after WriteBack's set-wide preflight has completed.
		r.failLease = true
	}
	if r.failLease {
		return nil, errors.New("write lease unavailable: scope expired")
	}
	return &leasedAutomationDispatchWriteLease{owner:r}, nil
}

type leasedAutomationDispatchWriteLease struct {
	owner *leasedAutomationDispatchReference
	closed bool
}

// ValidateDispatchReferenceWriteLease runs after the exclusive lease is held.
// Keep this callback separate from the reference's optimistic preflight check.
func (l *leasedAutomationDispatchWriteLease) ValidateDispatchReferenceWriteLease() error {
	if l == nil || l.closed {
		return errors.New("lease already closed")
	}
	if l.owner.panicLeaseValidation {
		panic("lease lifecycle validation panic")
	}
	// The lease validator is authoritative while the lock is held, so it
	// must preserve the reference's scope-expiry semantics as well.
	l.owner.validations++
	if l.owner.failLease {
		return errors.New("reference scope has expired")
	}
	return nil
}

// DispatchReferenceVersion exposes the revision while this lease is held.
func (l *leasedAutomationDispatchWriteLease) DispatchReferenceVersion() (uint64, error) {
	if l.closed {
		return 0, errors.New("lease already closed")
	}
	return l.owner.revision, nil
}

func (l *leasedAutomationDispatchWriteLease) WriteDispatchReference(value Variant) error {
	if l.closed { return errors.New("lease already closed") }
	l.owner.order = append(l.owner.order, "write")
	l.owner.leaseWriteCalls++
	if l.owner.panicWriteAt == l.owner.leaseWriteCalls { panic("lease write panic") }
	return l.owner.automationDispatchReferenceStub.Write(value)
}

func (l *leasedAutomationDispatchWriteLease) Close() error {
	if l.closed { return errors.New("lease closed twice") }
	l.closed = true
	l.owner.order = append(l.owner.order, "close")
	l.owner.closeCalls++
	if l.owner.panicCloseAt == l.owner.closeCalls { panic("lease close panic") }
	if l.owner.closeErrorAt == l.owner.closeCalls { return errors.New("lease close failed") }
	return nil
}

func TestAutomationDispatchReferenceSetUsesAtomicWriteLease(t *testing.T) {
	storage := Long(12)
	reference := &leasedAutomationDispatchReference{
		automationDispatchReferenceStub:&automationDispatchReferenceStub{identity:"lease-success",value:&storage},
	}
	set,err:=BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value",ByReference:true,Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err!=nil{t.Fatal(err)}
	if err:=set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4,Value:int32(77)});err!=nil{t.Fatal(err)}
	if err:=set.WriteBack();err!=nil{t.Fatal(err)}
	if got,_:=storage.Int64();got!=77{t.Fatalf("storage=%d, want 77",got)}
	if !reflect.DeepEqual(reference.order,[]string{"begin","write","close"}){
		t.Fatalf("lease operation order=%v, want [begin write close]",reference.order)
	}
}

func TestAutomationDispatchReferenceSetContainsLeaseLifecycleValidationPanic(t *testing.T) {
	storage := Long(29)
	reference := &leasedAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{identity: "lease-lifecycle-panic", value: &storage},
		panicLeaseValidation: true,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "value", ByReference: true, Reference: reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(73)}); err != nil {
		t.Fatal(err)
	}
	err = set.WriteBack()
	if err == nil || !strings.Contains(err.Error(), "DispatchReferenceWriteLease.ValidateLifecycle panicked") {
		t.Fatalf("WriteBack error = %v, want contained lease lifecycle panic", err)
	}
	if got, _ := storage.Int64(); got != 29 {
		t.Fatalf("caller storage = %d, want unchanged 29", got)
	}
	if reference.writes != 0 {
		t.Fatalf("caller writes = %d, want zero after lifecycle validation panic", reference.writes)
	}
	if reference.closeCalls != 1 {
		t.Fatalf("lease close calls = %d, want exactly one close after validation panic", reference.closeCalls)
	}
	if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetWriteBackFailed || status.PendingCompensations != 0 {
		t.Fatalf("status after lifecycle panic = %+v, want terminal failure without compensation", status)
	}
}

func TestAutomationDispatchReferenceSetLeaseAcquisitionFailureDoesNotCreateCompensation(t *testing.T) {
	storage:=Long(23)
	reference:=&leasedAutomationDispatchReference{
		automationDispatchReferenceStub:&automationDispatchReferenceStub{identity:"lease-expired",value:&storage},
		expireAtLeaseAcquisition:true,
	}
	set,err:=BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value",ByReference:true,Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err!=nil{t.Fatal(err)}
	if err:=set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4,Value:int32(91)});err!=nil{t.Fatal(err)}
	err=set.WriteBack()
	if err==nil || !strings.Contains(err.Error(),"write lease unavailable"){
		t.Fatalf("WriteBack error=%v, want lease acquisition failure",err)
	}
	if reference.writes!=0{t.Fatalf("writes=%d, want 0",reference.writes)}
	if got,_:=storage.Int64();got!=23{t.Fatalf("storage=%d, want unchanged 23",got)}
	if status:=set.Status();status.Outcome!=AutomationDispatchReferenceSetWriteBackFailed || status.PendingCompensations!=0{
		t.Fatalf("status=%+v, want failed with no compensation (validations=%d beginCalls=%d leaseWrites=%d writes=%d order=%v closed=%t)",status,reference.validations,reference.beginCalls,reference.leaseWriteCalls,reference.writes,reference.order,set.closed)
	}
	if !reflect.DeepEqual(reference.order,[]string{"begin"}){
		t.Fatalf("lease operation order=%v, want [begin]",reference.order)
	}
}

func TestAutomationDispatchReferenceSetCompensatesWhenLeaseCloseFails(t *testing.T) {
	storage := Long(31)
	reference := &leasedAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{identity:"lease-close-error", value:&storage},
		closeErrorAt: 1,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value", ByReference:true, Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:int32(84)}); err != nil { t.Fatal(err) }
	err = set.WriteBack()
	if err == nil || !strings.Contains(err.Error(), "lease close failed") {
		t.Fatalf("WriteBack error=%v, want close failure", err)
	}
	if got,_ := storage.Int64(); got != 31 { t.Fatalf("storage=%d, want compensated value 31",got) }
	if reference.writes != 2 { t.Fatalf("writes=%d, want forward and compensation",reference.writes) }
	if status:=set.Status(); status.PendingCompensations != 0 { t.Fatalf("status=%+v, want completed compensation",status) }
	if reference.closeCalls != 2 { t.Fatalf("close calls=%d, want 2",reference.closeCalls) }
}

func TestAutomationDispatchReferenceSetClosesLeaseAfterWritePanicAndCompensates(t *testing.T) {
	storage := Long(41)
	reference := &leasedAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{identity:"lease-write-panic", value:&storage},
		panicWriteAt: 1,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value", ByReference:true, Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:int32(95)}); err != nil { t.Fatal(err) }
	err = set.WriteBack()
	if err == nil || !strings.Contains(err.Error(), "DispatchReferenceWriteLease.Write panicked") {
		t.Fatalf("WriteBack error=%v, want contained lease-write panic",err)
	}
	if got,_ := storage.Int64(); got != 41 { t.Fatalf("storage=%d, want original 41",got) }
	if reference.closeCalls != 2 { t.Fatalf("close calls=%d, want failed write lease and compensation lease",reference.closeCalls) }
	if reference.writes != 1 { t.Fatalf("underlying writes=%d, want only compensation write",reference.writes) }
}

type partiallyAcquiredLeaseReference struct {
	*leasedAutomationDispatchReference
}

func (r *partiallyAcquiredLeaseReference) BeginDispatchReferenceWrite() (DispatchReferenceWriteLease, error) {
	r.beginCalls++
	r.order = append(r.order, "begin")
	return &leasedAutomationDispatchWriteLease{owner:r.leasedAutomationDispatchReference}, errors.New("provider failed after allocating lease")
}

func TestAutomationDispatchReferenceSetClosesLeaseReturnedWithAcquisitionError(t *testing.T) {
	storage := Long(51)
	base := &leasedAutomationDispatchReference{
		automationDispatchReferenceStub:&automationDispatchReferenceStub{identity:"partial-lease",value:&storage},
	}
	reference := &partiallyAcquiredLeaseReference{leasedAutomationDispatchReference:base}
	set,err:=BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value",ByReference:true,Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err!=nil{t.Fatal(err)}
	if err:=set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4,Value:int32(88)});err!=nil{t.Fatal(err)}
	err=set.WriteBack()
	if err==nil || !strings.Contains(err.Error(),"provider failed after allocating lease"){
		t.Fatalf("WriteBack error=%v, want acquisition error",err)
	}
	if base.closeCalls!=1{t.Fatalf("close calls=%d, want partial lease released once",base.closeCalls)}
	if base.writes!=0{t.Fatalf("writes=%d, want no write",base.writes)}
	if got,_:=storage.Int64();got!=51{t.Fatalf("storage=%d, want unchanged 51",got)}
}

func TestAutomationDispatchReferenceSetContainsLeaseClosePanic(t *testing.T) {
	storage:=Long(61)
	reference:=&leasedAutomationDispatchReference{
		automationDispatchReferenceStub:&automationDispatchReferenceStub{identity:"lease-close-panic",value:&storage},
		panicCloseAt:1,
	}
	set,err:=BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value",ByReference:true,Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err!=nil{t.Fatal(err)}
	if err:=set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4,Value:int32(99)});err!=nil{t.Fatal(err)}
	err=set.WriteBack()
	if err==nil || !strings.Contains(err.Error(),"DispatchReferenceWriteLease.Close panicked"){
		t.Fatalf("WriteBack error=%v, want contained close panic",err)
	}
	if got,_:=storage.Int64();got!=61{t.Fatalf("storage=%d, want restored 61",got)}
	if reference.closeCalls!=2{t.Fatalf("close calls=%d, want failed close plus compensation close",reference.closeCalls)}
}

// Source: internal/runtime/automation_dispatch_reference_borrowed_object_cleanup_test.go
type dispatchBorrowedOwnedObject struct {
	closeCalls int
}

func (object *dispatchBorrowedOwnedObject) CloneAutomationObjectReference() (Object, error) {
	return &dispatchBorrowedOwnedObject{}, nil
}

func (object *dispatchBorrowedOwnedObject) Close() error {
	object.closeCalls++
	return nil
}

func TestAutomationDispatchWriteBackPreparationFailureDoesNotCloseBorrowedCellObject(t *testing.T) {
	borrowed := &dispatchBorrowedOwnedObject{}
	firstValue := ObjectValue(borrowed)
	secondValue := Long(2)
	first := &automationDispatchReferenceStub{identity: "borrowed-object", value: &firstValue}
	second := &automationDispatchReferenceStub{identity: "malformed-later-value", value: &secondValue}

	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "object", ByReference: true, Reference: first},
			{Name: "number", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTDispatch, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}

	// The ordinary AutomationReferenceCell stores a shallow value snapshot.
	// Its object payload is borrowed from the caller reference, not an
	// independently acquired COM reference owned by this dispatch set.
	cell := set.ByArgument[1].Cell
	cell.mu.Lock()
	cell.value = AutomationValue{VARTYPE: AutomationVTI4, Value: "malformed"}
	cell.mu.Unlock()

	if err := set.WriteBack(); err == nil {
		t.Fatal("WriteBack unexpectedly accepted malformed later cell value")
	}
	if borrowed.closeCalls != 0 {
		t.Fatalf("preparation rollback closed borrowed caller object %d times, want 0", borrowed.closeCalls)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatalf("preparation failure performed host writes: first=%d second=%d", first.writes, second.writes)
	}
	if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetBound || status.PendingCompensations != 0 {
		t.Fatalf("status after preparation failure = %+v, want open bound set without compensations", status)
	}
}

// Source: internal/runtime/automation_dispatch_reference_expiry_race_test.go
type expiringAtValidationDispatchReference struct {
	*leasedAutomationDispatchReference
	validations int
	expireAt int
	expired bool
}

func (r *expiringAtValidationDispatchReference) ValidateDispatchReference() error {
	r.validations++
	if r.expired || (r.expireAt > 0 && r.validations >= r.expireAt) {
		return errors.New("reference scope has expired")
	}
	return nil
}

func (r *expiringAtValidationDispatchReference) BeginDispatchReferenceWrite() (DispatchReferenceWriteLease, error) {
	lease, err := r.leasedAutomationDispatchReference.BeginDispatchReferenceWrite()
	if err != nil {
		return nil, err
	}
	return &expiringAtValidationDispatchWriteLease{owner: r, lease: lease}, nil
}

type expiringAtValidationDispatchWriteLease struct {
	owner  *expiringAtValidationDispatchReference
	lease  DispatchReferenceWriteLease
	closed bool
}

// Validate the outer scope while the delegated lease is held. The embedded
// lease's validator only knows about its inner owner and cannot see expiry
// transitions recorded by expiringAtValidationDispatchReference.
func (l *expiringAtValidationDispatchWriteLease) ValidateDispatchReferenceWriteLease() error {
	if l == nil || l.closed {
		return errors.New("lease already closed")
	}
	l.owner.validations++
	if l.owner.expired || (l.owner.expireAt > 0 && l.owner.validations >= l.owner.expireAt) {
		return errors.New("reference scope has expired")
	}
	return nil
}

func (l *expiringAtValidationDispatchWriteLease) DispatchReferenceVersion() (uint64, error) {
	if l == nil || l.closed {
		return 0, errors.New("lease already closed")
	}
	versioned, ok := l.lease.(DispatchReferenceWriteLeaseVersion)
	if !ok {
		return 0, errors.New("delegated lease does not expose its revision")
	}
	return versioned.DispatchReferenceVersion()
}

func (l *expiringAtValidationDispatchWriteLease) WriteDispatchReference(value Variant) error {
	if l == nil || l.closed {
		return errors.New("lease already closed")
	}
	return l.lease.WriteDispatchReference(value)
}

func (l *expiringAtValidationDispatchWriteLease) Close() error {
	if l == nil || l.closed {
		return errors.New("lease closed twice")
	}
	l.closed = true
	return l.lease.Close()
}

func TestAutomationDispatchReferenceSetRejectsExpiryAfterPreflightBeforeIndividualWrite(t *testing.T) {
	storage := Long(17)
	reference := &expiringAtValidationDispatchReference{
		leasedAutomationDispatchReference: &leasedAutomationDispatchReference{
			automationDispatchReferenceStub: &automationDispatchReferenceStub{identity:"expires-at-write", value:&storage},
		},
		expireAt: 3, // Bind, set-wide preflight, then per-destination guard.
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value", ByReference:true, Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:int32(88)}); err != nil { t.Fatal(err) }

	err = set.WriteBack()
	if err == nil || !strings.Contains(err.Error(), "reference is no longer valid") {
		t.Fatalf("WriteBack error = %v, want per-write expiry rejection", err)
	}
	if reference.validations != 3 {
		t.Fatalf("lifecycle validations = %d, want 3 (Bind, preflight, per-write)", reference.validations)
	}
	if reference.writes != 0 {
		t.Fatalf("expired reference writes = %d, want 0", reference.writes)
	}
	if got,_ := storage.Int64(); got != 17 { t.Fatalf("caller storage = %d, want unchanged 17",got) }
	if status:=set.Status(); status.Outcome != AutomationDispatchReferenceSetWriteBackFailed || status.PendingCompensations != 0 {
		t.Fatalf("status = %+v, want failed writeback with no compensation (validations=%d beginCalls=%d leaseWrites=%d writes=%d order=%v closed=%t)",status,reference.validations,reference.beginCalls,reference.leaseWriteCalls,reference.writes,reference.order,set.closed)
	}
}

func TestAutomationDispatchReferenceSetRetainsCompensationWhenScopeExpiresDuringRollback(t *testing.T) {
	firstValue, secondValue := Long(1), Long(2)
	first := &expiringAtValidationDispatchReference{
		leasedAutomationDispatchReference:&leasedAutomationDispatchReference{
			automationDispatchReferenceStub:&automationDispatchReferenceStub{identity:"rollback-expires",value:&firstValue},
		},
		expireAt:4, // Bind, preflight, forward write, then rollback validation.
	}
	second := &automationDispatchReferenceStub{
		identity:"rollback-trigger", value:&secondValue, failWriteAt:1,
	}
	set,err:=BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name:"first",ByReference:true,Reference:first},
			{Name:"second",ByReference:true,Reference:second},
		},
		[]AutomationVARTYPE{AutomationVTI4,AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for _,binding:=range set.Bindings(){
		if err:=binding.Cell.Write(AutomationValue{VARTYPE:AutomationVTI4,Value:int32(100+binding.ArgumentIndex)});err!=nil{t.Fatal(err)}
	}
	if err:=set.WriteBack();err==nil{t.Fatal("WriteBack unexpectedly succeeded")}
	if first.validations!=4{t.Fatalf("validation count after rollback = %d, want 4",first.validations)}
	if status:=set.Status();status.PendingCompensations!=1 || status.CompensationComplete{
		t.Fatalf("status after expired rollback = %+v, want one pending compensation",status)
	}
	if got,_:=firstValue.Int64();got!=100{t.Fatalf("first storage after skipped rollback = %d, want partial value 100",got)}
	if first.writes!=1{t.Fatalf("first writes = %d, want only forward write",first.writes)}

	err=set.RetryCompensation()
	if err==nil || !strings.Contains(err.Error(),"reference is no longer valid"){
		t.Fatalf("RetryCompensation error = %v, want expired-scope error",err)
	}
	if first.writes!=1{t.Fatalf("expired retry invoked Write: writes=%d, want 1",first.writes)}
	if status:=set.Status();status.PendingCompensations!=1{t.Fatalf("pending compensation lost after expired retry: %+v",status)}

	first.expired=false
	first.expireAt=0
	if err:=set.RetryCompensation();err!=nil{t.Fatalf("retry after scope restored: %v",err)}
	if got,_:=firstValue.Int64();got!=1{t.Fatalf("restored storage = %d, want 1",got)}
	if status:=set.Status();status.PendingCompensations!=0 || !status.CompensationComplete{
		t.Fatalf("status after successful retry = %+v, want complete",status)
	}
}
