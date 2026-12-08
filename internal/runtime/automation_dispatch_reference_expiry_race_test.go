package runtime

import (
	"errors"
	"strings"
	"testing"
)

type expiringAtValidationDispatchReference struct {
	*automationDispatchReferenceStub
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

func TestAutomationDispatchReferenceSetRejectsExpiryAfterPreflightBeforeIndividualWrite(t *testing.T) {
	storage := Long(17)
	reference := &expiringAtValidationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{identity:"expires-at-write", value:&storage},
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
		t.Fatalf("status = %+v, want failed writeback with no compensation",status)
	}
}

func TestAutomationDispatchReferenceSetRetainsCompensationWhenScopeExpiresDuringRollback(t *testing.T) {
	firstValue, secondValue := Long(1), Long(2)
	first := &expiringAtValidationDispatchReference{
		automationDispatchReferenceStub:&automationDispatchReferenceStub{identity:"rollback-expires",value:&firstValue,failWriteAt:2},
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
