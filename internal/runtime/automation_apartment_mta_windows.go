//go:build windows && amd64

package runtime

import (
    "errors"
    "fmt"
    "runtime"
    "sync"
    "syscall"
)

var (
    nativeCOMOle32 = syscall.NewLazyDLL("ole32.dll")
    nativeCOMCoInitializeEx = nativeCOMOle32.NewProc("CoInitializeEx")
    nativeCOMCoUninitialize = nativeCOMOle32.NewProc("CoUninitialize")
    nativeCOMKernel32 = syscall.NewLazyDLL("kernel32.dll")
    nativeCOMGetCurrentThreadID = nativeCOMKernel32.NewProc("GetCurrentThreadId")
)

const nativeCOMInitMultiThreaded = 0x0

// NativeAutomationCallbackPanicError preserves panic payloads crossing a
// native Automation callback boundary. Value may be nil for panic(nil).
type NativeAutomationCallbackPanicError struct {
	Operation string
	Value any
}

func (err *NativeAutomationCallbackPanicError) Error() string {
	if err == nil {
		return "native Automation callback panicked"
	}
	if err.Operation == "" {
		return fmt.Sprintf("native Automation callback panicked: %v", err.Value)
	}
	return fmt.Sprintf("%s panicked: %v", err.Operation, err.Value)
}

func (err *NativeAutomationCallbackPanicError) Unwrap() error {
	if err == nil {
		return nil
	}
	cause, _ := err.Value.(error)
	return cause
}

// runNativeAutomationCallback converts callback panics into typed errors.
// The completion flag is required because recover may return nil for
// panic(nil) when GODEBUG=panicnil=1.
func runNativeAutomationCallback(operation string, fn func() error) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &NativeAutomationCallbackPanicError{Operation: operation, Value: recover()}
		}
	}()
	err = fn()
	completed = true
	return err
}

var (
    ErrNativeAutomationApartmentClosed = errors.New("native Automation apartment is closed")
    ErrNativeAutomationApartmentCloseFromWorker = errors.New("cannot close native Automation apartment from its worker thread")
)

// NativeAutomationMTA serializes callbacks on one OS thread initialized as a
// COM multithreaded apartment. Create, use, and release apartment-bound COM
// references inside Do callbacks. It does not marshal pointers from another
// apartment; callers must use COM marshaling to transfer interface ownership.
type NativeAutomationMTA struct {
    mu sync.Mutex
    cond *sync.Cond
    queue []nativeAutomationApartmentTask
    closed bool
    ready chan error
    done chan struct{}
    threadID uint32
}

type nativeAutomationApartmentTask struct {
    run func() error
    done chan error
    // shutdown marks the final STA task. Its failure reopens the apartment
    // instead of terminating the worker with native resources still owned.
    shutdown bool
}

// NewNativeAutomationMTA starts a dedicated locked OS thread and initializes
// COM with COINIT_MULTITHREADED before returning.
func NewNativeAutomationMTA() (*NativeAutomationMTA, error) {
    apartment := &NativeAutomationMTA{ready: make(chan error, 1), done: make(chan struct{})}
    apartment.cond = sync.NewCond(&apartment.mu)
    go apartment.loop()
    if err := <-apartment.ready; err != nil {
        <-apartment.done
        return nil, err
    }
    return apartment, nil
}

// Do executes fn on the apartment thread and waits for its result. Reentrant
// calls made by fn on the same apartment execute inline to avoid self-deadlock.
func (apartment *NativeAutomationMTA) Do(fn func() error) error {
    if apartment == nil { return errors.New("nil native Automation apartment") }
    if fn == nil { return errors.New("nil native Automation apartment task") }
    if apartment.currentThread() { return runNativeAutomationApartmentTask(fn) }
    task := nativeAutomationApartmentTask{run: fn, done: make(chan error, 1)}
    apartment.mu.Lock()
    if apartment.closed { apartment.mu.Unlock(); return ErrNativeAutomationApartmentClosed }
    apartment.queue = append(apartment.queue, task)
    apartment.cond.Signal()
    apartment.mu.Unlock()
    return <-task.done
}

// WithResourceScope creates a call scope inside the apartment callback and
// closes it before the callback returns. This guarantees native cleanup
// callbacks registered in the scope run on the same apartment thread.
func (apartment *NativeAutomationMTA) WithResourceScope(fn func(*AutomationResourceScope) error) error {
    if fn == nil { return errors.New("nil Automation resource scope callback") }
    return apartment.Do(func() error {
        scope := &AutomationResourceScope{}
        callbackErr := runNativeAutomationCallback("native Automation MTA resource callback", func() error {
            return fn(scope)
        })
        return errors.Join(callbackErr, scope.Close())
    })
}
// WithDispatchReference acquires and uses one owned IDispatch reference entirely
// inside this MTA. acquire must return a wrapper owning exactly one reference;
// it is called on the apartment thread, as is the callback and the final Release.
// This avoids transferring raw interface pointers or Go wrappers between
// apartments. Cross-apartment acquisition still requires COM marshaling.
func (apartment *NativeAutomationMTA) WithDispatchReference(
	acquire func() (*NativeAutomationDispatchReference, error),
	fn func(*NativeAutomationDispatchReference) error,
) error {
	if acquire == nil {
		return errors.New("nil IDispatch reference acquisition callback")
	}
	if fn == nil {
		return errors.New("nil IDispatch reference callback")
	}
	return apartment.WithResourceScope(func(scope *AutomationResourceScope) error {
		reference, err := acquire()
		if err != nil {
			if reference != nil {
				err = errors.Join(err, reference.Close())
			}
			return err
		}
		if reference == nil {
			return errors.New("IDispatch acquisition returned a nil reference")
		}
		if err := reference.Register(scope); err != nil {
			return err
		}
		return fn(reference)
	})
}

// Close stops accepting work, drains queued tasks, and calls CoUninitialize
// on the same OS thread that called CoInitializeEx. It is safe to call twice.
func (apartment *NativeAutomationMTA) Close() error {
    if apartment == nil { return nil }
    if apartment.currentThread() { return ErrNativeAutomationApartmentCloseFromWorker }
    apartment.mu.Lock()
    apartment.closed = true
    apartment.cond.Broadcast()
    apartment.mu.Unlock()
    <-apartment.done
    return nil
}

func (apartment *NativeAutomationMTA) currentThread() bool {
    if apartment == nil || apartment.threadID == 0 { return false }
    threadID, _, _ := nativeCOMGetCurrentThreadID.Call()
    return uint32(threadID) == apartment.threadID
}

func (apartment *NativeAutomationMTA) loop() {
    runtime.LockOSThread()
    defer runtime.UnlockOSThread()
    defer close(apartment.done)
    threadID, _, _ := nativeCOMGetCurrentThreadID.Call()
    apartment.threadID = uint32(threadID)
    hr, _, callErr := nativeCOMCoInitializeEx.Call(0, nativeCOMInitMultiThreaded)
    if int32(uint32(hr)) < 0 {
        apartment.ready <- fmt.Errorf("CoInitializeEx(COINIT_MULTITHREADED) failed: HRESULT %#x: %v", uint32(hr), callErr)
        return
    }
    apartment.ready <- nil
    defer nativeCOMCoUninitialize.Call()
    for {
        apartment.mu.Lock()
        for len(apartment.queue) == 0 && !apartment.closed { apartment.cond.Wait() }
        if len(apartment.queue) == 0 && apartment.closed { apartment.mu.Unlock(); return }
        task := apartment.queue[0]
        copy(apartment.queue, apartment.queue[1:])
        apartment.queue[len(apartment.queue)-1] = nativeAutomationApartmentTask{}
        apartment.queue = apartment.queue[:len(apartment.queue)-1]
        apartment.mu.Unlock()
        task.done <- runNativeAutomationApartmentTask(task.run)
    }
}

func runNativeAutomationApartmentTask(fn func() error) error {
    return runNativeAutomationCallback("native Automation apartment task", fn)
}

