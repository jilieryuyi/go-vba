//go:build windows && amd64

package runtime

import "testing"

func TestNativeAutomationSafeArrayCloseAllowsReentrantCloseFromDestroy(t *testing.T) {
	original := safeArrayDestroyCall
	defer func() { safeArrayDestroyCall = original }()

	array := &NativeAutomationSafeArray{pointer: 0x1234}
	calls := 0
	var reentrantErr error
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		calls++
		if pointer != 0x1234 {
			t.Fatalf("SafeArrayDestroy pointer = %#x, want %#x", pointer, uintptr(0x1234))
		}
		reentrantErr = array.Close()
		return 0
	}

	if err := array.Close(); err != nil {
		t.Fatalf("outer Close: %v", err)
	}
	if reentrantErr != nil {
		t.Fatalf("reentrant Close: %v", reentrantErr)
	}
	if calls != 1 {
		t.Fatalf("SafeArrayDestroy calls = %d, want exactly 1", calls)
	}
	if array.pointer != 0 || !array.closed || array.closing {
		t.Fatalf("final state: pointer=%#x closed=%v closing=%v", array.pointer, array.closed, array.closing)
	}
	if err := array.Close(); err != nil {
		t.Fatalf("Close after completion: %v", err)
	}
	if calls != 1 {
		t.Fatalf("SafeArrayDestroy calls after completed Close = %d, want 1", calls)
	}
}
