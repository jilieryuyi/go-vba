//go:build windows && amd64

package runtime

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	nativeSTAUser32 = syscall.NewLazyDLL("user32.dll")
	nativeSTAPeekMessage = nativeSTAUser32.NewProc("PeekMessageW")
	nativeSTATranslateMessage = nativeSTAUser32.NewProc("TranslateMessage")
	nativeSTADispatchMessage = nativeSTAUser32.NewProc("DispatchMessageW")
	nativeSTAMsgWaitForMultipleObjectsEx = nativeSTAUser32.NewProc("MsgWaitForMultipleObjectsEx")
	nativeSTAPostThreadMessage = nativeSTAUser32.NewProc("PostThreadMessageW")
)

const (
	nativeSTAWMApp = 0x8000
	nativeSTAWakeMessage = nativeSTAWMApp + 0x31
	nativeSTAWMQuit = 0x0012
	nativeSTAQSAIlInput = 0x04FF
	nativeSTAWaitTimeoutMS = 100
	nativeSTAMWMOInputAvailable = 0x0004
	nativeSTAPMRemove = 0x0001
	nativeSTAwaitObject0 = 0
	nativeSTAwaitFailed = 0xFFFFFFFF
)

// nativeSTAMessage matches MSG on Windows/amd64.
type nativeSTAMessage struct {
	hwnd uintptr
	message uint32
	_padding uint32
	wParam uintptr
	lParam uintptr
	time uint32
	pointX int32
	pointY int32
	private uint32
}

var (
	ErrNativeAutomationSTAPostFailed = errors.New("failed to post STA apartment wake message")
	ErrNativeAutomationSTAMessagePumpFailed = errors.New("native Automation STA message pump failed")
	ErrNativeAutomationSTAWorkerPanicked = errors.New("native Automation STA worker panicked")
	ErrNativeAutomationSTAWorkerExitedBeforeReady = errors.New("native Automation STA worker exited before readiness")
	nativeSTAPostThreadMessageCall = func(threadID uint32) error {
		ok, _, callErr := nativeSTAPostThreadMessage.Call(uintptr(threadID), nativeSTAWakeMessage, 0, 0)
		if ok == 0 {
			return fmt.Errorf("%w: %v", ErrNativeAutomationSTAPostFailed, callErr)
		}
		return nil
	}
	nativeSTAMsgWaitCall = func() (uintptr, error) {
		result, _, callErr := nativeSTAMsgWaitForMultipleObjectsEx.Call(
			0, 0, nativeSTAWaitTimeoutMS, nativeSTAQSAIlInput, nativeSTAMWMOInputAvailable,
		)
		return result, callErr
	}
	nativeSTAInitializeCOMCall = func() (uintptr, error) {
		hr, _, callErr := nativeCOMCoInitializeEx.Call(0, 0x2)
		return hr, callErr
	}
	nativeSTABeforeTaskRunCall = func() {}
	nativeSTAUninitializeCOMCall = func() { nativeCOMCoUninitialize.Call() }
)

// NativeAutomationSTA owns a dedicated STA thread with a Windows message pump.
// COM interface acquisition, use, and release must occur inside Do callbacks
// unless the interface is explicitly marshaled through COM.
type NativeAutomationSTA struct {
	closeMu sync.Mutex
	mu sync.Mutex
	queue []nativeAutomationApartmentTask
	inFlight *nativeAutomationApartmentTask
	closed bool
	terminalErr error
	ready chan error
	done chan struct{}
	threadID uint32
	activeEventCallbacks int
}

// NewNativeAutomationSTA starts a locked OS thread, initializes COM as STA,
// creates its Windows message queue, and starts pumping messages.
func NewNativeAutomationSTA() (*NativeAutomationSTA, error) {
	apartment := &NativeAutomationSTA{ready: make(chan error, 1), done: make(chan struct{})}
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
			err = ErrNativeAutomationSTAWorkerExitedBeforeReady
		}
		return nil, err
	}
}

// Do synchronously runs fn on the STA thread. Reentrant calls execute inline.
func (apartment *NativeAutomationSTA) Do(fn func() error) error {
	if apartment == nil {
		return errors.New("nil native Automation STA")
	}
	if fn == nil {
		return errors.New("nil native Automation STA task")
	}
	if apartment.currentThread() {
		return runNativeAutomationApartmentTask(fn)
	}
	task := nativeAutomationApartmentTask{run: fn, done: make(chan error, 1)}
	apartment.mu.Lock()
	if apartment.closed {
		apartment.mu.Unlock()
		return ErrNativeAutomationApartmentClosed
	}
	apartment.queue = append(apartment.queue, task)
	threadID := apartment.threadID
	if err := nativeSTAPostThreadMessageCall(threadID); err != nil {
		// Keep the task in the queue only if a wakeup was successfully posted.
		apartment.queue = apartment.queue[:len(apartment.queue)-1]
		apartment.mu.Unlock()
		return err
	}
	apartment.mu.Unlock()
	return <-task.done
}

// beginEventCallback admits a native Invoke callback into this apartment's
// shutdown accounting. It shares the admission lock with Close so shutdown
// cannot miss a callback that has started but has not yet submitted its Do task.
func (apartment *NativeAutomationSTA) beginEventCallback() bool {
	if apartment == nil {
		return false
	}
	apartment.mu.Lock()
	defer apartment.mu.Unlock()
	if apartment.closed {
		return false
	}
	apartment.activeEventCallbacks++
	return true
}

// endEventCallback releases the native Invoke lease after argument cleanup has
// completed, including any failed-Release enqueue operation.
func (apartment *NativeAutomationSTA) endEventCallback() {
	if apartment == nil {
		return
	}
	apartment.mu.Lock()
	if apartment.activeEventCallbacks > 0 {
		apartment.activeEventCallbacks--
	}
	apartment.mu.Unlock()
}

// WithResourceScope binds all registered cleanup to this STA callback.
func (apartment *NativeAutomationSTA) WithResourceScope(fn func(*AutomationResourceScope) error) error {
	if fn == nil {
		return errors.New("nil Automation resource scope callback")
	}
	return apartment.Do(func() error {
		scope := &AutomationResourceScope{}
		callbackErr := runNativeAutomationCallback("native Automation STA resource callback", func() error {
			return fn(scope)
		})
		return errors.Join(callbackErr, scope.Close())
	})
}

// WithDispatchReference acquires, uses, and releases one owned IDispatch
// reference entirely inside this STA's callback and resource scope.
func (apartment *NativeAutomationSTA) WithDispatchReference(
	acquire func() (*NativeAutomationDispatchReference, error),
	fn func(*NativeAutomationDispatchReference) error,
) error {
	if acquire == nil { return errors.New("nil IDispatch reference acquisition callback") }
	if fn == nil { return errors.New("nil IDispatch reference callback") }
	return apartment.WithResourceScope(func(scope *AutomationResourceScope) error {
		reference, err := acquire()
		if err != nil {
			if reference != nil { err = errors.Join(err, reference.Close()) }
			return err
		}
		if reference == nil { return errors.New("IDispatch acquisition returned a nil reference") }
		if err := reference.Register(scope); err != nil { return err }
		return fn(reference)
	})
}

// Close rejects new tasks, drains accepted tasks, and uninitializes COM on
// the STA thread. It must not be called from inside a STA callback.
func (apartment *NativeAutomationSTA) Close() error {
	if apartment == nil {
		return nil
	}
	if apartment.currentThread() {
		return ErrNativeAutomationApartmentCloseFromWorker
	}

	apartment.closeMu.Lock()
	defer apartment.closeMu.Unlock()

	apartment.mu.Lock()
	if apartment.closed {
		apartment.mu.Unlock()
		<-apartment.done
		apartment.mu.Lock()
		terminalErr := apartment.terminalErr
		apartment.mu.Unlock()
		return terminalErr
	}
	// Make shutdown the final accepted task under the same lock that closes
	// admission. The worker drains earlier tasks first, then retries retained
	// callback-scoped COM leases on the owning STA. A failed retry reopens the
	// apartment rather than exiting with native ownership stranded.
	task := nativeAutomationApartmentTask{
		run: func() error {
			apartment.mu.Lock()
			activeCallbacks := apartment.activeEventCallbacks
			apartment.mu.Unlock()
			if activeCallbacks != 0 {
				return fmt.Errorf("close STA with %d active COM event callbacks", activeCallbacks)
			}
			if err := retryNativeAutomationEventByRefCleanupOnSTA(apartment); err != nil {
				return fmt.Errorf("close STA with pending event ByRef cleanup: %w", err)
			}
			return nil
		},
		done: make(chan error, 1),
		shutdown: true,
	}
	apartment.queue = append(apartment.queue, task)
	apartment.closed = true
	if err := nativeSTAPostThreadMessageCall(apartment.threadID); err != nil {
		// The shutdown task has not been accepted by the message pump. Remove
		// only this final task and reopen admission so callers can retry Close.
		apartment.queue = apartment.queue[:len(apartment.queue)-1]
		apartment.closed = false
		apartment.mu.Unlock()
		return err
	}
	apartment.mu.Unlock()

	if err := <-task.done; err != nil {
		return err
	}
	<-apartment.done
	// The worker may fail during deferred COM teardown after the shutdown
	// task has already reported success. Observe the terminal worker result
	// only after done closes so teardown panics cannot be reported as success.
	apartment.mu.Lock()
	terminalErr := apartment.terminalErr
	apartment.mu.Unlock()
	return terminalErr
}

func (apartment *NativeAutomationSTA) currentThread() bool {
	if apartment == nil || apartment.threadID == 0 {
		return false
	}
	// Once the worker exits its thread ID may be recycled by the OS, so an
	// unrelated goroutine could match it. done closes before UnlockOSThread,
	// which makes this guard race-free.
	select {
	case <-apartment.done:
		return false
	default:
	}
	id, _, _ := nativeCOMGetCurrentThreadID.Call()
	return uint32(id) == apartment.threadID
}

func (apartment *NativeAutomationSTA) loop() {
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
		err := fmt.Errorf("%w: %v", ErrNativeAutomationSTAWorkerPanicked, value)
		apartment.mu.Lock()
		pending := apartment.queue
		apartment.queue = nil
		inFlight := apartment.inFlight
		apartment.inFlight = nil
		apartment.closed = true
		apartment.terminalErr = err
		apartment.mu.Unlock()
		if inFlight != nil {
			select {
			case inFlight.done <- err:
			default:
			}
		}
		for _, task := range pending {
			select {
			case task.done <- err:
			default:
			}
		}
	}()

	id, _, _ := nativeCOMGetCurrentThreadID.Call()
	apartment.threadID = uint32(id)
	hr, callErr := nativeSTAInitializeCOMCall() // COINIT_APARTMENTTHREADED
	if int32(uint32(hr)) < 0 {
		initErr := fmt.Errorf("CoInitializeEx(COINIT_APARTMENTTHREADED) failed: HRESULT %#x: %v", uint32(hr), callErr)
		apartment.mu.Lock()
		apartment.closed = true
		apartment.terminalErr = initErr
		apartment.mu.Unlock()
		apartment.ready <- initErr
		return
	}
	defer runNativeCOMUninitialize(nativeSTAUninitializeCOMCall)

	// Force creation of this thread's message queue before publishing readiness.
	var msg nativeSTAMessage
	nativeSTAPeekMessage.Call(uintptr(syscallPointer(&msg)), 0, 0, 0, 0)
	apartment.ready <- nil

	for {
		// Pop one task at a time. Keeping the active task visible to the
		// recovery boundary ensures a worker panic cannot strand its caller.
		apartment.mu.Lock()
		if len(apartment.queue) != 0 {
			task := apartment.queue[0]
			copy(apartment.queue, apartment.queue[1:])
			apartment.queue[len(apartment.queue)-1] = nativeAutomationApartmentTask{}
			apartment.queue = apartment.queue[:len(apartment.queue)-1]
			apartment.inFlight = &task
			apartment.mu.Unlock()

			nativeSTABeforeTaskRunCall()
			err := runNativeAutomationApartmentTask(task.run)
			if task.shutdown && err != nil {
				// Reopen admission before notifying Close, so a caller that
				// immediately retries cannot mistake this failed attempt for
				// an already-stopped worker.
				apartment.mu.Lock()
				apartment.closed = false
				apartment.mu.Unlock()
			}
			select {
			case task.done <- err:
			default:
			}
			apartment.mu.Lock()
			apartment.inFlight = nil
			apartment.mu.Unlock()
			continue
		}
		closed := apartment.closed
		apartment.mu.Unlock()
		if closed {
			// Admission is closed and no accepted task remains.
			return
		}

		result, waitErr := nativeSTAMsgWaitCall()
		if uint32(result) == nativeSTAwaitFailed {
			// A failed pump is terminal. Complete all accepted tasks rather
			// than leaving callers blocked forever.
			apartment.mu.Lock()
			pending := apartment.queue
			apartment.queue = nil
			apartment.closed = true
			err := fmt.Errorf("%w: MsgWaitForMultipleObjectsEx: %v", ErrNativeAutomationSTAMessagePumpFailed, waitErr)
			apartment.terminalErr = err
			apartment.mu.Unlock()
			for _, task := range pending {
				task.done <- err
			}
			return
		}
		for {
			removed, _, _ := nativeSTAPeekMessage.Call(uintptr(syscallPointer(&msg)), 0, 0, 0, nativeSTAPMRemove)
			if removed == 0 {
				break
			}
			if msg.message == nativeSTAWMQuit {
				apartment.mu.Lock()
				pending := apartment.queue
				apartment.queue = nil
				apartment.closed = true
				apartment.terminalErr = ErrNativeAutomationApartmentClosed
				apartment.mu.Unlock()
				for _, task := range pending {
					task.done <- ErrNativeAutomationApartmentClosed
				}
				return
			}
			nativeSTATranslateMessage.Call(uintptr(syscallPointer(&msg)))
			nativeSTADispatchMessage.Call(uintptr(syscallPointer(&msg)))
		}
	}
}

// syscallPointer keeps the Win32 MSG address conversion explicit.
func syscallPointer(message *nativeSTAMessage) uintptr {
	return uintptr(unsafe.Pointer(message))
}
