package runtime

import (
	"strings"
	"testing"
)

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
