//go:build windows

package runtime

import "testing"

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
