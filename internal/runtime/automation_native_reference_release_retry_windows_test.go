//go:build windows && amd64

package runtime

import (
	"errors"
	"sync"
	"sync/atomic"
	"strings"
	"testing"
	"unsafe"
)

func TestNativeAutomationReferenceReleasePanicIsRetryable(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()

	tests := []struct {
		name string
		newReference func(uintptr) (close func() error, pointer func() uintptr)
	}{
		{
			name: "IUnknown",
			newReference: func(pointer uintptr) (func() error, func() uintptr) {
				ref := &NativeAutomationUnknownReference{pointer: pointer}
				return ref.Close, ref.Pointer
			},
		},
		{
			name: "IDispatch",
			newReference: func(pointer uintptr) (func() error, func() uintptr) {
				ref := &NativeAutomationDispatchReference{pointer: pointer}
				return ref.Close, ref.Pointer
			},
		},
		{
			name: "generic interface",
			newReference: func(pointer uintptr) (func() error, func() uintptr) {
				ref := &NativeAutomationInterfaceReference{pointer: pointer}
				return ref.Close, ref.Pointer
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pointer, keepAlive := newFakeNativeAutomationReferencePointer()
			closeReference, currentPointer := test.newReference(pointer)
			var attempts atomic.Int32
			panicCause := errors.New("injected Release panic")
			nativeCOMReleaseCall = func(function, pointer uintptr) {
				if function != 3 {
					t.Errorf("Release function = %#x, want fake vtable entry 3", function)
				}
				if attempts.Add(1) == 1 {
					panic(panicCause)
				}
			}

			if err := closeReference(); !errors.Is(err, panicCause) {
				t.Fatalf("first Close error = %v, want recovered panic cause", err)
			}
			if got := currentPointer(); got != pointer {
				t.Fatalf("pointer after failed Release = %#x, want %#x", got, pointer)
			}
			if err := closeReference(); err != nil {
				t.Fatalf("Close retry: %v", err)
			}
			if got := currentPointer(); got != 0 {
				t.Fatalf("pointer after successful retry = %#x, want zero", got)
			}
			if got := attempts.Load(); got != 2 {
				t.Fatalf("Release attempts = %d, want 2", got)
			}
			if err := closeReference(); err != nil {
				t.Fatalf("Close after success: %v", err)
			}
			if got := attempts.Load(); got != 2 {
				t.Fatalf("Release attempts after idempotent Close = %d, want 2", got)
			}
			keepAlive()
		})
	}
}

func TestNativeAutomationReferenceCannotRegisterWithTwoScopes(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	var releases atomic.Int32
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		releases.Add(1)
	}

	tests := []struct {
		name string
		newReference func(uintptr) (register func(*AutomationResourceScope) error)
	}{
		{
			name: "IUnknown",
			newReference: func(pointer uintptr) func(*AutomationResourceScope) error {
				ref := &NativeAutomationUnknownReference{pointer: pointer}
				return ref.Register
			},
		},
		{
			name: "IDispatch",
			newReference: func(pointer uintptr) func(*AutomationResourceScope) error {
				ref := &NativeAutomationDispatchReference{pointer: pointer}
				return ref.Register
			},
		},
		{
			name: "generic interface",
			newReference: func(pointer uintptr) func(*AutomationResourceScope) error {
				ref := &NativeAutomationInterfaceReference{pointer: pointer}
				return ref.Register
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			releases.Store(0)
			pointer, keepAlive := newFakeNativeAutomationReferencePointer()
			register := test.newReference(pointer)
			var first, second AutomationResourceScope
			if err := register(&first); err != nil {
				t.Fatalf("first Register: %v", err)
			}
			if err := register(&second); err == nil {
				t.Fatal("second Register succeeded; want duplicate ownership rejection")
			}
			if err := second.Close(); err != nil {
				t.Fatalf("second scope Close: %v", err)
			}
			if got := releases.Load(); got != 0 {
				t.Fatalf("second scope released reference: count=%d", got)
			}
			if err := first.Close(); err != nil {
				t.Fatalf("first scope Close: %v", err)
			}
			if got := releases.Load(); got != 1 {
				t.Fatalf("Release count = %d, want 1", got)
			}
			keepAlive()
		})
	}
}

func TestNativeAutomationReferenceScopeRetriesReleasePanic(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()

	tests := []struct {
		name string
		newReference func(uintptr) (register func(*AutomationResourceScope) error, pointer func() uintptr)
	}{
		{
			name: "IUnknown",
			newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() uintptr) {
				ref := &NativeAutomationUnknownReference{pointer: pointer}
				return ref.Register, ref.Pointer
			},
		},
		{
			name: "IDispatch",
			newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() uintptr) {
				ref := &NativeAutomationDispatchReference{pointer: pointer}
				return ref.Register, ref.Pointer
			},
		},
		{
			name: "generic interface",
			newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() uintptr) {
				ref := &NativeAutomationInterfaceReference{pointer: pointer}
				return ref.Register, ref.Pointer
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pointer, keepAlive := newFakeNativeAutomationReferencePointer()
			register, currentPointer := test.newReference(pointer)
			var attempts atomic.Int32
			panicCause := errors.New("scope Release panic")
			nativeCOMReleaseCall = func(function, got uintptr) {
				if got != pointer {
					t.Errorf("Release pointer = %#x, want %#x", got, pointer)
				}
				if attempts.Add(1) == 1 {
					panic(panicCause)
				}
			}

			var scope AutomationResourceScope
			if err := register(&scope); err != nil {
				t.Fatalf("Register: %v", err)
			}
			if err := scope.Close(); !errors.Is(err, panicCause) {
				t.Fatalf("first scope Close error = %v, want Release panic cause", err)
			}
			if got := currentPointer(); got != pointer {
				t.Fatalf("pointer after failed scope cleanup = %#x, want %#x", got, pointer)
			}
			if err := scope.Close(); err != nil {
				t.Fatalf("scope Close retry: %v", err)
			}
			if got := currentPointer(); got != 0 {
				t.Fatalf("pointer after successful scope retry = %#x, want zero", got)
			}
			if got := attempts.Load(); got != 2 {
				t.Fatalf("Release attempts = %d, want 2", got)
			}
			if err := scope.Close(); err != nil {
				t.Fatalf("scope Close after success: %v", err)
			}
			if got := attempts.Load(); got != 2 {
				t.Fatalf("Release attempts after idempotent scope Close = %d, want 2", got)
			}
			keepAlive()
		})
	}
}

func TestNativeAutomationReferenceRegisterWithClosedScopeReleasesImmediately(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	var releases atomic.Int32
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 3 {
			t.Errorf("Release function = %#x, want fake vtable entry 3", function)
		}
		releases.Add(1)
	}

	tests := []struct {
		name string
		newReference func(uintptr) (register func(*AutomationResourceScope) error, pointer func() uintptr)
	}{
		{
			name: "IUnknown",
			newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() uintptr) {
				ref := &NativeAutomationUnknownReference{pointer: pointer}
				return ref.Register, ref.Pointer
			},
		},
		{
			name: "IDispatch",
			newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() uintptr) {
				ref := &NativeAutomationDispatchReference{pointer: pointer}
				return ref.Register, ref.Pointer
			},
		},
		{
			name: "generic interface",
			newReference: func(pointer uintptr) (func(*AutomationResourceScope) error, func() uintptr) {
				ref := &NativeAutomationInterfaceReference{pointer: pointer}
				return ref.Register, ref.Pointer
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			releases.Store(0)
			pointer, keepAlive := newFakeNativeAutomationReferencePointer()
			register, currentPointer := test.newReference(pointer)
			var scope AutomationResourceScope
			if err := scope.Close(); err != nil {
				t.Fatalf("close empty scope: %v", err)
			}
			if err := register(&scope); err == nil {
				t.Fatal("Register with a closed scope succeeded; want closed-scope error")
			}
			if got := currentPointer(); got != 0 {
				t.Fatalf("pointer after late registration cleanup = %#x, want zero", got)
			}
			if got := releases.Load(); got != 1 {
				t.Fatalf("Release count after late registration = %d, want 1", got)
			}
			if err := scope.Close(); err != nil {
				t.Fatalf("scope Close after immediate cleanup: %v", err)
			}
			if got := releases.Load(); got != 1 {
				t.Fatalf("Release count after repeated scope Close = %d, want 1", got)
			}
			keepAlive()
		})
	}
}

func TestNativeAutomationAddRefPanicIsContained(t *testing.T) {
	originalAddRef := nativeCOMAddRefCall
	defer func() { nativeCOMAddRefCall = originalAddRef }()
	pointer, keepAlive := newFakeNativeAutomationReferencePointer()
	defer keepAlive()
	cause := errors.New("injected AddRef panic")
	nativeCOMAddRefCall = func(function, got uintptr) uintptr {
		if got != pointer {
			t.Errorf("AddRef pointer=%#x want=%#x", got, pointer)
		}
		panic(cause)
	}
	err := addRefNativeAutomationInterface(pointer)
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("AddRef error %T %v; want NativeAutomationCallbackPanicError", err, err)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("AddRef error %v does not unwrap panic cause", err)
	}
	if panicErr.Operation != "IUnknown::AddRef" {
		t.Fatalf("operation=%q", panicErr.Operation)
	}
}

func TestNativeAutomationQueryInterfacePanicReleasesPartialOutput(t *testing.T) {
	originalQuery := nativeCOMQueryInterfaceCall
	originalRelease := nativeCOMReleaseCall
	defer func() {
		nativeCOMQueryInterfaceCall = originalQuery
		nativeCOMReleaseCall = originalRelease
	}()
	pointer, keepAlive := newFakeNativeAutomationReferencePointer()
	defer keepAlive()
	output, keepOutputAlive := newFakeNativeAutomationReferencePointer()
	defer keepOutputAlive()
	cause := errors.New("injected QueryInterface panic")
	nativeCOMQueryInterfaceCall = func(function, got, iid, result uintptr) uintptr {
		if got != pointer {
			t.Errorf("QueryInterface pointer=%#x want=%#x", got, pointer)
		}
		*(*uintptr)(unsafe.Pointer(result)) = output
		panic(cause)
	}
	var releaseAttempts atomic.Int32
	nativeCOMReleaseCall = func(function, got uintptr) {
		if got != output {
			t.Errorf("Release pointer=%#x want output=%#x", got, output)
		}
		if releaseAttempts.Add(1) == 1 {
			panic(errors.New("first compensating Release panic"))
		}
	}

	_, err := queryNativeAutomationInterface(pointer, nativeCOMIIDUnknown)
	var queryErr *NativeAutomationQueryInterfaceError
	if !errors.As(err, &queryErr) {
		t.Fatalf("QueryInterface error %T %v; want retryable NativeAutomationQueryInterfaceError", err, err)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("QueryInterface error %v does not unwrap callback panic", err)
	}
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("QueryInterface error %T does not preserve typed panic", err)
	}
	if queryErr.Cleanup == nil {
		t.Fatal("partial QueryInterface output cleanup was not retained")
	}
	if err := queryErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if got := releaseAttempts.Load(); got != 2 {
		t.Fatalf("Release attempts=%d want=2", got)
	}
	// A completed compensating cleanup is idempotent: callers may retry the
	// retained error more than once without releasing the same output twice.
	if err := queryErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after success: %v", err)
	}
	if got := releaseAttempts.Load(); got != 2 {
		t.Fatalf("Release attempts after completed cleanup retry=%d want=2", got)
	}
}

func TestNativeAutomationReferenceReleaseReentrantCloseIsRejectedWithoutDoubleRelease(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()

	tests := []struct {
		name string
		newReference func(uintptr) (close func() error, pointer func() uintptr)
	}{
		{
			name: "IUnknown",
			newReference: func(pointer uintptr) (func() error, func() uintptr) {
				ref := &NativeAutomationUnknownReference{pointer: pointer}
				return ref.Close, ref.Pointer
			},
		},
		{
			name: "IDispatch",
			newReference: func(pointer uintptr) (func() error, func() uintptr) {
				ref := &NativeAutomationDispatchReference{pointer: pointer}
				return ref.Close, ref.Pointer
			},
		},
		{
			name: "generic interface",
			newReference: func(pointer uintptr) (func() error, func() uintptr) {
				ref := &NativeAutomationInterfaceReference{pointer: pointer}
				return ref.Close, ref.Pointer
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pointer, keepAlive := newFakeNativeAutomationReferencePointer()
			defer keepAlive()
			closeReference, currentPointer := test.newReference(pointer)
			var attempts atomic.Int32
			var reentrantErr error
			nativeCOMReleaseCall = func(function, got uintptr) {
				if function != 3 {
					t.Errorf("Release function = %#x, want fake vtable entry 3", function)
				}
				if got != pointer {
					t.Errorf("Release pointer = %#x, want %#x", got, pointer)
				}
				attempts.Add(1)
				reentrantErr = closeReference()
			}

			if err := closeReference(); err != nil {
				t.Fatalf("outer Close: %v", err)
			}
			if !errors.Is(reentrantErr, ErrNativeAutomationReferenceCloseInProgress) {
				t.Fatalf("reentrant Close error = %v, want close-in-progress", reentrantErr)
			}
			if got := attempts.Load(); got != 1 {
				t.Fatalf("Release attempts = %d, want exactly 1", got)
			}
			if got := currentPointer(); got != 0 {
				t.Fatalf("pointer after outer Close = %#x, want zero", got)
			}
			if err := closeReference(); err != nil {
				t.Fatalf("idempotent Close: %v", err)
			}
			if got := attempts.Load(); got != 1 {
				t.Fatalf("Release attempts after idempotent Close = %d, want 1", got)
			}
		})
	}
}

func TestNativeAutomationReferenceConcurrentCloseReleasesExactlyOnce(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()

	tests := []struct {
		name string
		newReference func(uintptr) (close func() error, pointer func() uintptr)
	}{
		{
			name: "IUnknown",
			newReference: func(pointer uintptr) (func() error, func() uintptr) {
				ref := &NativeAutomationUnknownReference{pointer: pointer}
				return ref.Close, ref.Pointer
			},
		},
		{
			name: "IDispatch",
			newReference: func(pointer uintptr) (func() error, func() uintptr) {
				ref := &NativeAutomationDispatchReference{pointer: pointer}
				return ref.Close, ref.Pointer
			},
		},
		{
			name: "generic interface",
			newReference: func(pointer uintptr) (func() error, func() uintptr) {
				ref := &NativeAutomationInterfaceReference{pointer: pointer}
				return ref.Close, ref.Pointer
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pointer, keepAlive := newFakeNativeAutomationReferencePointer()
			defer keepAlive()
			closeReference, currentPointer := test.newReference(pointer)
			releaseStarted := make(chan struct{})
			allowRelease := make(chan struct{})
			var attempts atomic.Int32
			nativeCOMReleaseCall = func(function, got uintptr) {
				if function != 3 || got != pointer {
					t.Errorf("Release(function=%#x, pointer=%#x), want function 3 and pointer %#x", function, got, pointer)
				}
				if attempts.Add(1) == 1 {
					close(releaseStarted)
				}
				<-allowRelease
			}

			firstDone := make(chan error, 1)
			go func() { firstDone <- closeReference() }()
			<-releaseStarted

			const concurrentClosers = 24
			results := make(chan error, concurrentClosers)
			var callers sync.WaitGroup
			callers.Add(concurrentClosers)
			for i := 0; i < concurrentClosers; i++ {
				go func() {
					defer callers.Done()
					results <- closeReference()
				}()
			}
			callers.Wait()
			close(allowRelease)

			if err := <-firstDone; err != nil {
				t.Fatalf("primary Close: %v", err)
			}
			for i := 0; i < concurrentClosers; i++ {
				err := <-results
				if err != nil && !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) {
					t.Fatalf("concurrent Close error = %v, want nil or close-in-progress", err)
				}
			}
			if got := attempts.Load(); got != 1 {
				t.Fatalf("native Release attempts = %d, want exactly 1", got)
			}
			if got := currentPointer(); got != 0 {
				t.Fatalf("pointer after concurrent Close = %#x, want zero", got)
			}
			if err := closeReference(); err != nil {
				t.Fatalf("Close after concurrent completion: %v", err)
			}
			if got := attempts.Load(); got != 1 {
				t.Fatalf("native Release attempts after idempotent Close = %d, want 1", got)
			}
		})
	}
}

func TestNativeAutomationReferenceCloseWaitsForActiveAddRef(t *testing.T) {
	originalAddRef := nativeCOMAddRefCall
	originalRelease := nativeCOMReleaseCall
	defer func() {
		nativeCOMAddRefCall = originalAddRef
		nativeCOMReleaseCall = originalRelease
	}()

	tests := []struct {
		name string
		newReference func(uintptr) (addRef func() (uintptr, error), close func() error, pointer func() uintptr)
	}{
		{
			name: "IUnknown",
			newReference: func(pointer uintptr) (func() (uintptr, error), func() error, func() uintptr) {
				ref := &NativeAutomationUnknownReference{pointer: pointer}
				return ref.AddRefPointer, ref.Close, ref.Pointer
			},
		},
		{
			name: "IDispatch",
			newReference: func(pointer uintptr) (func() (uintptr, error), func() error, func() uintptr) {
				ref := &NativeAutomationDispatchReference{pointer: pointer}
				return ref.AddRefPointer, ref.Close, ref.Pointer
			},
		},
		{
			name: "generic interface",
			newReference: func(pointer uintptr) (func() (uintptr, error), func() error, func() uintptr) {
				ref := &NativeAutomationInterfaceReference{pointer: pointer}
				return ref.AddRefPointer, ref.Close, ref.Pointer
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pointer, keepAlive := newFakeNativeAutomationReferencePointer()
			defer keepAlive()
			addRef, closeReference, currentPointer := test.newReference(pointer)
			addRefStarted := make(chan struct{})
			allowAddRef := make(chan struct{})
			var addRefAttempts atomic.Int32
			var releaseAttempts atomic.Int32
			nativeCOMAddRefCall = func(function, got uintptr) uintptr {
				if got != pointer {
					t.Errorf("AddRef pointer = %#x, want %#x", got, pointer)
				}
				addRefAttempts.Add(1)
				close(addRefStarted)
				<-allowAddRef
				return 2
			}
			nativeCOMReleaseCall = func(function, got uintptr) {
				if got != pointer {
					t.Errorf("Release pointer = %#x, want %#x", got, pointer)
				}
				releaseAttempts.Add(1)
			}

			addRefDone := make(chan struct {
				pointer uintptr
				err error
			}, 1)
			go func() {
				result, err := addRef()
				addRefDone <- struct { pointer uintptr; err error }{result, err}
			}()
			<-addRefStarted

			if err := closeReference(); !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) {
				t.Fatalf("Close during active AddRef error = %v, want close-in-progress", err)
			}
			if got := currentPointer(); got != pointer {
				t.Fatalf("pointer while AddRef is active = %#x, want %#x", got, pointer)
			}
			if got := releaseAttempts.Load(); got != 0 {
				t.Fatalf("Release attempts during active AddRef = %d, want 0", got)
			}

			close(allowAddRef)
			result := <-addRefDone
			if result.err != nil {
				t.Fatalf("AddRefPointer: %v", result.err)
			}
			if result.pointer != pointer {
				t.Fatalf("AddRefPointer result = %#x, want %#x", result.pointer, pointer)
			}
			if err := closeReference(); err != nil {
				t.Fatalf("Close after AddRef completed: %v", err)
			}
			if got := currentPointer(); got != 0 {
				t.Fatalf("pointer after Close = %#x, want zero", got)
			}
			if got := addRefAttempts.Load(); got != 1 {
				t.Fatalf("AddRef attempts = %d, want 1", got)
			}
			if got := releaseAttempts.Load(); got != 1 {
				t.Fatalf("Release attempts = %d, want 1", got)
			}
		})
	}
}

func TestNativeAutomationReferenceCloseWaitsForActiveQueryInterface(t *testing.T) {
	originalQuery := nativeCOMQueryInterfaceCall
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMQueryInterfaceCall = originalQuery; nativeCOMReleaseCall = originalRelease }()
	type ownedReference interface { Close() error }
	tests := []struct {
		name string
		newReference func(uintptr) (query func() (ownedReference, error), close func() error)
	}{
		{name: "IUnknown", newReference: func(pointer uintptr) (func() (ownedReference, error), func() error) {
			ref := &NativeAutomationUnknownReference{pointer: pointer}
			return func() (ownedReference, error) { return ref.QueryInterfaceUnknown() }, ref.Close
		}},
		{name: "IDispatch", newReference: func(pointer uintptr) (func() (ownedReference, error), func() error) {
			ref := &NativeAutomationDispatchReference{pointer: pointer}
			return func() (ownedReference, error) { return ref.QueryInterfaceUnknown() }, ref.Close
		}},
		{name: "generic interface", newReference: func(pointer uintptr) (func() (ownedReference, error), func() error) {
			ref := &NativeAutomationInterfaceReference{pointer: pointer}
			return func() (ownedReference, error) { return ref.QueryInterface(NativeAutomationInterfaceID{Data1: 0x12345678}) }, ref.Close
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pointer, keepAlive := newFakeNativeAutomationReferencePointer(); defer keepAlive()
			output, keepOutputAlive := newFakeNativeAutomationReferencePointer(); defer keepOutputAlive()
			query, closeSource := test.newReference(pointer)
			queryStarted := make(chan struct{}); allowQuery := make(chan struct{})
			var queryAttempts atomic.Int32; var releaseAttempts atomic.Int32
			nativeCOMQueryInterfaceCall = func(function, got, iid, result uintptr) uintptr {
				if got != pointer { t.Errorf("QueryInterface pointer = %#x, want %#x", got, pointer) }
				*(*uintptr)(unsafe.Pointer(result)) = output
				queryAttempts.Add(1); close(queryStarted); <-allowQuery; return 0
			}
			nativeCOMReleaseCall = func(function, got uintptr) {
				if got != pointer && got != output { t.Errorf("Release pointer = %#x, want source %#x or result %#x", got, pointer, output) }
				releaseAttempts.Add(1)
			}
			type queryResult struct { ref ownedReference; err error }
			queryDone := make(chan queryResult, 1)
			go func() { ref, err := query(); queryDone <- queryResult{ref: ref, err: err} }()
			<-queryStarted
			if err := closeSource(); !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) { t.Fatalf("Close during active QueryInterface = %v, want close-in-progress", err) }
			if got := releaseAttempts.Load(); got != 0 { t.Fatalf("Release during active QueryInterface = %d, want 0", got) }
			close(allowQuery)
			result := <-queryDone
			if result.err != nil { t.Fatalf("QueryInterface: %v", result.err) }
			if result.ref == nil { t.Fatal("QueryInterface returned nil owned reference") }
			if err := closeSource(); err != nil { t.Fatalf("Close source after QueryInterface: %v", err) }
			if err := result.ref.Close(); err != nil { t.Fatalf("Close queried reference: %v", err) }
			if got := queryAttempts.Load(); got != 1 { t.Fatalf("QueryInterface attempts = %d, want 1", got) }
			if got := releaseAttempts.Load(); got != 2 { t.Fatalf("Release attempts = %d, want 2", got) }
		})
	}
}

func TestNativeAutomationQueryInterfaceHRESULTAndNullOutputCleanup(t *testing.T) {
	originalQuery := nativeCOMQueryInterfaceCall
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMQueryInterfaceCall = originalQuery; nativeCOMReleaseCall = originalRelease }()
	tests := []struct {
		name string
		hresult uintptr
		writeOutput bool
		panicFirstRelease bool
		wantReleaseAttempts int32
		wantRetryableCleanup bool
	}{
		{name: "failed HRESULT without output", hresult: uintptr(uint32(0x80004005))},
		{name: "failed HRESULT releases unexpected output", hresult: uintptr(uint32(0x80004005)), writeOutput: true, wantReleaseAttempts: 1},
		{name: "failed HRESULT retains output after Release panic", hresult: uintptr(uint32(0x80004005)), writeOutput: true, panicFirstRelease: true, wantReleaseAttempts: 2, wantRetryableCleanup: true},
		{name: "successful HRESULT with NULL output", hresult: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pointer, keepAlive := newFakeNativeAutomationReferencePointer(); defer keepAlive()
			output, keepOutputAlive := newFakeNativeAutomationReferencePointer(); defer keepOutputAlive()
			var releases atomic.Int32
			nativeCOMQueryInterfaceCall = func(function, got, iid, result uintptr) uintptr {
				if got != pointer { t.Errorf("QueryInterface pointer = %#x, want %#x", got, pointer) }
				if test.writeOutput { *(*uintptr)(unsafe.Pointer(result)) = output }
				return test.hresult
			}
			nativeCOMReleaseCall = func(function, got uintptr) {
				if got != output { t.Errorf("Release pointer = %#x, want output %#x", got, output) }
				if releases.Add(1) == 1 && test.panicFirstRelease { panic(errors.New("injected compensating Release panic")) }
			}
			result, err := queryNativeAutomationInterface(pointer, nativeCOMIIDUnknown)
			if test.hresult == 0 && !test.writeOutput {
				if err == nil || !strings.Contains(err.Error(), "succeeded with NULL interface") { t.Fatalf("QueryInterface error = %v, want successful-NULL diagnostic", err) }
				if result != 0 { t.Fatalf("result = %#x, want zero", result) }
				return
			}
			if err == nil { t.Fatal("QueryInterface succeeded for failing HRESULT") }
			if result != 0 { t.Fatalf("failed QueryInterface result = %#x, want zero", result) }
			if !strings.Contains(err.Error(), "HRESULT") { t.Fatalf("error = %v, want HRESULT diagnostic", err) }
			if test.wantRetryableCleanup {
				var cleanupErr *NativeAutomationQueryInterfaceError
				if !errors.As(err, &cleanupErr) { t.Fatalf("error type %T, want retryable query cleanup error", err) }
				if cleanupErr.Cleanup == nil { t.Fatal("retryable cleanup scope is nil") }
				if retryErr := cleanupErr.RetryCleanup(); retryErr != nil { t.Fatalf("RetryCleanup: %v", retryErr) }
			}
			if got := releases.Load(); got != test.wantReleaseAttempts { t.Fatalf("Release attempts = %d, want %d", got, test.wantReleaseAttempts) }
		})
	}
}
