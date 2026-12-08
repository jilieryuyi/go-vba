package runtime

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

type leasedAutomationDispatchReference struct {
	*automationDispatchReferenceStub
	validations int
	failLease bool
	expireAtLeaseAcquisition bool
	order []string
}

func (r *leasedAutomationDispatchReference) ValidateDispatchReference() error {
	r.validations++
	if r.failLease {
		return errors.New("reference scope has expired")
	}
	return nil
}

func (r *leasedAutomationDispatchReference) BeginDispatchReferenceWrite() (DispatchReferenceWriteLease, error) {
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

func (l *leasedAutomationDispatchWriteLease) WriteDispatchReference(value Variant) error {
	if l.closed { return errors.New("lease already closed") }
	l.owner.order = append(l.owner.order, "write")
	return l.owner.automationDispatchReferenceStub.Write(value)
}

func (l *leasedAutomationDispatchWriteLease) Close() error {
	if l.closed { return errors.New("lease closed twice") }
	l.closed = true
	l.owner.order = append(l.owner.order, "close")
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
		t.Fatalf("status=%+v, want failed with no compensation",status)
	}
	if !reflect.DeepEqual(reference.order,[]string{"begin"}){
		t.Fatalf("lease operation order=%v, want [begin]",reference.order)
	}
}
