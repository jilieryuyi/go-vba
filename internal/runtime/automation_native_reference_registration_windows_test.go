//go:build windows && amd64

package runtime

import (
	"errors"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

func TestNativeAutomationReferenceCloseRacingWithRegister(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	var releases atomic.Int32
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 3 {
			t.Errorf("Release function = %#x, want fake vtable entry 3", function)
		}
		if pointer == 0 {
			t.Error("Release received NULL pointer")
		}
		releases.Add(1)
	}
	defer func() { nativeCOMReleaseCall = originalRelease }()

	tests := []struct {
		name         string
		newReference func(uintptr) (register func(*AutomationResourceScope) error, close func() error, pointer func() uintptr, registering func() bool)
	}{
		{
			name: "IUnknown",
			newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() error, func() uintptr, func() bool) {
				ref := &NativeAutomationUnknownReference{pointer: pointer}
				return ref.Register, ref.Close, ref.Pointer, func() bool {
					ref.mu.Lock()
					defer ref.mu.Unlock()
					return ref.registering
				}
			},
		},
		{
			name: "IDispatch",
			newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() error, func() uintptr, func() bool) {
				ref := &NativeAutomationDispatchReference{pointer: pointer}
				return ref.Register, ref.Close, ref.Pointer, func() bool {
					ref.mu.Lock()
					defer ref.mu.Unlock()
					return ref.registering
				}
			},
		},
		{
			name: "generic interface",
			newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() error, func() uintptr, func() bool) {
				ref := &NativeAutomationInterfaceReference{pointer: pointer}
				return ref.Register, ref.Close, ref.Pointer, func() bool {
					ref.mu.Lock()
					defer ref.mu.Unlock()
					return ref.registering
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pointer, keepAlive := newFakeNativeAutomationReferencePointer()
			register, closeReference, currentPointer, isRegistering := test.newReference(pointer)
			var scope AutomationResourceScope

			// Hold the scope lock so Register has reserved the wrapper's
			// registration state but has not yet attached its cleanup callback.
			scope.mu.Lock()
			registerDone := make(chan error, 1)
			go func() { registerDone <- register(&scope) }()

			deadline := time.Now().Add(time.Second)
			for !isRegistering() && time.Now().Before(deadline) {
				runtime.Gosched()
			}
			if !isRegistering() {
				scope.mu.Unlock()
				t.Fatal("Register did not enter its reservation phase")
			}

			before := releases.Load()
			if err := closeReference(); !errors.Is(err, ErrNativeAutomationReferenceRegistrationInProgress) {
				scope.mu.Unlock()
				t.Fatalf("Close during Register = %v, want registration-in-progress error", err)
			}
			if got := releases.Load(); got != before {
				scope.mu.Unlock()
				t.Fatalf("Release ran before registration completed: count %d -> %d", before, got)
			}

			scope.mu.Unlock()
			if err := <-registerDone; err != nil {
				t.Fatalf("Register: %v", err)
			}
			if err := scope.Close(); err != nil {
				t.Fatalf("scope Close: %v", err)
			}
			if got := releases.Load(); got != before+1 {
				t.Fatalf("Release count = %d, want %d", got, before+1)
			}
			if got := currentPointer(); got != 0 {
				t.Fatalf("reference pointer after scope cleanup = %#x, want zero", got)
			}
			keepAlive()
		})
	}
}

func newFakeNativeAutomationReferencePointer() (uintptr, func()) {
	vtable := [3]uintptr{1, 2, 3}
	object := [1]uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	pointer := uintptr(unsafe.Pointer(&object[0]))
	return pointer, func() {
		runtime.KeepAlive(vtable)
		runtime.KeepAlive(object)
	}
}

func TestNativeAutomationReferenceLateRegisterRetainsFailedCleanup(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	tests := []struct {
		name string
		newReference func(uintptr) (register func(*AutomationResourceScope) error, close func() error, pointer func() uintptr)
	}{
		{name: "IUnknown", newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() error, func() uintptr) {
			ref := &NativeAutomationUnknownReference{pointer: pointer}; return ref.Register, ref.Close, ref.Pointer
		}},
		{name: "IDispatch", newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() error, func() uintptr) {
			ref := &NativeAutomationDispatchReference{pointer: pointer}; return ref.Register, ref.Close, ref.Pointer
		}},
		{name: "generic interface", newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() error, func() uintptr) {
			ref := &NativeAutomationInterfaceReference{pointer: pointer}; return ref.Register, ref.Close, ref.Pointer
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pointer, keepAlive := newFakeNativeAutomationReferencePointer(); defer keepAlive()
			register, closeReference, currentPointer := test.newReference(pointer)
			var scope AutomationResourceScope
			if err := scope.Close(); err != nil { t.Fatalf("initial empty scope Close: %v", err) }
			var releases atomic.Int32
			nativeCOMReleaseCall = func(function, got uintptr) {
				if got != pointer { t.Errorf("Release pointer = %#x, want %#x", got, pointer) }
				if releases.Add(1) == 1 { panic(errors.New("injected late-registration Release panic")) }
			}
			if err := register(&scope); err == nil { t.Fatal("Register on closed scope should report immediate cleanup failure") }
			if got := currentPointer(); got != pointer { t.Fatalf("pointer after failed late registration = %#x, want %#x", got, pointer) }
			status := scope.Status()
			if status.OwnedResources != 1 || status.PendingResources != 1 { t.Fatalf("scope status after failed late registration = %+v, want one pending owned resource", status) }
			if err := register(&scope); err == nil { t.Fatal("second Register should not transfer an already registered cleanup obligation") }
			if got := releases.Load(); got != 1 { t.Fatalf("Release attempts after duplicate Register = %d, want 1", got) }
			if err := scope.Close(); err != nil { t.Fatalf("scope Close retry: %v", err) }
			if got := releases.Load(); got != 2 { t.Fatalf("Release attempts after scope retry = %d, want 2", got) }
			if got := currentPointer(); got != 0 { t.Fatalf("pointer after scope retry = %#x, want zero", got) }
			if err := closeReference(); err != nil { t.Fatalf("idempotent wrapper Close: %v", err) }
			if got := releases.Load(); got != 2 { t.Fatalf("Release attempts after wrapper Close = %d, want 2", got) }
			if status := scope.Status(); !status.CleanupComplete { t.Fatalf("scope not clean after retry: %+v", status) }
		})
	}
}
