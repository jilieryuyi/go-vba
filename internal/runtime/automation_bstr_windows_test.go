//go:build windows

package runtime

import ("errors"; "testing")

func TestNativeAutomationBSTRAllocReadAndFree(t *testing.T) {
	input := NewAutomationBSTR("A\x00中🙂Z")
	native, err := AllocNativeAutomationBSTR(input)
	if err != nil {
		t.Fatal(err)
	}
	defer native.Close()
	if native.Pointer() == 0 {
		t.Fatal("expected native BSTR pointer")
	}
	copied, err := native.AutomationBSTR()
	if err != nil {
		t.Fatal(err)
	}
	if copied.String() != input.String() {
		t.Fatalf("copied=%q want %q", copied.String(), input.String())
	}
	if copied.Len() != input.Len() {
		t.Fatalf("length=%d want %d", copied.Len(), input.Len())
	}
}

func TestNativeAutomationBSTRScopeOwnsAllocation(t *testing.T) {
	native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("owned"))
	if err != nil {
		t.Fatal(err)
	}
	var scope AutomationResourceScope
	if err := native.Register(&scope); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if native.Pointer() != 0 {
		t.Fatal("scope did not release native BSTR")
	}
	if err := native.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestNativeAutomationBSTRCloseRetainsOwnershipWhenFreeFails(t *testing.T) {
	original := nativeSysFreeStringCall
	defer func() { nativeSysFreeStringCall = original }()
	calls := 0
	nativeSysFreeStringCall = func(pointer uintptr) error {
		calls++
		if calls == 1 { return errors.New("simulated SysFreeString lookup failure") }
		return original(pointer)
	}
	native, err := AllocNativeAutomationBSTR(NewAutomationBSTR("retry-me"))
	if err != nil { t.Fatal(err) }
	pointer := native.Pointer()
	if err := native.Close(); err == nil {
		t.Fatal("first Close succeeded despite injected free failure")
	}
	if got := native.Pointer(); got != pointer {
		t.Fatalf("failed Close lost BSTR pointer: got=%#x want=%#x", got, pointer)
	}
	if err := native.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if native.Pointer() != 0 { t.Fatal("successful retry retained BSTR pointer") }
	if err := native.Close(); err != nil { t.Fatalf("idempotent Close: %v", err) }
	if calls != 2 { t.Fatalf("SysFreeString attempts=%d want=2", calls) }
}
