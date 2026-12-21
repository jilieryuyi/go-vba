//go:build windows && amd64

package runtime

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

type fakeNativeCOMObject struct {
	vtable []uintptr
	object [1]uintptr
}

func newFakeNativeCOMObject(slots int) (*fakeNativeCOMObject, uintptr) {
	object := &fakeNativeCOMObject{vtable: make([]uintptr, slots)}
	object.object[0] = uintptr(unsafe.Pointer(&object.vtable[0]))
	for i := range object.vtable { object.vtable[i] = uintptr(i+1) }
	return object, uintptr(unsafe.Pointer(&object.object[0]))
}

func TestNativeAutomationConnectionPointLifecycleOnSTA(t *testing.T) {
	sta, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer sta.Close()
	sourceObject, sourcePointer := newFakeNativeCOMObject(3)
	containerObject, containerPointer := newFakeNativeCOMObject(5)
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer func() { runtime.KeepAlive(sourceObject); runtime.KeepAlive(containerObject); runtime.KeepAlive(pointObject) }()
	source := &NativeAutomationInterfaceReference{pointer: sourcePointer}
	outgoingIID := NativeAutomationInterfaceID{Data1: 0xABCDEF01, Data2: 0x1234}
	var mu sync.Mutex
	var queryThread, findThread, adviseThread, unadviseThread uint32
	containerReleases, pointReleases := 0, 0
	originalQuery, originalFind := nativeCOMQueryInterfaceCall, nativeCOMFindConnectionPointCall
	originalAdvise, originalUnadvise := nativeCOMAdviseCall, nativeCOMUnadviseCall
	originalRelease := nativeCOMReleaseCall
	defer func() {
		nativeCOMQueryInterfaceCall, nativeCOMFindConnectionPointCall = originalQuery, originalFind
		nativeCOMAdviseCall, nativeCOMUnadviseCall = originalAdvise, originalUnadvise
		nativeCOMReleaseCall = originalRelease
	}()
	nativeCOMQueryInterfaceCall = func(function, pointer, iidPointer, result uintptr) uintptr {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		queryThread = uint32(id)
		if pointer != sourcePointer { t.Errorf("QI pointer=%#x want source %#x", pointer, sourcePointer) }
		got := *(*NativeAutomationInterfaceID)(unsafe.Pointer(iidPointer))
		if got != NativeAutomationIIDConnectionPointContainer { t.Errorf("QI IID=%+v", got) }
		*(*uintptr)(unsafe.Pointer(result)) = containerPointer
		return 0
	}
	nativeCOMFindConnectionPointCall = func(function, container, iidPointer, result uintptr) uintptr {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		findThread = uint32(id)
		if container != containerPointer { t.Errorf("container=%#x want %#x", container, containerPointer) }
		got := *(*NativeAutomationInterfaceID)(unsafe.Pointer(iidPointer))
		if got != outgoingIID { t.Errorf("outgoing IID=%+v want %+v", got, outgoingIID) }
		*(*uintptr)(unsafe.Pointer(result)) = pointPointer
		return 0
	}
	nativeCOMAdviseCall = func(function, point, sink, cookie uintptr) uintptr {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		adviseThread = uint32(id)
		if point != pointPointer || sink == 0 { t.Errorf("Advise point=%#x sink=%#x", point, sink) }
		*(*uint32)(unsafe.Pointer(cookie)) = 73
		return 0
	}
	nativeCOMUnadviseCall = func(function, point, cookie uintptr) uintptr {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		unadviseThread = uint32(id)
		if point != pointPointer || cookie != 73 { t.Errorf("Unadvise point=%#x cookie=%d", point, cookie) }
		return 0
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		mu.Lock()
		defer mu.Unlock()
		switch pointer {
		case containerPointer: containerReleases++
		case pointPointer: pointReleases++
		case sourcePointer:
		default: t.Errorf("unexpected COM Release %#x", pointer)
		}
	}
	var point *NativeAutomationConnectionPoint
	var subscription *NativeAutomationEventSubscription
	err = sta.Do(func() error {
		var err error
		point, err = findNativeAutomationConnectionPoint(source, outgoingIID)
		if err != nil { return err }
		subscription, err = point.Advise(sourcePointer)
		return err
	})
	if err != nil { t.Fatal(err) }
	if subscription.Cookie() != 73 { t.Fatalf("cookie=%d want=73", subscription.Cookie()) }
	if err := sta.CloseConnectionPoint(point); !errors.Is(err, ErrNativeAutomationConnectionPointHasSubscriptions) {
		t.Fatalf("Close with active subscription error=%v", err)
	}
	if err := sta.UnadviseEventSubscription(subscription); err != nil { t.Fatal(err) }
	if subscription.Cookie() != 0 { t.Fatal("cookie not cleared after Unadvise") }
	if err := sta.CloseConnectionPoint(point); err != nil { t.Fatal(err) }
	if err := sta.Do(func() error { return source.Close() }); err != nil { t.Fatal(err) }
	if queryThread != sta.threadID || findThread != sta.threadID || adviseThread != sta.threadID || unadviseThread != sta.threadID {
		t.Fatalf("thread affinity mismatch: QI=%d Find=%d Advise=%d Unadvise=%d STA=%d", queryThread, findThread, adviseThread, unadviseThread, sta.threadID)
	}
	if containerReleases != 1 || pointReleases != 1 { t.Fatalf("Release counts container=%d point=%d", containerReleases, pointReleases) }
}

func TestNativeAutomationEventSubscriptionUnadviseFailureIsRetryable(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer, activeSubscriptions: 1}
	subscription := &NativeAutomationEventSubscription{connectionPoint: point, cookie: 19}
	originalUnadvise := nativeCOMUnadviseCall
	defer func() { nativeCOMUnadviseCall = originalUnadvise }()
	calls := 0
	nativeCOMUnadviseCall = func(function, pointer, cookie uintptr) uintptr {
		calls++
		if calls == 1 { return 0x80004005 }
		return 0
	}
	if err := subscription.Unadvise(); err == nil { t.Fatal("expected first Unadvise failure") }
	if subscription.Cookie() != 19 { t.Fatal("failed Unadvise discarded cookie") }
	if point.activeSubscriptions != 1 { t.Fatal("failed Unadvise decremented active subscription count") }
	if err := point.Close(); !errors.Is(err, ErrNativeAutomationConnectionPointHasSubscriptions) {
		t.Fatalf("Close while subscription pending error=%v", err)
	}
	if err := subscription.Unadvise(); err != nil { t.Fatal(err) }
	if subscription.Cookie() != 0 || point.activeSubscriptions != 0 { t.Fatal("successful retry did not clear subscription") }
	if calls != 2 { t.Fatalf("Unadvise calls=%d want=2", calls) }
}

func TestNativeAutomationConnectionPointAdviseFailureRetainsCookieForCleanup(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	originalAdvise, originalUnadvise := nativeCOMAdviseCall, nativeCOMUnadviseCall
	defer func() { nativeCOMAdviseCall, nativeCOMUnadviseCall = originalAdvise, originalUnadvise }()
	nativeCOMAdviseCall = func(function, pointer, sink, cookie uintptr) uintptr {
		*(*uint32)(unsafe.Pointer(cookie)) = 29
		return 0x80004005
	}
	unadviseCalls := 0
	nativeCOMUnadviseCall = func(function, pointer, cookie uintptr) uintptr {
		unadviseCalls++
		if cookie != 29 { t.Errorf("cleanup cookie=%d want=29", cookie) }
		return 0
	}
	_, err := point.Advise(0x1234)
	var adviseErr *NativeAutomationAdviseError
	if !errors.As(err, &adviseErr) { t.Fatalf("Advise error=%v want NativeAutomationAdviseError", err) }
	if adviseErr.Subscription == nil || adviseErr.Subscription.Cookie() != 29 { t.Fatal("failed Advise did not retain returned cookie") }
	if point.activeSubscriptions != 1 { t.Fatalf("active subscriptions=%d want=1", point.activeSubscriptions) }
	if err := adviseErr.RetryCleanup(); err != nil { t.Fatal(err) }
	if unadviseCalls != 1 || point.activeSubscriptions != 0 { t.Fatalf("cleanup calls=%d active=%d", unadviseCalls, point.activeSubscriptions) }
}

func TestNativeAutomationFindConnectionPointPanicStillReleasesContainer(t *testing.T) {
	sta, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer sta.Close()
	sourceObject, sourcePointer := newFakeNativeCOMObject(3)
	containerObject, containerPointer := newFakeNativeCOMObject(5)
	defer runtime.KeepAlive(sourceObject)
	defer runtime.KeepAlive(containerObject)
	source := &NativeAutomationInterfaceReference{pointer: sourcePointer}
	originalQuery, originalFind, originalRelease := nativeCOMQueryInterfaceCall, nativeCOMFindConnectionPointCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMQueryInterfaceCall, nativeCOMFindConnectionPointCall = originalQuery, originalFind
		nativeCOMReleaseCall = originalRelease
	}()
	nativeCOMQueryInterfaceCall = func(function, pointer, iid, result uintptr) uintptr {
		*(*uintptr)(unsafe.Pointer(result)) = containerPointer
		return 0
	}
	nativeCOMFindConnectionPointCall = func(function, container, iid, result uintptr) uintptr {
		panic("simulated COM call panic")
	}
	releases := 0
	nativeCOMReleaseCall = func(function, pointer uintptr) { if pointer == containerPointer { releases++ } }
	if _, err := sta.FindConnectionPoint(source, NativeAutomationInterfaceID{Data1: 7}); err == nil {
		t.Fatal("expected FindConnectionPoint panic to become an error")
	}
	if releases != 1 { t.Fatalf("container Release count=%d want=1", releases) }
	if err := sta.Do(func() error { return source.Close() }); err != nil { t.Fatal(err) }
}


func TestNativeAutomationFindConnectionPointFailedHRESULTRetainsUnexpectedOutputRelease(t *testing.T) {
	sta, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer sta.Close()
	sourceObject, sourcePointer := newFakeNativeCOMObject(3)
	containerObject, containerPointer := newFakeNativeCOMObject(5)
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(sourceObject)
	defer runtime.KeepAlive(containerObject)
	defer runtime.KeepAlive(pointObject)
	source := &NativeAutomationInterfaceReference{pointer: sourcePointer}

	originalQuery, originalFind, originalRelease := nativeCOMQueryInterfaceCall, nativeCOMFindConnectionPointCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMQueryInterfaceCall, nativeCOMFindConnectionPointCall = originalQuery, originalFind
		nativeCOMReleaseCall = originalRelease
	}()

	nativeCOMQueryInterfaceCall = func(function, pointer, iid, result uintptr) uintptr {
		*(*uintptr)(unsafe.Pointer(result)) = containerPointer
		return 0
	}
	const failedHRESULT = uintptr(0x80004005)
	nativeCOMFindConnectionPointCall = func(function, container, iid, result uintptr) uintptr {
		if container != containerPointer { t.Errorf("container=%#x want=%#x", container, containerPointer) }
		*(*uintptr)(unsafe.Pointer(result)) = pointPointer
		return failedHRESULT
	}
	panicCause := errors.New("injected IConnectionPoint Release panic")
	var sourceReleases, containerReleases, pointReleases int
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		switch pointer {
		case sourcePointer:
			sourceReleases++
		case containerPointer:
			containerReleases++
		case pointPointer:
			pointReleases++
			if pointReleases == 1 { panic(panicCause) }
		default:
			t.Errorf("unexpected Release pointer %#x", pointer)
		}
	}

	_, err = sta.FindConnectionPoint(source, NativeAutomationInterfaceID{Data1: 7})
	if err == nil || !strings.Contains(err.Error(), "HRESULT 0x80004005") || !errors.Is(err, panicCause) {
		t.Fatalf("FindConnectionPoint error=%v want failed HRESULT and retained output Release panic", err)
	}
	var cleanupErr *NativeAutomationReferenceCleanupError
	if !errors.As(err, &cleanupErr) { t.Fatalf("error type=%T want *NativeAutomationReferenceCleanupError", err) }
	if containerReleases != 1 || pointReleases != 1 {
		t.Fatalf("initial Release attempts: container=%d point=%d want=1/1", containerReleases, pointReleases)
	}
	if err := sta.Do(func() error { return cleanupErr.RetryCleanup() }); err != nil {
		t.Fatalf("retry unexpected IConnectionPoint Release on source STA: %v", err)
	}
	if containerReleases != 1 || pointReleases != 2 {
		t.Fatalf("Release attempts after retry: container=%d point=%d want=1/2", containerReleases, pointReleases)
	}
	if err := sta.Do(func() error { return source.Close() }); err != nil { t.Fatalf("close source reference: %v", err) }
	if sourceReleases != 1 { t.Fatalf("source Release count=%d want=1", sourceReleases) }
}


func TestNativeAutomationEventSubscriptionRejectsConcurrentUnadviseAndRemainsRetryable(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer, activeSubscriptions: 1}
	subscription := &NativeAutomationEventSubscription{connectionPoint: point, cookie: 37}

	originalUnadvise, originalRelease := nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMUnadviseCall = originalUnadvise
		nativeCOMReleaseCall = originalRelease
	}()
	nativeCOMReleaseCall = func(function, pointer uintptr) {}
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls int
	nativeCOMUnadviseCall = func(function, pointer, cookie uintptr) uintptr {
		calls++
		close(entered)
		<-release
		return 0
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- subscription.Unadvise() }()
	<-entered

	if err := subscription.Unadvise(); err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatalf("concurrent Unadvise error=%v; want in-progress error", err)
	}
	if subscription.Cookie() != 37 {
		t.Fatalf("cookie during Unadvise=%d; want 37", subscription.Cookie())
	}
	if err := point.Close(); !errors.Is(err, ErrNativeAutomationConnectionPointHasSubscriptions) {
		t.Fatalf("Close during Unadvise error=%v; want active-subscription error", err)
	}

	close(release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first Unadvise: %v", err)
	}
	if subscription.Cookie() != 0 || point.activeSubscriptions != 0 {
		t.Fatalf("successful Unadvise left cookie=%d active=%d", subscription.Cookie(), point.activeSubscriptions)
	}
	if calls != 1 {
		t.Fatalf("native Unadvise calls=%d; want 1", calls)
	}
	if err := point.Close(); err != nil {
		t.Fatalf("Close after Unadvise: %v", err)
	}
}


func TestNativeAutomationEventSubscriptionUnadvisePanicIsRetryable(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer, activeSubscriptions: 1}
	subscription := &NativeAutomationEventSubscription{connectionPoint: point, cookie: 41}
	originalUnadvise := nativeCOMUnadviseCall
	defer func() { nativeCOMUnadviseCall = originalUnadvise }()
	calls := 0
	nativeCOMUnadviseCall = func(function, pointer, cookie uintptr) uintptr {
		calls++
		if calls == 1 {
			panic("simulated Unadvise panic")
		}
		return 0
	}

	if err := subscription.Unadvise(); err == nil || !strings.Contains(err.Error(), "panicked") {
		t.Fatalf("first Unadvise error=%v; want recovered panic error", err)
	}
	if subscription.Cookie() != 41 || point.activeSubscriptions != 1 {
		t.Fatalf("panic discarded ownership: cookie=%d active=%d", subscription.Cookie(), point.activeSubscriptions)
	}
	if err := subscription.Unadvise(); err != nil {
		t.Fatalf("retry Unadvise: %v", err)
	}
	if subscription.Cookie() != 0 || point.activeSubscriptions != 0 || calls != 2 {
		t.Fatalf("retry state cookie=%d active=%d calls=%d", subscription.Cookie(), point.activeSubscriptions, calls)
	}
}

func TestNativeAutomationConnectionPointAdvisePanicRetainsReturnedCookie(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	originalAdvise, originalUnadvise := nativeCOMAdviseCall, nativeCOMUnadviseCall
	defer func() {
		nativeCOMAdviseCall = originalAdvise
		nativeCOMUnadviseCall = originalUnadvise
	}()
	nativeCOMAdviseCall = func(function, pointer, sink, cookie uintptr) uintptr {
		*(*uint32)(unsafe.Pointer(cookie)) = 43
		panic("simulated Advise panic after cookie write")
	}
	unadviseCalls := 0
	nativeCOMUnadviseCall = func(function, pointer, cookie uintptr) uintptr {
		unadviseCalls++
		if cookie != 43 {
			t.Errorf("cleanup cookie=%d; want 43", cookie)
		}
		return 0
	}

	_, err := point.Advise(0x1234)
	var adviseErr *NativeAutomationAdviseError
	if !errors.As(err, &adviseErr) {
		t.Fatalf("Advise error=%v; want NativeAutomationAdviseError", err)
	}
	if adviseErr.Subscription == nil || adviseErr.Subscription.Cookie() != 43 {
		t.Fatal("panic after cookie write lost cleanup subscription")
	}
	if point.activeSubscriptions != 1 {
		t.Fatalf("active subscriptions=%d; want 1", point.activeSubscriptions)
	}
	if err := adviseErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if unadviseCalls != 1 || point.activeSubscriptions != 0 {
		t.Fatalf("cleanup calls=%d active=%d", unadviseCalls, point.activeSubscriptions)
	}
}

func TestNativeAutomationAdviseEventSinkRejectsNilArguments(t *testing.T) {
	iid := NativeAutomationInterfaceID{Data1: 0xAABBCCDD, Data2: 0x1122}
	sink, err := NewNativeAutomationEventSinkForInterface(iid, func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	if _, err := (*NativeAutomationSTA)(nil).AdviseEventSink(nil, sink); err == nil || !strings.Contains(err.Error(), "nil source STA") {
		t.Fatalf("nil STA error=%v, want nil source STA", err)
	}
	if _, err := (*NativeAutomationMTA)(nil).AdviseEventSink(nil, sink); err == nil || !strings.Contains(err.Error(), "nil source MTA") {
		t.Fatalf("nil MTA error=%v, want nil source MTA", err)
	}

	sta := &NativeAutomationSTA{}
	if _, err := sta.AdviseEventSink(nil, sink); err == nil || !strings.Contains(err.Error(), "nil IConnectionPoint") {
		t.Fatalf("nil STA connection point error=%v, want nil IConnectionPoint", err)
	}
	mta := &NativeAutomationMTA{}
	if _, err := mta.AdviseEventSink(nil, sink); err == nil || !strings.Contains(err.Error(), "nil IConnectionPoint") {
		t.Fatalf("nil MTA connection point error=%v, want nil IConnectionPoint", err)
	}
}

func TestNativeAutomationConnectionPointAdvisePanicNilRetainsCookie(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	originalAdvise, originalUnadvise := nativeCOMAdviseCall, nativeCOMUnadviseCall
	defer func() {
		nativeCOMAdviseCall = originalAdvise
		nativeCOMUnadviseCall = originalUnadvise
	}()
	nativeCOMAdviseCall = func(function, pointer, sink, cookie uintptr) uintptr {
		*(*uint32)(unsafe.Pointer(cookie)) = 47
		panic(nil)
	}
	unadviseCalls := 0
	nativeCOMUnadviseCall = func(function, pointer, cookie uintptr) uintptr {
		unadviseCalls++
		if cookie != 47 {
			t.Errorf("cleanup cookie=%d; want 47", cookie)
		}
		return 0
	}

	_, err := point.Advise(0x1234)
	var adviseErr *NativeAutomationAdviseError
	if !errors.As(err, &adviseErr) {
		t.Fatalf("Advise error=%v; want NativeAutomationAdviseError", err)
	}
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Advise error %T does not preserve typed panic: %v", err, err)
	}
	if adviseErr.Subscription == nil || adviseErr.Subscription.Cookie() != 47 {
		t.Fatal("panic(nil) after cookie write lost cleanup subscription")
	}
	if err := adviseErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if unadviseCalls != 1 || point.activeSubscriptions != 0 {
		t.Fatalf("cleanup calls=%d active=%d", unadviseCalls, point.activeSubscriptions)
	}
}

func TestNativeAutomationConnectionPointUnadvisePanicRetainsCookieForRetry(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer, activeSubscriptions: 1}
	subscription := &NativeAutomationEventSubscription{connectionPoint: point, cookie: 53}
	originalUnadvise := nativeCOMUnadviseCall
	defer func() { nativeCOMUnadviseCall = originalUnadvise }()
	calls := 0
	nativeCOMUnadviseCall = func(function, pointer, cookie uintptr) uintptr {
		calls++
		if calls == 1 {
			panic(nil)
		}
		if cookie != 53 {
			t.Errorf("retry cookie=%d; want 53", cookie)
		}
		return 0
	}

	err := subscription.Unadvise()
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Unadvise error=%T %v; want NativeAutomationCallbackPanicError", err, err)
	}
	if subscription.Cookie() != 53 || point.activeSubscriptions != 1 {
		t.Fatalf("panic discarded subscription ownership: cookie=%d active=%d", subscription.Cookie(), point.activeSubscriptions)
	}
	if err := subscription.Unadvise(); err != nil {
		t.Fatalf("retry Unadvise: %v", err)
	}
	if subscription.Cookie() != 0 || point.activeSubscriptions != 0 || calls != 2 {
		t.Fatalf("retry state cookie=%d active=%d calls=%d", subscription.Cookie(), point.activeSubscriptions, calls)
	}
}


func TestNativeAutomationConnectionPointUnadviseDuringInvokeRetainsSinkUntilCallbackReturns(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)

	started := make(chan struct{})
	releaseHandler := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(releaseHandler) })

	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
		close(started)
		<-releaseHandler
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	pointer := sink.Pointer()
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}

	originalAdvise, originalUnadvise, originalRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAdviseCall = originalAdvise
		nativeCOMUnadviseCall = originalUnadvise
		nativeCOMReleaseCall = originalRelease
	}()
	nativeCOMAdviseCall = func(function, connectionPoint, sinkPointer, cookieOut uintptr) uintptr {
		if connectionPoint != pointPointer || sinkPointer != pointer {
			t.Errorf("Advise point=%#x sink=%#x", connectionPoint, sinkPointer)
		}
		*(*uint32)(unsafe.Pointer(cookieOut)) = 61
		nativeEventAddRef(sinkPointer) // Model the connection point's retained sink reference.
		return 0
	}
	nativeCOMUnadviseCall = func(function, connectionPoint, cookie uintptr) uintptr {
		if connectionPoint != pointPointer || cookie != 61 {
			t.Errorf("Unadvise point=%#x cookie=%d", connectionPoint, cookie)
		}
		nativeEventRelease(pointer) // Model COM dropping its subscription reference.
		return 0
	}
	nativeCOMReleaseCall = func(function, releasedPointer uintptr) {
		if releasedPointer != pointPointer {
			t.Errorf("unexpected connection point Release %#x", releasedPointer)
		}
	}

	subscription, err := point.Advise(pointer)
	if err != nil {
		t.Fatal(err)
	}
	if state := nativeEventState(pointer); state == nil || state.refs.Load() != 2 {
		t.Fatalf("references after Advise=%v; want 2", state)
	}

	invokeDone := make(chan uintptr, 1)
	go func() {
		nullIID := nativeCOMGUID{}
		invokeDone <- nativeEventInvoke(pointer, 72, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, 0, 0)
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight Invoke handler did not start")
	}

	if err := subscription.Unadvise(); err != nil {
		t.Fatalf("Unadvise during Invoke: %v", err)
	}
	if subscription.Cookie() != 0 || point.activeSubscriptions != 0 {
		t.Fatalf("Unadvise did not clear subscription: cookie=%d active=%d", subscription.Cookie(), point.activeSubscriptions)
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("close sink owner during Invoke: %v", err)
	}
	state := nativeEventState(pointer)
	if state == nil || state.refs.Load() != 1 {
		if state == nil {
			t.Fatal("sink was unregistered while the in-flight Invoke still owned a temporary reference")
		}
		t.Fatalf("references after Unadvise and owner Close=%d; want 1 in-flight reference", state.refs.Load())
	}

	releaseOnce.Do(func() { close(releaseHandler) })
	select {
	case hr := <-invokeDone:
		if hr != nativeCOMSOK {
			t.Fatalf("in-flight Invoke HRESULT=%#x; want S_OK", hr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight Invoke did not return after handler release")
	}
	if state := nativeEventState(pointer); state != nil {
		t.Fatalf("sink remained registered after final Invoke reference release: refs=%d", state.refs.Load())
	}
	if err := point.Close(); err != nil {
		t.Fatalf("close connection point after Unadvise: %v", err)
	}
}


func TestNativeAutomationConnectionPointLifecycleDuringSTAEventCallback(t *testing.T) {
	sta, err := NewNativeAutomationSTA()
	if err != nil { t.Fatalf("start source STA: %v", err) }
	defer sta.Close()

	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}

	var subscription *NativeAutomationEventSubscription
	started := make(chan struct{})
	releaseHandler := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(releaseHandler) })
	handlerResult := make(chan error, 1)

	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		return dispatchNativeAutomationEventOnApartment(sta, NativeAutomationEventMember{DISPID: 91}, call, func([]AutomationEventArgument) error {
			var callbackErr error
			if err := subscription.Unadvise(); err != nil {
				callbackErr = fmt.Errorf("Unadvise from owning STA callback: %w", err)
			}
			if callbackErr == nil {
				if err := point.Close(); err != nil {
					callbackErr = fmt.Errorf("close connection point from owning STA callback: %w", err)
				}
			}
			handlerResult <- callbackErr
			close(started)
			if callbackErr != nil { return callbackErr }
			<-releaseHandler
			return nil
		})
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	sinkPointer := sink.Pointer()
	if nativeEventState(sinkPointer) == nil { t.Fatal("event sink state is not registered") }
	if err := sink.setApartment(sta); err != nil { t.Fatalf("bind event sink to source STA: %v", err) }

	originalAdvise, originalUnadvise, originalRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAdviseCall = originalAdvise
		nativeCOMUnadviseCall = originalUnadvise
		nativeCOMReleaseCall = originalRelease
	}()

	var adviseThread, unadviseThread, pointReleaseThread uint32
	nativeCOMAdviseCall = func(function, connectionPoint, callbackSink, cookieOut uintptr) uintptr {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		adviseThread = uint32(id)
		if connectionPoint != pointPointer || callbackSink != sinkPointer {
			t.Errorf("Advise point=%#x sink=%#x", connectionPoint, callbackSink)
		}
		*(*uint32)(unsafe.Pointer(cookieOut)) = 83
		nativeEventAddRef(callbackSink) // Model the connection point retaining the sink.
		return nativeCOMSOK
	}
	nativeCOMUnadviseCall = func(function, connectionPoint, cookie uintptr) uintptr {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		unadviseThread = uint32(id)
		if connectionPoint != pointPointer || cookie != 83 {
			t.Errorf("Unadvise point=%#x cookie=%d", connectionPoint, cookie)
		}
		nativeEventRelease(sinkPointer) // Model the connection point releasing its sink reference.
		return nativeCOMSOK
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		pointReleaseThread = uint32(id)
		if pointer != pointPointer { t.Errorf("unexpected connection point Release %#x", pointer) }
	}

	if err := sta.Do(func() error {
		var adviseErr error
		subscription, adviseErr = point.Advise(sinkPointer)
		return adviseErr
	}); err != nil { t.Fatalf("Advise on source STA: %v", err) }
	if subscription.Cookie() != 83 { t.Fatalf("Advise cookie=%d, want 83", subscription.Cookie()) }

	invokeDone := make(chan uintptr, 1)
	go func() {
		var nullIID nativeCOMGUID
		invokeDone <- nativeEventInvoke(sinkPointer, 91, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, 0, 0)
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("event callback did not reach its in-flight gate")
	}
	if err := <-handlerResult; err != nil { t.Fatal(err) }
	if subscription.Cookie() != 0 { t.Fatalf("cookie after callback Unadvise=%d, want 0", subscription.Cookie()) }
	if !point.closed || point.pointer != 0 { t.Fatal("connection point was not closed from its owning STA callback") }

	if err := sink.Close(); err != nil { t.Fatalf("close sink owner during callback: %v", err) }
	if current := nativeEventState(sinkPointer); current == nil || current.refs.Load() != 1 {
		if current == nil { t.Fatal("sink was unregistered while Invoke still held its temporary reference") }
		t.Fatalf("sink references after owner Close=%d, want only the in-flight Invoke reference", current.refs.Load())
	}

	releaseOnce.Do(func() { close(releaseHandler) })
	select {
	case hr := <-invokeDone:
		if hr != nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x, want S_OK", hr) }
	case <-time.After(3 * time.Second):
		t.Fatal("Invoke did not finish after releasing the callback")
	}
	if current := nativeEventState(sinkPointer); current != nil {
		t.Fatalf("sink remained registered after final Invoke release: refs=%d", current.refs.Load())
	}
	if adviseThread != sta.threadID || unadviseThread != sta.threadID || pointReleaseThread != sta.threadID {
		t.Fatalf("COM lifecycle escaped source STA: Advise=%d Unadvise=%d point Release=%d STA=%d",
			adviseThread, unadviseThread, pointReleaseThread, sta.threadID)
	}
}


func TestNativeAutomationEventSourceCleanupErrorSerializesConcurrentRetries(t *testing.T) {
	sta, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start source STA: %v", err)
	}
	defer sta.Close()

	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}

	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.setApartment(sta); err != nil {
		t.Fatalf("bind sink to source STA: %v", err)
	}

	oldRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = oldRelease }()
	var pointReleases atomic.Int32
	var wrongThread atomic.Bool
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer != pointPointer {
			t.Errorf("unexpected COM Release pointer=%#x", pointer)
		}
		threadID, _, _ := nativeCOMGetCurrentThreadID.Call()
		if uint32(threadID) != sta.threadID {
			wrongThread.Store(true)
		}
		pointReleases.Add(1)
	}

	cleanupErr := &NativeAutomationEventSourceCleanupError{
		Cause:     errors.New("initial subscription setup failed"),
		Apartment: sta,
		Point:     point,
		Sink:      sink,
	}

	const contenders = 16
	start := make(chan struct{})
	results := make(chan error, contenders)
	var workers sync.WaitGroup
	workers.Add(contenders)
	for i := 0; i < contenders; i++ {
		go func() {
			defer workers.Done()
			<-start
			results <- cleanupErr.RetryCleanup()
		}()
	}
	close(start)
	workers.Wait()
	close(results)
	for retryErr := range results {
		if retryErr != nil {
			t.Errorf("concurrent RetryCleanup: %v", retryErr)
		}
	}

	if pointReleases.Load() != 1 {
		t.Fatalf("connection-point Release calls=%d; want exactly 1", pointReleases.Load())
	}
	if !point.closed || point.pointer != 0 {
		t.Fatalf("connection point remains open: closed=%v pointer=%#x", point.closed, point.pointer)
	}
	if sink.Pointer() != 0 {
		t.Fatalf("event sink pointer=%#x after successful cleanup; want 0", sink.Pointer())
	}
	if cleanupErr.Apartment != nil || cleanupErr.Point != nil || cleanupErr.Sink != nil {
		t.Fatal("successful cleanup retained COM owner references")
	}
	if wrongThread.Load() {
		t.Fatal("connection-point Release escaped the owning STA")
	}
}


func TestNativeAutomationEventUnsubscribeAllowsCallbackReentryWithoutDeadlock(t *testing.T) {
	var unsubscribe func()
	cleanupCalls := 0
	reentryRejected := false
	unsubscribe = newNativeAutomationEventUnsubscribe(func() error {
		cleanupCalls++
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					reentryRejected = strings.Contains(fmt.Sprint(recovered), "already in progress")
				}
			}()
			unsubscribe()
		}()
		return nil
	})

	done := make(chan struct{})
	go func() {
		defer close(done)
		unsubscribe()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("unsubscribe deadlocked when cleanup re-entered from callback")
	}
	if !reentryRejected {
		t.Fatal("reentrant unsubscribe was not rejected as already in progress")
	}
	unsubscribe()
	if cleanupCalls != 1 {
		t.Fatalf("cleanup calls=%d; want exactly 1 after idempotent close", cleanupCalls)
	}
}

func TestNativeAutomationEventUnsubscribeFailureRemainsRetryable(t *testing.T) {
	calls := 0
	unsubscribe := newNativeAutomationEventUnsubscribe(func() error {
		calls++
		if calls == 1 {
			return errors.New("injected unsubscribe failure")
		}
		return nil
	})

	func() {
		defer func() {
			recovered := recover()
			if recovered == nil || !strings.Contains(fmt.Sprint(recovered), "injected unsubscribe failure") {
				t.Fatalf("first unsubscribe panic=%v; want injected failure", recovered)
			}
		}()
		unsubscribe()
	}()

	unsubscribe()
	unsubscribe()
	if calls != 2 {
		t.Fatalf("cleanup calls=%d; want failed attempt plus one successful retry", calls)
	}
}

func TestNativeAutomationEventUnsubscribeRejectsConcurrentClose(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	unsubscribe := newNativeAutomationEventUnsubscribe(func() error {
		close(entered)
		<-release
		return nil
	})

	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		unsubscribe()
	}()
	<-entered

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		unsubscribe()
	}()
	if recovered == nil || !strings.Contains(fmt.Sprint(recovered), "already in progress") {
		t.Fatalf("concurrent unsubscribe panic=%v; want already-in-progress error", recovered)
	}
	close(release)
	select {
	case <-firstDone:
	case <-time.After(2 * time.Second):
		t.Fatal("first unsubscribe did not finish")
	}
	unsubscribe()
}


func TestNativeAutomationEventUnsubscribePanicRemainsRetryable(t *testing.T) {
	calls := 0
	unsubscribe := newNativeAutomationEventUnsubscribe(func() error {
		calls++
		if calls == 1 {
			panic("injected cleanup panic")
		}
		return nil
	})

	func() {
		defer func() {
			recovered := recover()
			if recovered != "injected cleanup panic" {
				t.Fatalf("first unsubscribe panic=%v; want injected cleanup panic", recovered)
			}
		}()
		unsubscribe()
	}()

	unsubscribe()
	unsubscribe()
	if calls != 2 {
		t.Fatalf("cleanup calls=%d; want panic attempt plus successful retry", calls)
	}
}


func TestNativeAutomationEventUnsubscribeReentryDuringInFlightSTAInvoke(t *testing.T) {
	sta, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start source STA: %v", err)
	}
	defer sta.Close()

	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}

	callbackEntered := make(chan struct{})
	cleanupStarted := make(chan struct{})
	reentryResult := make(chan any, 1)
	var unsubscribe func()
	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		return dispatchNativeAutomationEventOnApartment(sta, NativeAutomationEventMember{DISPID: 91}, call, func([]AutomationEventArgument) error {
			close(callbackEntered)
			<-cleanupStarted
			func() {
				defer func() { reentryResult <- recover() }()
				unsubscribe()
			}()
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	sinkPointer := sink.Pointer()
	if err := sink.setApartment(sta); err != nil {
		t.Fatalf("bind event sink to source STA: %v", err)
	}

	oldAdvise, oldUnadvise, oldRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAdviseCall = oldAdvise
		nativeCOMUnadviseCall = oldUnadvise
		nativeCOMReleaseCall = oldRelease
	}()
	nativeCOMAdviseCall = func(function, connectionPoint, callbackSink, cookieOut uintptr) uintptr {
		if connectionPoint != pointPointer || callbackSink != sinkPointer {
			t.Errorf("Advise point=%#x sink=%#x", connectionPoint, callbackSink)
		}
		*(*uint32)(unsafe.Pointer(cookieOut)) = 97
		nativeEventAddRef(callbackSink)
		return nativeCOMSOK
	}
	nativeCOMUnadviseCall = func(function, connectionPoint, cookie uintptr) uintptr {
		if connectionPoint != pointPointer || cookie != 97 {
			t.Errorf("Unadvise point=%#x cookie=%d", connectionPoint, cookie)
		}
		nativeEventRelease(sinkPointer)
		return nativeCOMSOK
	}
	nativeCOMReleaseCall = func(function, releasedPointer uintptr) {
		if releasedPointer != pointPointer {
			t.Errorf("unexpected COM Release %#x", releasedPointer)
		}
	}

	var subscription *NativeAutomationEventSubscription
	if err := sta.Do(func() error {
		var adviseErr error
		subscription, adviseErr = point.Advise(sinkPointer)
		return adviseErr
	}); err != nil {
		t.Fatalf("Advise on source STA: %v", err)
	}

	unsubscribe = newNativeAutomationEventUnsubscribe(func() error {
		close(cleanupStarted)
		if err := sta.UnadviseEventSubscription(subscription); err != nil {
			return err
		}
		if err := sta.CloseConnectionPoint(point); err != nil {
			return err
		}
		return sta.Do(func() error { return sink.Close() })
	})

	invokeDone := make(chan uintptr, 1)
	go func() {
		var nullIID nativeCOMGUID
		invokeDone <- nativeEventInvoke(sinkPointer, 91, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, 0, 0)
	}()
	select {
	case <-callbackEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("event callback did not enter owning STA")
	}

	unsubscribeDone := make(chan struct{})
	go func() {
		defer close(unsubscribeDone)
		unsubscribe()
	}()
	select {
	case recovered := <-reentryResult:
		if recovered == nil || !strings.Contains(fmt.Sprint(recovered), "already in progress") {
			t.Fatalf("callback reentrant unsubscribe panic=%v; want already-in-progress rejection", recovered)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("callback reentry deadlocked while external unsubscribe waited for the STA")
	}

	select {
	case <-unsubscribeDone:
	case <-time.After(3 * time.Second):
		t.Fatal("external unsubscribe did not finish after callback returned")
	}
	select {
	case hr := <-invokeDone:
		if hr != nativeCOMSOK {
			t.Fatalf("Invoke HRESULT=%#x; want S_OK", hr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight Invoke did not return")
	}
	unsubscribe()
	if subscription.Cookie() != 0 {
		t.Fatalf("subscription cookie=%d after cleanup; want 0", subscription.Cookie())
	}
	if !point.closed || point.pointer != 0 {
		t.Fatal("connection point remained open after unsubscribe")
	}
	if sink.Pointer() != 0 {
		t.Fatalf("sink pointer=%#x after unsubscribe; want 0", sink.Pointer())
	}
}


func TestNativeAutomationConnectionPointUnadviseDuringInvokeReleasesLeaseAfterHandlerFailure(t *testing.T) {
	tests := []struct {
		name string
		handler func() error
	}{
		{name: "handler error", handler: func() error { return errors.New("simulated event handler failure") }},
		{name: "handler panic", handler: func() error { panic("simulated event handler panic") }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pointObject, pointPointer := newFakeNativeCOMObject(7)
			defer runtime.KeepAlive(pointObject)
			entered := make(chan struct{})
			resume := make(chan struct{})
			var releaseOnce sync.Once
			defer releaseOnce.Do(func() { close(resume) })

			sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
				close(entered)
				<-resume
				return tc.handler()
			})
			if err != nil { t.Fatal(err) }
			pointer := sink.Pointer()
			defer sink.Close()

			originalAdvise, originalUnadvise, originalRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
			defer func() {
				nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall = originalAdvise, originalUnadvise, originalRelease
			}()
			nativeCOMAdviseCall = func(function, connectionPoint, sinkPointer, cookieOut uintptr) uintptr {
				if connectionPoint != pointPointer || sinkPointer != pointer { t.Errorf("Advise point=%#x sink=%#x", connectionPoint, sinkPointer) }
				*(*uint32)(unsafe.Pointer(cookieOut)) = 67
				if nativeEventAddRef(sinkPointer) == 0 { t.Error("failed to retain sink for fake connection point") }
				return 0
			}
			nativeCOMUnadviseCall = func(function, connectionPoint, cookie uintptr) uintptr {
				if connectionPoint != pointPointer || cookie != 67 { t.Errorf("Unadvise point=%#x cookie=%d", connectionPoint, cookie) }
				nativeEventRelease(pointer)
				return 0
			}
			nativeCOMReleaseCall = func(function, releasedPointer uintptr) {
				if releasedPointer != pointPointer { t.Errorf("unexpected connection point Release %#x", releasedPointer) }
			}

			point := &NativeAutomationConnectionPoint{pointer: pointPointer}
			subscription, err := point.Advise(pointer)
			if err != nil { t.Fatal(err) }
			invokeDone := make(chan uintptr, 1)
			go func() {
				nullIID := nativeCOMGUID{}
				invokeDone <- nativeEventInvoke(pointer, 73, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, 0, 0)
			}()
			select {
			case <-entered:
			case <-time.After(2 * time.Second): t.Fatal("event handler did not start")
			}

			if err := subscription.Unadvise(); err != nil { t.Fatalf("Unadvise during in-flight handler: %v", err) }
			if err := sink.Close(); err != nil { t.Fatalf("close sink owner during in-flight handler: %v", err) }
			state := nativeEventState(pointer)
			if state == nil || state.refs.Load() != 1 {
				if state == nil { t.Fatal("in-flight Invoke lease was lost before handler failure") }
				t.Fatalf("references before handler failure=%d; want exactly one Invoke lease", state.refs.Load())
			}

			releaseOnce.Do(func() { close(resume) })
			select {
			case hr := <-invokeDone:
				if hr != nativeCOMEFail { t.Fatalf("Invoke HRESULT=%#x; want E_FAIL for %s", hr, tc.name) }
			case <-time.After(2 * time.Second): t.Fatal("Invoke did not unwind after handler failure")
			}
			if state := nativeEventState(pointer); state != nil {
				t.Fatalf("sink remained registered after %s unwound: refs=%d", tc.name, state.refs.Load())
			}
			if err := point.Close(); err != nil { t.Fatalf("close connection point: %v", err) }
		})
	}
}


func verifyNativeAutomationAdviseBalancesSinkLease(
	t *testing.T,
	advise func(*NativeAutomationConnectionPoint, *NativeAutomationEventSink) (*NativeAutomationEventSubscription, error),
	unadvise func(*NativeAutomationEventSubscription) error,
	closePoint func(*NativeAutomationConnectionPoint) error,
) {
	t.Helper()
	outgoingIID := NativeAutomationInterfaceID{Data1: 0xA11CE001, Data2: 0x4321}
	member := NativeAutomationEventMember{Name: "Changed", DISPID: 17}
	sink, err := NewNativeAutomationEventSinkWithMetadata(outgoingIID, func(NativeAutomationEventCall) error { return nil }, []NativeAutomationEventMember{member})
	if err != nil { t.Fatal(err) }
	sinkPointer := sink.Pointer()
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer, outgoingIID: outgoingIID}

	originalAdvise, originalUnadvise, originalRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall = originalAdvise, originalUnadvise, originalRelease
		_ = sink.Close()
		_ = closePoint(point)
	}()
	nativeCOMAdviseCall = func(function, gotPoint, gotSink, cookie uintptr) uintptr {
		if gotPoint != pointPointer || gotSink != sinkPointer { t.Errorf("Advise point=%#x sink=%#x", gotPoint, gotSink) }
		*(*uint32)(unsafe.Pointer(cookie)) = 83
		if nativeEventAddRef(gotSink) == 0 { t.Error("connection point failed to AddRef sink") }
		return 0
	}
	nativeCOMUnadviseCall = func(function, gotPoint, cookie uintptr) uintptr {
		if gotPoint != pointPointer || cookie != 83 { t.Errorf("Unadvise point=%#x cookie=%d", gotPoint, cookie) }
		nativeEventRelease(sinkPointer)
		return 0
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {}

	subscription, err := advise(point, sink)
	if err != nil { t.Fatalf("AdviseEventSink: %v", err) }
	if subscription == nil || subscription.Cookie() != 83 { t.Fatalf("subscription=%v cookie=%d; want cookie 83", subscription, subscription.Cookie()) }
	sink.mu.Lock()
	outstanding := sink.outstandingReferences
	sink.mu.Unlock()
	if outstanding != 0 { t.Fatalf("temporary sink leases after Advise=%d; want 0", outstanding) }
	state := nativeEventState(sinkPointer)
	if state == nil || state.refs.Load() != 2 {
		t.Fatalf("sink refs after Advise=%v; want owner + connection-point reference", func() any {
			if state == nil { return "nil state" }
			return state.refs.Load()
		}())
	}
	if err := unadvise(subscription); err != nil { t.Fatalf("Unadvise: %v", err) }
	state = nativeEventState(sinkPointer)
	if state == nil || state.refs.Load() != 1 {
		t.Fatalf("sink refs after Unadvise=%v; want owner reference only", func() any {
			if state == nil { return "nil state" }
			return state.refs.Load()
		}())
	}
	if err := sink.Close(); err != nil { t.Fatalf("sink Close: %v", err) }
	if err := closePoint(point); err != nil { t.Fatalf("connection point Close: %v", err) }
	if nativeEventState(sinkPointer) != nil { t.Fatal("sink remained registered after subscription teardown") }
}

func TestNativeAutomationSTAAdviseEventSinkBalancesTemporaryLease(t *testing.T) {
	sta, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer sta.Close()
	verifyNativeAutomationAdviseBalancesSinkLease(t, sta.AdviseEventSink, sta.UnadviseEventSubscription, sta.CloseConnectionPoint)
}

func TestNativeAutomationMTAAdviseEventSinkBalancesTemporaryLease(t *testing.T) {
	mta, err := NewNativeAutomationMTA()
	if err != nil { t.Fatal(err) }
	defer mta.Close()
	verifyNativeAutomationAdviseBalancesSinkLease(t, mta.AdviseEventSink, mta.UnadviseEventSubscription, mta.CloseConnectionPoint)
}


func verifyNativeAutomationAdviseFailurePreservesCleanup(
	t *testing.T,
	advise func(*NativeAutomationConnectionPoint, *NativeAutomationEventSink) (*NativeAutomationEventSubscription, error),
	retryCleanup func(*NativeAutomationAdviseError) error,
	closePoint func(*NativeAutomationConnectionPoint) error,
) {
	t.Helper()
	outgoingIID := NativeAutomationInterfaceID{Data1: 0xA11CE002, Data2: 0x4322}
	sink, err := NewNativeAutomationEventSinkWithMetadata(outgoingIID, func(NativeAutomationEventCall) error { return nil }, []NativeAutomationEventMember{{Name: "Changed", DISPID: 18}})
	if err != nil { t.Fatal(err) }
	sinkPointer := sink.Pointer()
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer, outgoingIID: outgoingIID}
	originalAdvise, originalUnadvise, originalRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall = originalAdvise, originalUnadvise, originalRelease
		if err := sink.Close(); err != nil { t.Errorf("deferred sink Close: %v", err) }
		if err := closePoint(point); err != nil { t.Errorf("deferred connection point Close: %v", err) }
	}()
	nativeCOMAdviseCall = func(function, gotPoint, gotSink, cookie uintptr) uintptr {
		if gotPoint != pointPointer || gotSink != sinkPointer { t.Errorf("Advise point=%#x sink=%#x", gotPoint, gotSink) }
		*(*uint32)(unsafe.Pointer(cookie)) = 91
		if nativeEventAddRef(gotSink) == 0 { t.Error("connection point failed to AddRef sink") }
		return uintptr(uint32(0x80004005))
	}
	unadviseCalls := 0
	nativeCOMUnadviseCall = func(function, gotPoint, cookie uintptr) uintptr {
		unadviseCalls++
		if gotPoint != pointPointer || cookie != 91 { t.Errorf("Unadvise point=%#x cookie=%d", gotPoint, cookie) }
		if unadviseCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		nativeEventRelease(sinkPointer)
		return 0
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {}

	subscription, adviseErr := advise(point, sink)
	if adviseErr == nil { t.Fatal("AdviseEventSink succeeded; want failed HRESULT") }
	if subscription != nil { t.Fatalf("returned live subscription %v alongside failed Advise; cleanup must be carried by typed error", subscription) }
	var cleanupErr *NativeAutomationAdviseError
	if !errors.As(adviseErr, &cleanupErr) { t.Fatalf("AdviseEventSink error %T %v lost NativeAutomationAdviseError", adviseErr, adviseErr) }
	if cleanupErr.Subscription == nil || cleanupErr.Subscription.Cookie() != 91 { t.Fatal("public wrapper lost the cleanup subscription or cookie") }
	sink.mu.Lock()
	outstanding := sink.outstandingReferences
	sink.mu.Unlock()
	if outstanding != 0 { t.Fatalf("temporary sink leases after failed Advise=%d; want 0", outstanding) }
	state := nativeEventState(sinkPointer)
	if state == nil || state.refs.Load() != 2 { t.Fatalf("sink refs after failed Advise=%v; want owner + pending connection-point ref", func() any { if state == nil { return "nil state" }; return state.refs.Load() }()) }
	if err := retryCleanup(cleanupErr); err == nil || !strings.Contains(err.Error(), "Unadvise failed") {
		t.Fatalf("first apartment-bound cleanup retry error=%v; want injected Unadvise HRESULT failure", err)
	}
	if got := cleanupErr.Subscription.Cookie(); got != 91 {
		t.Fatalf("cookie after failed cleanup retry=%d; want retained cookie 91", got)
	}
	if err := closePoint(point); !errors.Is(err, ErrNativeAutomationConnectionPointHasSubscriptions) {
		t.Fatalf("connection point Close with pending failed-Advise cookie=%v; want active-subscription error", err)
	}
	state = nativeEventState(sinkPointer)
	if state == nil || state.refs.Load() != 2 {
		t.Fatalf("sink refs after failed cleanup retry=%v; want owner + connection-point reference", func() any { if state == nil { return "nil state" }; return state.refs.Load() }())
	}
	if err := retryCleanup(cleanupErr); err != nil { t.Fatalf("second apartment-bound Advise cleanup retry: %v", err) }
	if unadviseCalls != 2 { t.Fatalf("Unadvise calls=%d; want one failed attempt and one successful retry", unadviseCalls) }
	state = nativeEventState(sinkPointer)
	if state == nil || state.refs.Load() != 1 { t.Fatalf("sink refs after cleanup=%v; want owner only", func() any { if state == nil { return "nil state" }; return state.refs.Load() }()) }
	if err := sink.Close(); err != nil { t.Fatalf("sink Close: %v", err) }
	if err := closePoint(point); err != nil { t.Fatalf("connection point Close: %v", err) }
	if nativeEventState(sinkPointer) != nil { t.Fatal("sink remained registered after failed-Advise cleanup") }
}

func TestNativeAutomationSTAAdviseEventSinkFailurePreservesApartmentCleanup(t *testing.T) {
	sta, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer sta.Close()
	verifyNativeAutomationAdviseFailurePreservesCleanup(t, sta.AdviseEventSink, sta.RetryAdviseCleanup, sta.CloseConnectionPoint)
}

func TestNativeAutomationMTAAdviseEventSinkFailurePreservesApartmentCleanup(t *testing.T) {
	mta, err := NewNativeAutomationMTA()
	if err != nil { t.Fatal(err) }
	defer mta.Close()
	verifyNativeAutomationAdviseFailurePreservesCleanup(t, mta.AdviseEventSink, mta.RetryAdviseCleanup, mta.CloseConnectionPoint)
}


func TestNativeAutomationConnectionPointCloseWaitsForInFlightAdvise(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)

	originalAdvise, originalUnadvise, originalRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall = originalAdvise, originalUnadvise, originalRelease
	}()

	entered := make(chan struct{})
	resume := make(chan struct{})
	nativeCOMAdviseCall = func(function, point, sink, cookieOut uintptr) uintptr {
		if point != pointPointer { t.Errorf("Advise point=%#x want %#x", point, pointPointer) }
		close(entered)
		<-resume
		*(*uint32)(unsafe.Pointer(cookieOut)) = 41
		return 0
	}
	nativeCOMUnadviseCall = func(function, point, cookie uintptr) uintptr {
		if point != pointPointer || cookie != 41 { t.Errorf("Unadvise point=%#x cookie=%d", point, cookie) }
		return 0
	}
	releases := 0
	nativeCOMReleaseCall = func(function, pointer uintptr) uintptr {
		if pointer != pointPointer { t.Errorf("Release pointer=%#x want %#x", pointer, pointPointer) }
		releases++
		return 0
	}

	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	type adviseResult struct {
		subscription *NativeAutomationEventSubscription
		err error
	}
	result := make(chan adviseResult, 1)
	go func() {
		subscription, err := point.Advise(0x1234)
		result <- adviseResult{subscription: subscription, err: err}
	}()
	<-entered
	if err := point.Close(); !errors.Is(err, ErrNativeAutomationConnectionPointHasSubscriptions) {
		t.Fatalf("Close during Advise error=%v", err)
	}
	if releases != 0 { t.Fatalf("Release count during Advise=%d want 0", releases) }
	close(resume)
	got := <-result
	if got.err != nil { t.Fatalf("Advise: %v", got.err) }
	if got.subscription == nil || got.subscription.Cookie() != 41 {
		t.Fatalf("Advise subscription=%v", got.subscription)
	}
	if err := got.subscription.Unadvise(); err != nil { t.Fatalf("Unadvise: %v", err) }
	if err := point.Close(); err != nil { t.Fatalf("Close after Unadvise: %v", err) }
	if releases != 1 { t.Fatalf("Release count=%d want 1", releases) }
}

func TestNativeAutomationConnectionPointCloseRejectsConcurrentRelease(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)

	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()

	entered := make(chan struct{})
	resume := make(chan struct{})
	var calls atomic.Int32
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer != pointPointer {
			t.Errorf("Release pointer=%#x want %#x", pointer, pointPointer)
		}
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
	}

	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	firstDone := make(chan error, 1)
	go func() { firstDone <- point.Close() }()
	<-entered

	if err := point.Close(); err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatalf("concurrent Close error=%v; want in-progress error", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("Release calls while first Close is blocked=%d; want 1", got)
	}

	close(resume)
	if err := <-firstDone; err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := point.Close(); err != nil {
		t.Fatalf("idempotent Close after release: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("total Release calls=%d; want exactly 1", got)
	}
}

func TestNativeAutomationConnectionPointCloseReleasePanicRetainsReferenceForRetry(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)

	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	calls := 0
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		calls++
		if pointer != pointPointer {
			t.Errorf("Release pointer=%#x want %#x", pointer, pointPointer)
		}
		if calls == 1 {
			panic("simulated Release panic")
		}
	}

	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	if err := point.Close(); err == nil || !strings.Contains(err.Error(), "panicked") {
		t.Fatalf("first Close error=%v; want recovered Release panic", err)
	}
	point.mu.Lock()
	firstPointer, firstClosed, firstClosing := point.pointer, point.closed, point.closing
	point.mu.Unlock()
	if firstPointer != pointPointer || firstClosed || firstClosing {
		t.Fatalf("state after failed Release: pointer=%#x closed=%v closing=%v", firstPointer, firstClosed, firstClosing)
	}

	if err := point.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	point.mu.Lock()
	retryPointer, retryClosed, retryClosing := point.pointer, point.closed, point.closing
	point.mu.Unlock()
	if retryPointer != 0 || !retryClosed || retryClosing || calls != 2 {
		t.Fatalf("state after retry: pointer=%#x closed=%v closing=%v Release calls=%d", retryPointer, retryClosed, retryClosing, calls)
	}
	if err := point.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if calls != 2 {
		t.Fatalf("Release calls after idempotent Close=%d; want 2", calls)
	}
}


func TestNativeAutomationConnectionPointCloseMissingReleaseEntryRetainsReferenceForRetry(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)

	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	var calls atomic.Int32
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer != pointPointer {
			t.Errorf("Release pointer=%#x want %#x", pointer, pointPointer)
		}
		calls.Add(1)
	}

	// IUnknown::Release is vtable slot 2. A malformed interface must not
	// consume the wrapper's only reference or mark the point closed.
	pointObject.vtable[2] = 0
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	if err := point.Close(); err == nil || !strings.Contains(err.Error(), "Release vtable entry is NULL") {
		t.Fatalf("Close with missing Release entry error=%v; want NULL-entry validation error", err)
	}
	point.mu.Lock()
	pointer, closed, closing := point.pointer, point.closed, point.closing
	point.mu.Unlock()
	if pointer != pointPointer || closed || closing {
		t.Fatalf("state after rejected Release entry: pointer=%#x closed=%v closing=%v", pointer, closed, closing)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("native Release calls with missing entry=%d; want 0", got)
	}

	// Repair the fixture's vtable and retry. The retained pointer must still
	// be released exactly once, and subsequent Close calls must be idempotent.
	pointObject.vtable[2] = 3
	if err := point.Close(); err != nil {
		t.Fatalf("retry Close after repairing Release entry: %v", err)
	}
	point.mu.Lock()
	pointer, closed, closing = point.pointer, point.closed, point.closing
	point.mu.Unlock()
	if pointer != 0 || !closed || closing {
		t.Fatalf("state after Release retry: pointer=%#x closed=%v closing=%v", pointer, closed, closing)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("native Release calls after retry=%d; want exactly 1", got)
	}
	if err := point.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("native Release calls after idempotent Close=%d; want 1", got)
	}
}


func TestNativeAutomationConnectionPointFailedAdviseCleanupRetainsCloseGuardUntilRetry(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}

	oldAdvise, oldUnadvise, oldRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall = oldAdvise, oldUnadvise, oldRelease
	}()

	nativeCOMAdviseCall = func(_, gotPoint, _, cookieOut uintptr) uintptr {
		if gotPoint != pointPointer {
			t.Errorf("Advise point=%#x, want %#x", gotPoint, pointPointer)
		}
		*(*uint32)(unsafe.Pointer(cookieOut)) = 61
		return uintptr(uint32(0x80004005))
	}
	unadviseCalls, releaseCalls := 0, 0
	nativeCOMUnadviseCall = func(_, gotPoint, cookie uintptr) uintptr {
		if gotPoint != pointPointer || cookie != 61 {
			t.Errorf("Unadvise point=%#x cookie=%d, want %#x/61", gotPoint, cookie, pointPointer)
		}
		unadviseCalls++
		if unadviseCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		return 0
	}
	nativeCOMReleaseCall = func(_, gotPoint uintptr) {
		if gotPoint != pointPointer {
			t.Errorf("Release point=%#x, want %#x", gotPoint, pointPointer)
		}
		releaseCalls++
	}

	_, err := point.Advise(0x1234)
	var adviseErr *NativeAutomationAdviseError
	if !errors.As(err, &adviseErr) || adviseErr.Subscription == nil {
		t.Fatalf("Advise error=%v, want retained cleanup subscription", err)
	}
	if got := adviseErr.Subscription.Cookie(); got != 61 {
		t.Fatalf("retained cookie=%d, want 61", got)
	}
	if err := point.Close(); !errors.Is(err, ErrNativeAutomationConnectionPointHasSubscriptions) {
		t.Fatalf("Close with failed-Advise cleanup pending=%v, want active-subscription error", err)
	}
	if releaseCalls != 0 {
		t.Fatalf("Release calls while cleanup pending=%d, want 0", releaseCalls)
	}

	if err := adviseErr.RetryCleanup(); err == nil || !strings.Contains(err.Error(), "Unadvise failed") {
		t.Fatalf("first RetryCleanup error=%v, want transient Unadvise failure", err)
	}
	if point.activeSubscriptions != 1 || adviseErr.Subscription.Cookie() != 61 {
		t.Fatalf("failed cleanup lost ownership: active=%d cookie=%d", point.activeSubscriptions, adviseErr.Subscription.Cookie())
	}
	if err := point.Close(); !errors.Is(err, ErrNativeAutomationConnectionPointHasSubscriptions) {
		t.Fatalf("Close after failed cleanup retry=%v, want active-subscription error", err)
	}

	if err := adviseErr.RetryCleanup(); err != nil {
		t.Fatalf("second RetryCleanup: %v", err)
	}
	if point.activeSubscriptions != 0 || adviseErr.Subscription.Cookie() != 0 {
		t.Fatalf("successful cleanup state: active=%d cookie=%d, want 0/0", point.activeSubscriptions, adviseErr.Subscription.Cookie())
	}
	if err := point.Close(); err != nil {
		t.Fatalf("Close after cleanup: %v", err)
	}
	if unadviseCalls != 2 || releaseCalls != 1 {
		t.Fatalf("native calls: Unadvise=%d Release=%d, want 2/1", unadviseCalls, releaseCalls)
	}
	if err := point.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if releaseCalls != 1 {
		t.Fatalf("idempotent Close repeated Release: %d calls", releaseCalls)
	}
}


func TestNativeAutomationFailedAdviseCleanupInFlightPreventsConnectionPointClose(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}

	oldAdvise, oldUnadvise, oldRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall = oldAdvise, oldUnadvise, oldRelease
	}()

	nativeCOMAdviseCall = func(_, gotPoint, _, cookieOut uintptr) uintptr {
		if gotPoint != pointPointer { t.Errorf("Advise point=%#x, want %#x", gotPoint, pointPointer) }
		*(*uint32)(unsafe.Pointer(cookieOut)) = 73
		return uintptr(uint32(0x80004005))
	}
	entered, resume := make(chan struct{}), make(chan struct{})
	var resumeOnce sync.Once
	defer resumeOnce.Do(func() { close(resume) })
	var unadviseCalls, releaseCalls atomic.Int32
	nativeCOMUnadviseCall = func(_, gotPoint, cookie uintptr) uintptr {
		if gotPoint != pointPointer || cookie != 73 {
			t.Errorf("Unadvise point=%#x cookie=%d, want %#x/73", gotPoint, cookie, pointPointer)
		}
		if unadviseCalls.Add(1) == 1 {
			close(entered)
			<-resume
		}
		return 0
	}
	nativeCOMReleaseCall = func(_, gotPoint uintptr) {
		if gotPoint != pointPointer { t.Errorf("Release point=%#x, want %#x", gotPoint, pointPointer) }
		releaseCalls.Add(1)
	}

	_, err := point.Advise(0x1234)
	var adviseErr *NativeAutomationAdviseError
	if !errors.As(err, &adviseErr) || adviseErr.Subscription == nil {
		t.Fatalf("Advise error=%v, want cleanup subscription", err)
	}
	cleanupDone := make(chan error, 1)
	go func() { cleanupDone <- adviseErr.RetryCleanup() }()
	<-entered

	if got := adviseErr.Subscription.Cookie(); got != 73 {
		t.Fatalf("cookie during in-flight cleanup=%d, want 73", got)
	}
	if err := point.Close(); !errors.Is(err, ErrNativeAutomationConnectionPointHasSubscriptions) {
		t.Fatalf("Close during failed-Advise cleanup=%v, want active-subscription error", err)
	}
	if got := releaseCalls.Load(); got != 0 {
		t.Fatalf("Release calls during cleanup=%d, want 0", got)
	}

	resumeOnce.Do(func() { close(resume) })
	if err := <-cleanupDone; err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if adviseErr.Subscription.Cookie() != 0 || point.activeSubscriptions != 0 {
		t.Fatalf("cleanup completion left cookie=%d active=%d", adviseErr.Subscription.Cookie(), point.activeSubscriptions)
	}
	if err := point.Close(); err != nil { t.Fatalf("Close after cleanup: %v", err) }
	if unadviseCalls.Load() != 1 || releaseCalls.Load() != 1 {
		t.Fatalf("native calls Unadvise=%d Release=%d, want 1/1", unadviseCalls.Load(), releaseCalls.Load())
	}
}


func TestNativeAutomationSTAAdviseEventSinkJoinsFailedAdviseAndLeaseReleaseCleanup(t *testing.T) {
	sta, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer sta.Close()

	outgoingIID := NativeAutomationInterfaceID{Data1: 0xA11CE003, Data2: 0x4322}
	sink, err := NewNativeAutomationEventSinkWithMetadata(outgoingIID, func(NativeAutomationEventCall) error { return nil }, []NativeAutomationEventMember{{Name: "Changed", DISPID: 19}})
	if err != nil { t.Fatal(err) }
	sinkPointer := sink.Pointer()
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer, outgoingIID: outgoingIID}

	oldAdvise, oldUnadvise, oldRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	oldTemporaryRelease := nativeEventSinkTemporaryReleaseCall
	defer func() {
		nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall = oldAdvise, oldUnadvise, oldRelease
		nativeEventSinkTemporaryReleaseCall = oldTemporaryRelease
		if err := sink.Close(); err != nil { t.Errorf("deferred sink Close: %v", err) }
		if err := point.Close(); err != nil { t.Errorf("deferred point Close: %v", err) }
	}()

	nativeCOMAdviseCall = func(_, gotPoint, gotSink, cookieOut uintptr) uintptr {
		if gotPoint != pointPointer || gotSink != sinkPointer { t.Errorf("Advise point=%#x sink=%#x", gotPoint, gotSink) }
		*(*uint32)(unsafe.Pointer(cookieOut)) = 107
		if nativeEventAddRef(gotSink) == 0 { t.Error("connection point AddRef failed") }
		return uintptr(uint32(0x80004005))
	}
	nativeCOMUnadviseCall = func(_, gotPoint, cookie uintptr) uintptr {
		if gotPoint != pointPointer || cookie != 107 { t.Errorf("Unadvise point=%#x cookie=%d", gotPoint, cookie) }
		nativeEventRelease(sinkPointer)
		return 0
	}
	nativeCOMReleaseCall = func(_, _ uintptr) {}
	injected := errors.New("injected temporary lease Release failure")
	var temporaryAttempts atomic.Int32
	nativeEventSinkTemporaryReleaseCall = func(pointer uintptr) (uintptr, error) {
		if pointer != sinkPointer { return 0, errors.New("unexpected temporary sink pointer") }
		if temporaryAttempts.Add(1) == 1 { return 0, injected }
		return nativeEventReleaseChecked(pointer)
	}

	subscription, adviseErr := sta.AdviseEventSink(point, sink)
	if subscription != nil { t.Fatalf("subscription=%v; failed Advise cleanup must remain in typed error", subscription) }
	var cleanupErr *NativeAutomationAdviseError
	if !errors.As(adviseErr, &cleanupErr) || cleanupErr.Subscription == nil || cleanupErr.Subscription.Cookie() != 107 {
		t.Fatalf("joined Advise/lease error=%v; want retained failed-Advise cleanup", adviseErr)
	}
	if !errors.Is(adviseErr, injected) { t.Fatalf("joined error=%v does not retain temporary Release failure", adviseErr) }
	sink.mu.Lock()
	pending, outstanding := len(sink.pendingReleases), sink.outstandingReferences
	sink.mu.Unlock()
	if pending != 1 || outstanding != 0 { t.Fatalf("sink lease bookkeeping pending=%d outstanding=%d; want 1/0", pending, outstanding) }

	if err := sink.Close(); err != nil { t.Fatalf("sink Close drains failed temporary lease: %v", err) }
	state := nativeEventState(sinkPointer)
	if state == nil || state.refs.Load() != 1 {
		t.Fatalf("sink refs after owner Close=%v; want connection-point reference only", func() any { if state == nil { return "nil state" }; return state.refs.Load() }())
	}
	if err := sta.RetryAdviseCleanup(cleanupErr); err != nil { t.Fatalf("RetryAdviseCleanup: %v", err) }
	if nativeEventState(sinkPointer) != nil { t.Fatal("sink remained registered after both independent cleanup obligations completed") }
	if err := point.Close(); err != nil { t.Fatalf("point Close: %v", err) }
}


func TestNativeAutomationCOMVTableMethodValidatesAddressAndEntry(t *testing.T) {
	if _, err := nativeAutomationCOMVTableMethod(0, 4, "IConnectionPointContainer", "FindConnectionPoint"); err == nil {
		t.Fatal("nil COM object accepted")
	}

	var object uintptr
	if _, err := nativeAutomationCOMVTableMethod(uintptr(unsafe.Pointer(&object)), 4, "IConnectionPointContainer", "FindConnectionPoint"); err == nil {
		t.Fatal("nil COM vtable accepted")
	}

	var nilEntryVTable [5]uintptr
	object = uintptr(unsafe.Pointer(&nilEntryVTable[0]))
	if _, err := nativeAutomationCOMVTableMethod(uintptr(unsafe.Pointer(&object)), 4, "IConnectionPointContainer", "FindConnectionPoint"); err == nil {
		t.Fatal("nil COM method entry accepted")
	}
	runtime.KeepAlive(nilEntryVTable)

	object = 1
	if _, err := nativeAutomationCOMVTableMethod(uintptr(unsafe.Pointer(&object)), ^uintptr(0)/unsafe.Sizeof(uintptr(0))+1, "IConnectionPoint", "Advise"); err == nil || !strings.Contains(err.Error(), "slot overflows") {
		t.Fatalf("vtable slot multiplication overflow error=%v", err)
	}

	object = ^uintptr(0) - (unsafe.Sizeof(uintptr(0)) - 1)
	if _, err := nativeAutomationCOMVTableMethod(uintptr(unsafe.Pointer(&object)), 1, "IConnectionPoint", "Unadvise"); err == nil || !strings.Contains(err.Error(), "address overflows") {
		t.Fatalf("vtable address addition overflow error=%v", err)
	}

	vtable := [5]uintptr{0, 0, 0, 0, 0x1234}
	object = uintptr(unsafe.Pointer(&vtable[0]))
	got, err := nativeAutomationCOMVTableMethod(uintptr(unsafe.Pointer(&object)), 4, "IConnectionPointContainer", "FindConnectionPoint")
	if err != nil || got != 0x1234 {
		t.Fatalf("valid method=%#x, err=%v; want 0x1234", got, err)
	}
	runtime.KeepAlive(vtable)
}


func TestNativeAutomationEventSubscriptionUnadvisePanicIsRetryableAfterRetainedLease(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer, activeSubscriptions: 1}
	subscription := &NativeAutomationEventSubscription{connectionPoint: point, cookie: 41}

	oldUnadvise, oldRelease := nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMUnadviseCall, nativeCOMReleaseCall = oldUnadvise, oldRelease
	}()
	var calls int
	nativeCOMUnadviseCall = func(_, gotPoint, cookie uintptr) uintptr {
		calls++
		if gotPoint != pointPointer || cookie != 41 {
			t.Errorf("Unadvise point=%#x cookie=%d; want point=%#x cookie=41", gotPoint, cookie, pointPointer)
		}
		if calls == 1 {
			panic("injected Unadvise callback panic")
		}
		return 0
	}
	nativeCOMReleaseCall = func(_, _ uintptr) {}

	if err := subscription.Unadvise(); err == nil || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("first Unadvise error=%v; want recovered callback panic", err)
	}
	if subscription.Cookie() != 41 {
		t.Fatalf("cookie after callback panic=%d; want 41", subscription.Cookie())
	}
	point.mu.Lock()
	active := point.activeSubscriptions
	point.mu.Unlock()
	if active != 1 {
		t.Fatalf("active subscriptions after callback panic=%d; want 1", active)
	}
	if err := point.Close(); !errors.Is(err, ErrNativeAutomationConnectionPointHasSubscriptions) {
		t.Fatalf("Close after callback panic=%v; want active-subscription error", err)
	}

	if err := subscription.Unadvise(); err != nil {
		t.Fatalf("retry Unadvise: %v", err)
	}
	if subscription.Cookie() != 0 {
		t.Fatal("successful retry did not clear cookie")
	}
	point.mu.Lock()
	active = point.activeSubscriptions
	point.mu.Unlock()
	if active != 0 {
		t.Fatalf("active subscriptions after retry=%d; want 0", active)
	}
	if calls != 2 {
		t.Fatalf("Unadvise calls=%d; want 2", calls)
	}
	if err := point.Close(); err != nil {
		t.Fatalf("Close after successful retry: %v", err)
	}
}


func TestNativeAutomationEventSubscriptionUnadviseInvalidVTableEntryIsRetryable(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer, activeSubscriptions: 1}
	subscription := &NativeAutomationEventSubscription{connectionPoint: point, cookie: 53}
	vtable := (*[7]uintptr)(unsafe.Pointer(pointObject.object[0]))
	originalUnadvise, originalRelease := nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMUnadviseCall, nativeCOMReleaseCall = originalUnadvise, originalRelease
	}()
	nativeCOMReleaseCall = func(_, _ uintptr) {}
	vtable[6] = 0
	if err := subscription.Unadvise(); err == nil || !strings.Contains(err.Error(), "vtable entry is NULL") {
		t.Fatalf("Unadvise with NULL vtable entry error=%v; want validation error", err)
	}
	if subscription.Cookie() != 53 {
		t.Fatalf("cookie after invalid vtable entry=%d; want 53", subscription.Cookie())
	}
	point.mu.Lock()
	active := point.activeSubscriptions
	point.mu.Unlock()
	if active != 1 {
		t.Fatalf("active subscriptions after invalid vtable entry=%d; want 1", active)
	}
	if err := point.Close(); !errors.Is(err, ErrNativeAutomationConnectionPointHasSubscriptions) {
		t.Fatalf("Close with retained subscription error=%v", err)
	}

	vtable[6] = 0x7654
	var calls int
	nativeCOMUnadviseCall = func(function, gotPoint, cookie uintptr) uintptr {
		calls++
		if function != 0x7654 || gotPoint != pointPointer || cookie != 53 {
			t.Errorf("Unadvise function=%#x point=%#x cookie=%d", function, gotPoint, cookie)
		}
		return nativeCOMSOK
	}
	if err := subscription.Unadvise(); err != nil {
		t.Fatalf("retry Unadvise after vtable repair: %v", err)
	}
	if subscription.Cookie() != 0 {
		t.Fatal("successful retry did not clear cookie")
	}
	point.mu.Lock()
	active = point.activeSubscriptions
	point.mu.Unlock()
	if active != 0 {
		t.Fatalf("active subscriptions after retry=%d; want 0", active)
	}
	if calls != 1 {
		t.Fatalf("Unadvise calls=%d; want 1 (invalid entry must not call COM)", calls)
	}
	if err := point.Close(); err != nil {
		t.Fatalf("Close after successful retry: %v", err)
	}
}


func TestNativeAutomationConnectionPointAdviseRejectsNullVTableEntryAndRollsBack(t *testing.T) {
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	vtable := (*[7]uintptr)(unsafe.Pointer(pointObject.object[0]))
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	nativeCOMReleaseCall = func(_, _ uintptr) {}

	vtable[5] = 0
	if subscription, err := point.Advise(0x1234); err == nil || subscription != nil || !strings.Contains(err.Error(), "vtable entry is NULL") {
		t.Fatalf("Advise with NULL vtable entry subscription=%v error=%v; want validation error and no subscription", subscription, err)
	}
	point.mu.Lock()
	active := point.activeSubscriptions
	point.mu.Unlock()
	if active != 0 {
		t.Fatalf("active subscriptions after rejected Advise=%d; want reservation rolled back to zero", active)
	}
	if err := point.Close(); err != nil {
		t.Fatalf("Close after rejected Advise: %v", err)
	}
	if !point.closed || point.pointer != 0 {
		t.Fatalf("point state after Close: closed=%v pointer=%#x; want closed/zero", point.closed, point.pointer)
	}
}
