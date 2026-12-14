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
    nativeMTAInitializeCOMCall = func() (uintptr, error) {
        hr, _, callErr := nativeCOMCoInitializeEx.Call(0, nativeCOMInitMultiThreaded)
        return hr, callErr
    }
    nativeMTABeforeTaskRunCall = func() {}
    nativeMTAUninitializeCOMCall = func() { nativeCOMCoUninitialize.Call() }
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
    ErrNativeAutomationMTAWorkerPanicked = errors.New("native Automation MTA worker panicked")
    ErrNativeAutomationMTAWorkerExitedBeforeReady = errors.New("native Automation MTA worker exited before readiness")
)

// NativeAutomationMTA serializes callbacks on one OS thread initialized as a
// COM multithreaded apartment. Create, use, and release apartment-bound COM
// references inside Do callbacks. It does not marshal pointers from another
// apartment; callers must use COM marshaling to transfer interface ownership.
type NativeAutomationMTA struct {
    mu sync.Mutex
    cond *sync.Cond
    queue []nativeAutomationApartmentTask
    inFlight *nativeAutomationApartmentTask
    closed bool
    terminalErr error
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
    select {
    case err := <-apartment.ready:
        if err != nil {
            <-apartment.done
            return nil, err
        }
        return apartment, nil
    case <-apartment.done:
        apartment.mu.Lock()
        err := apartment.terminalErr
        apartment.mu.Unlock()
        if err == nil {
            err = ErrNativeAutomationMTAWorkerExitedBeforeReady
        }
        return nil, err
    }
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
    apartment.mu.Lock()
    terminalErr := apartment.terminalErr
    apartment.mu.Unlock()
    return terminalErr
}

func (apartment *NativeAutomationMTA) currentThread() bool {
    if apartment == nil || apartment.threadID == 0 { return false }
    // Once the worker exits its thread ID may be recycled by the OS, so an
    // unrelated goroutine could match it. done closes before UnlockOSThread,
    // which makes this guard race-free.
    select {
    case <-apartment.done:
        return false
    default:
    }
    threadID, _, _ := nativeCOMGetCurrentThreadID.Call()
    return uint32(threadID) == apartment.threadID
}

func (apartment *NativeAutomationMTA) loop() {
    runtime.LockOSThread()
    defer runtime.UnlockOSThread()
    defer close(apartment.done)

    defer func() {
        value := recover()
        if value == nil {
            // Normal return, including the deferred CoUninitialize completing
            // cleanly. recover also returns nil here, so the failure branch
            // must not treat a clean shutdown as a worker panic.
            return
        }
        err := fmt.Errorf("%w: %v", ErrNativeAutomationMTAWorkerPanicked, value)
        apartment.mu.Lock()
        pending := apartment.queue
        apartment.queue = nil
        inFlight := apartment.inFlight
        apartment.inFlight = nil
        apartment.closed = true
        apartment.terminalErr = err
        apartment.cond.Broadcast()
        apartment.mu.Unlock()
        if inFlight != nil {
            select { case inFlight.done <- err: default: }
        }
        for _, task := range pending {
            select { case task.done <- err: default: }
        }
    }()

    threadID, _, _ := nativeCOMGetCurrentThreadID.Call()
    apartment.threadID = uint32(threadID)
    hr, callErr := nativeMTAInitializeCOMCall()
    if int32(uint32(hr)) < 0 {
        initErr := fmt.Errorf("CoInitializeEx(COINIT_MULTITHREADED) failed: HRESULT %#x: %v", uint32(hr), callErr)
        apartment.mu.Lock()
        apartment.closed = true
        apartment.terminalErr = initErr
        apartment.cond.Broadcast()
        apartment.mu.Unlock()
        apartment.ready <- initErr
        return
    }
    defer runNativeCOMUninitialize(nativeMTAUninitializeCOMCall)
    apartment.ready <- nil

    for {
        apartment.mu.Lock()
        for len(apartment.queue) == 0 && !apartment.closed {
            apartment.cond.Wait()
        }
        if len(apartment.queue) == 0 && apartment.closed {
            apartment.mu.Unlock()
            return
        }
        task := apartment.queue[0]
        copy(apartment.queue, apartment.queue[1:])
        apartment.queue[len(apartment.queue)-1] = nativeAutomationApartmentTask{}
        apartment.queue = apartment.queue[:len(apartment.queue)-1]
        apartment.inFlight = &task
        apartment.mu.Unlock()

        nativeMTABeforeTaskRunCall()
        taskErr := runNativeAutomationApartmentTask(task.run)
        select { case task.done <- taskErr: default: }
        apartment.mu.Lock()
        apartment.inFlight = nil
        apartment.mu.Unlock()
    }
}

func runNativeAutomationApartmentTask(fn func() error) error {
    return runNativeAutomationCallback("native Automation apartment task", fn)
}

// runNativeCOMUninitialize runs the injectable CoUninitialize seam but never
// leaves the OS thread inside a COM apartment. The worker thread is handed
// back to the Go runtime's M pool, so an abandoned apartment there makes every
// later CoInitializeEx on that thread fail with RPC_E_CHANGED_MODE. The panic
// still propagates so the worker recovery boundary can report it.
func runNativeCOMUninitialize(call func()) {
    completed := false
    defer func() {
        if !completed {
            nativeCOMCoUninitialize.Call()
        }
    }()
    call()
    completed = true
}

