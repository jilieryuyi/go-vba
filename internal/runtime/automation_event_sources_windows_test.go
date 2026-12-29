//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestNativeAutomationEventSourcesDetectsAmbiguousEventNames(t *testing.T) {
	sources, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{Identity:typelib.TypeIdentity{Name:"IWidgetEvents"}, IID:NativeAutomationInterfaceID{Data1:1}, Members:[]NativeAutomationEventMember{{Name:"Changed", DISPID:1}}},
		{Identity:typelib.TypeIdentity{Name:"IControlEvents"}, IID:NativeAutomationInterfaceID{Data1:2}, Members:[]NativeAutomationEventMember{{Name:"Changed", DISPID:2}}},
	})
	if err != nil { t.Fatal(err) }
	if len(sources.ambiguous["changed"]) != 1 || sources.byEvent["changed"] == nil {
		t.Fatalf("ambiguous routing state: %+v", sources.ambiguous)
	}
	if _, err := sources.SubscribeAutomationEvent("Changed", func([]AutomationEventArgument) error { return nil }); err == nil ||
		!strings.Contains(err.Error(), "multiple source interfaces") {
		t.Fatalf("ambiguous event subscription error = %v", err)
	}
}

func TestNativeAutomationEventSourcesRoutesUniqueNames(t *testing.T) {
	sources, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{Identity:typelib.TypeIdentity{Name:"IWidgetEvents"}, IID:NativeAutomationInterfaceID{Data1:1}, Members:[]NativeAutomationEventMember{{Name:"Opened", DISPID:1}}},
		{Identity:typelib.TypeIdentity{Name:"IControlEvents"}, IID:NativeAutomationInterfaceID{Data1:2}, Members:[]NativeAutomationEventMember{{Name:"Clicked", DISPID:2}}},
	})
	if err != nil { t.Fatal(err) }
	if sources.byEvent["opened"] != sources.byInterface["iwidgetevents"] ||
		sources.byEvent["clicked"] != sources.byInterface["icontrolevents"] {
		t.Fatal("unique events were not routed to their declaring interfaces")
	}
	if _, err := sources.SubscribeAutomationEvent("Missing", func([]AutomationEventArgument) error { return nil }); err == nil {
		t.Fatal("expected unknown event error")
	}
}

func TestNativeAutomationEventSourcesPrefersSingleDefaultSource(t *testing.T) {
	sources, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{Identity:typelib.TypeIdentity{Name:"INonDefault"}, IID:NativeAutomationInterfaceID{Data1:1}, Members:[]NativeAutomationEventMember{{Name:"Changed", DISPID:1}}},
		{Identity:typelib.TypeIdentity{Name:"IDefault"}, IID:NativeAutomationInterfaceID{Data1:2}, DefaultSource:true, Members:[]NativeAutomationEventMember{{Name:"Changed", DISPID:2}}},
	})
	if err != nil { t.Fatal(err) }
	if sources.byEvent["changed"] != sources.byInterface["idefault"] {
		t.Fatal("duplicate event was not routed to the single default source interface")
	}
	if len(sources.ambiguous["changed"]) != 0 {
		t.Fatalf("default source event remains ambiguous: %v", sources.ambiguous["changed"])
	}
}

func TestNativeAutomationEventSourcesKeepsAmbiguousWithoutDefault(t *testing.T) {
	sources, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{Identity:typelib.TypeIdentity{Name:"IFirst"}, IID:NativeAutomationInterfaceID{Data1:1}, Members:[]NativeAutomationEventMember{{Name:"Changed", DISPID:1}}},
		{Identity:typelib.TypeIdentity{Name:"ISecond"}, IID:NativeAutomationInterfaceID{Data1:2}, Members:[]NativeAutomationEventMember{{Name:"Changed", DISPID:2}}},
	})
	if err != nil { t.Fatal(err) }
	if len(sources.ambiguous["changed"]) == 0 {
		t.Fatal("duplicate event without default source must remain ambiguous")
	}
}

func TestNativeAutomationEventSourcesRejectsMultipleDefaultInterfaces(t *testing.T) {
	sources, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{Identity:typelib.TypeIdentity{Name:"IFirstDefault"}, IID:NativeAutomationInterfaceID{Data1:1}, DefaultSource:true, Members:[]NativeAutomationEventMember{{Name:"Changed", DISPID:1}}},
		{Identity:typelib.TypeIdentity{Name:"ISecondDefault"}, IID:NativeAutomationInterfaceID{Data1:2}, DefaultSource:true, Members:[]NativeAutomationEventMember{{Name:"Changed", DISPID:2}}},
	})
	if err != nil { t.Fatal(err) }
	if len(sources.ambiguous["changed"]) == 0 {
		t.Fatal("multiple default source interfaces must remain ambiguous")
	}
	if _, err := sources.SubscribeAutomationEvent("Changed", func([]AutomationEventArgument) error { return nil }); err == nil {
		t.Fatal("expected ambiguous multiple-default event subscription to fail")
	}
}

func TestNativeAutomationEventSourcesRejectsDuplicateInterfaceNamesCaseInsensitively(t *testing.T) {
	_, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{Identity: typelib.TypeIdentity{Name: "IWidgetEvents"}, IID: NativeAutomationInterfaceID{Data1: 1}, Members: []NativeAutomationEventMember{{Name: "Opened", DISPID: 1}}},
		{Identity: typelib.TypeIdentity{Name: "iwidgetevents"}, IID: NativeAutomationInterfaceID{Data1: 2}, Members: []NativeAutomationEventMember{{Name: "Closed", DISPID: 2}}},
	})
	if err == nil || !strings.Contains(err.Error(), "duplicate outgoing event interface") {
		t.Fatalf("duplicate case-insensitive interface name error = %v", err)
	}
}

func TestNativeAutomationEventSourcesRejectsDuplicateInterfaceIIDs(t *testing.T) {
	_, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{Identity: typelib.TypeIdentity{Name: "IFirstEvents"}, IID: NativeAutomationInterfaceID{Data1: 7}, Members: []NativeAutomationEventMember{{Name: "Opened", DISPID: 1}}},
		{Identity: typelib.TypeIdentity{Name: "ISecondEvents"}, IID: NativeAutomationInterfaceID{Data1: 7}, Members: []NativeAutomationEventMember{{Name: "Closed", DISPID: 2}}},
	})
	if err == nil || !strings.Contains(err.Error(), "share IID") {
		t.Fatalf("duplicate IID error = %v", err)
	}
}

func TestNativeAutomationEventSourcesRejectsBlankInterfaceName(t *testing.T) {
	_, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{Identity: typelib.TypeIdentity{Name: "  "}, IID: NativeAutomationInterfaceID{Data1: 1}, Members: []NativeAutomationEventMember{{Name: "Opened", DISPID: 1}}},
	})
	if err == nil || !strings.Contains(err.Error(), "empty name") {
		t.Fatalf("blank interface name error = %v", err)
	}
}

func TestNativeAutomationEventSourcesDefaultSelectionIsPerEvent(t *testing.T) {
	sources, err := NewNativeAutomationEventSources(new(NativeAutomationSTA), new(NativeAutomationDispatchReference), []NativeAutomationEventInterfaceMetadata{
		{
			Identity: typelib.TypeIdentity{Name: "IPrimaryEvents"},
			IID: NativeAutomationInterfaceID{Data1: 1},
			DefaultSource: true,
			Members: []NativeAutomationEventMember{
				{Name: "Changed", DISPID: 1},
				{Name: "Opened", DISPID: 2},
			},
		},
		{
			Identity: typelib.TypeIdentity{Name: "ISecondaryEvents"},
			IID: NativeAutomationInterfaceID{Data1: 2},
			Members: []NativeAutomationEventMember{
				{Name: "Changed", DISPID: 3},
				{Name: "Closed", DISPID: 4},
			},
		},
		{
			Identity: typelib.TypeIdentity{Name: "ITertiaryEvents"},
			IID: NativeAutomationInterfaceID{Data1: 3},
			Members: []NativeAutomationEventMember{
				{Name: "Changed", DISPID: 5},
				{Name: "Saved", DISPID: 6},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	primary := sources.byInterface["iprimaryevents"]
	secondary := sources.byInterface["isecondaryevents"]
	if sources.byEvent["changed"] != primary {
		t.Fatal("duplicate event was not routed to the sole default source")
	}
	if sources.byEvent["opened"] != primary {
		t.Fatal("unique default-source event was not routed to its declaring interface")
	}
	if sources.byEvent["closed"] != secondary {
		t.Fatal("unique non-default event was not routed to its declaring interface")
	}
	if sources.byEvent["saved"] != sources.byInterface["itertiaryevents"] {
		t.Fatal("unique tertiary event was not routed to its declaring interface")
	}
	if len(sources.ambiguous["changed"]) != 0 {
		t.Fatalf("default-selected event remains ambiguous: %v", sources.ambiguous["changed"])
	}
}


func TestNativeAutomationEventSourceCleanupRetryRequiresApartmentForRetainedOwners(t *testing.T) {
	cases := []struct {
		name    string
		cleanup *NativeAutomationEventSourceCleanupError
	}{
		{
			name:    "subscription",
			cleanup: &NativeAutomationEventSourceCleanupError{Subscription: new(NativeAutomationEventSubscription)},
		},
		{
			name:    "connection point",
			cleanup: &NativeAutomationEventSourceCleanupError{Point: new(NativeAutomationConnectionPoint)},
		},
		{
			name:    "event sink",
			cleanup: &NativeAutomationEventSourceCleanupError{Sink: new(NativeAutomationEventSink)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cleanup.RetryCleanup()
			if err == nil || !strings.Contains(err.Error(), "no STA apartment") {
				t.Fatalf("RetryCleanup error = %v, want missing-apartment error", err)
			}
		})
	}
}

func TestNativeAutomationEventSourceCleanupRetryWithoutOwnersIsIdempotent(t *testing.T) {
	cleanup := new(NativeAutomationEventSourceCleanupError)
	if err := cleanup.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup without retained owners: %v", err)
	}
	if err := cleanup.RetryCleanup(); err != nil {
		t.Fatalf("second RetryCleanup without retained owners: %v", err)
	}
}

func TestNativeAutomationEventSourceCleanupRetryAfterSTAClosureRetainsOwners(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start STA: %v", err)
	}
	if err := apartment.Close(); err != nil {
		t.Fatalf("close STA: %v", err)
	}

	subscription := new(NativeAutomationEventSubscription)
	point := new(NativeAutomationConnectionPoint)
	sink := new(NativeAutomationEventSink)
	cleanup := &NativeAutomationEventSourceCleanupError{
		Apartment:     apartment,
		Subscription:  subscription,
		Point:         point,
		Sink:          sink,
	}
	if err := cleanup.RetryCleanup(); !errors.Is(err, ErrNativeAutomationApartmentClosed) {
		t.Fatalf("RetryCleanup error = %v, want closed-apartment error", err)
	}
	if cleanup.Apartment != apartment || cleanup.Subscription != subscription ||
		cleanup.Point != point || cleanup.Sink != sink {
		t.Fatal("failed retry discarded one or more retained COM owners")
	}
}


func TestNativeAutomationEventSourceCleanupRetryIsAtomicAgainstSTAClosure(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start source STA: %v", err)
	}
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer goruntime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	cleanup := &NativeAutomationEventSourceCleanupError{
		Apartment: apartment,
		Point: point,
	}

	oldRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = oldRelease }()
	enteredRelease := make(chan struct{})
	allowRelease := make(chan struct{})
	var releaseCalls atomic.Int32
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer != pointPointer {
			t.Errorf("unexpected Release pointer=%#x; want %#x", pointer, pointPointer)
		}
		releaseCalls.Add(1)
		close(enteredRelease)
		<-allowRelease
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- cleanup.RetryCleanup() }()
	select {
	case <-enteredRelease:
	case <-time.After(3 * time.Second):
		t.Fatal("cleanup retry did not begin releasing the connection point")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- apartment.Close() }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		apartment.mu.Lock()
		closed := apartment.closed
		apartment.mu.Unlock()
		if closed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("STA Close did not publish its shutdown edge")
		}
		time.Sleep(time.Millisecond)
	}
	close(allowRelease)

	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("event source cleanup retry: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("event source cleanup retry did not finish")
	}
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("STA Close: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("STA did not exit after accepted cleanup retry")
	}
	if !point.closed || point.pointer != 0 || releaseCalls.Load() != 1 {
		t.Fatalf("cleanup incomplete pointClosed=%v point=%#x releases=%d",
			point.closed, point.pointer, releaseCalls.Load())
	}
	if cleanup.Apartment != nil || cleanup.Point != nil {
		t.Fatal("successful cleanup retry did not relinquish retained owners")
	}
}


func TestNativeAutomationEventSourceRecoversCookieFromJoinedAdviseError(t *testing.T) {
	subscription := &NativeAutomationEventSubscription{cookie: 91}
	adviseErr := &NativeAutomationAdviseError{
		Cause: errors.New("injected Advise HRESULT failure"),
		Subscription: subscription,
	}
	joined := errors.Join(adviseErr, errors.New("temporary sink lease release failure"))
	if got := nativeAutomationAdviseCleanupSubscription(joined); got != subscription {
		t.Fatalf("recovered failed-Advise subscription=%p; want retained subscription %p", got, subscription)
	}
	if got := nativeAutomationAdviseCleanupSubscription(errors.New("unrelated setup failure")); got != nil {
		t.Fatalf("unrelated error produced cleanup subscription %p; want nil", got)
	}
	if got := nativeAutomationAdviseCleanupSubscription(nil); got != nil {
		t.Fatalf("nil error produced cleanup subscription %p; want nil", got)
	}
}


func TestNativeAutomationEventSourceCleanupRetryRetainsFailedAdviseCookie(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start source STA: %v", err)
	}
	defer apartment.Close()

	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer goruntime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer, activeSubscriptions: 1}
	subscription := &NativeAutomationEventSubscription{connectionPoint: point, cookie: 91}
	cleanup := &NativeAutomationEventSourceCleanupError{
		Cause: errors.New("injected Advise failure"),
		Apartment: apartment,
		Subscription: subscription,
		Point: point,
	}

	oldUnadvise, oldRelease := nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMUnadviseCall, nativeCOMReleaseCall = oldUnadvise, oldRelease
	}()
	unadviseCalls := 0
	releaseCalls := 0
	nativeCOMUnadviseCall = func(function, gotPoint, cookie uintptr) uintptr {
		unadviseCalls++
		if gotPoint != pointPointer || cookie != 91 {
			t.Errorf("Unadvise point=%#x cookie=%d; want point=%#x cookie=91", gotPoint, cookie, pointPointer)
		}
		if unadviseCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		return 0
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer != pointPointer {
			t.Errorf("unexpected Release pointer=%#x; want %#x", pointer, pointPointer)
		}
		releaseCalls++
	}

	if err := cleanup.RetryCleanup(); err == nil || !strings.Contains(err.Error(), "Unadvise failed") {
		t.Fatalf("first cleanup retry error=%v; want injected Unadvise failure", err)
	}
	if cleanup.Subscription != subscription || cleanup.Point != point || cleanup.Apartment != apartment {
		t.Fatal("failed Unadvise retry discarded retained cleanup owners")
	}
	if subscription.Cookie() != 91 || point.closed || point.pointer != pointPointer {
		t.Fatal("failed Unadvise retry changed the live cookie or connection point")
	}
	if releaseCalls != 0 {
		t.Fatalf("connection-point Release calls after failed Unadvise=%d; want 0", releaseCalls)
	}

	if err := cleanup.RetryCleanup(); err != nil {
		t.Fatalf("second cleanup retry: %v", err)
	}
	if unadviseCalls != 2 || releaseCalls != 1 {
		t.Fatalf("Unadvise calls=%d Release calls=%d; want 2 and 1", unadviseCalls, releaseCalls)
	}
	if subscription.Cookie() != 0 || !point.closed || point.pointer != 0 {
		t.Fatal("successful cleanup retry did not close subscription and connection point")
	}
	if cleanup.Subscription != nil || cleanup.Point != nil || cleanup.Apartment != nil {
		t.Fatal("successful cleanup retry retained COM owners")
	}
}


func TestNativeAutomationEventSourceSubscribeAdviseFailureRetainsAndRetriesFullCleanup(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start source STA: %v", err)
	}
	defer apartment.Close()

	sourceObject, sourcePointer := newFakeNativeCOMObject(3)
	containerObject, containerPointer := newFakeNativeCOMObject(5)
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	// These fake COM addresses cross the callback seam as uintptr values.
	// Keep both the inline interface cells and separately allocated vtables
	// pinned while the callbacks force GC and cleanup retries use the objects.
	var fixturePinner goruntime.Pinner
	fixturePinner.Pin(&sourceObject.object[0])
	fixturePinner.Pin(&sourceObject.vtable[0])
	fixturePinner.Pin(&containerObject.object[0])
	fixturePinner.Pin(&containerObject.vtable[0])
	fixturePinner.Pin(&pointObject.object[0])
	fixturePinner.Pin(&pointObject.vtable[0])
	defer func() {
		fixturePinner.Unpin()
		goruntime.KeepAlive(sourceObject)
		goruntime.KeepAlive(containerObject)
		goruntime.KeepAlive(pointObject)
	}()

	outgoingIID := NativeAutomationInterfaceID{Data1: 0x12345678, Data2: 0x4321}
	sourceReference, err := AdoptNativeAutomationDispatchReference(sourcePointer)
	if err != nil {
		t.Fatalf("adopt fake source IDispatch: %v", err)
	}
	eventSource, err := NewNativeAutomationEventSource(apartment, sourceReference, outgoingIID,
		[]NativeAutomationEventMember{{Name: "Changed", DISPID: 17}})
	if err != nil {
		t.Fatalf("create event source: %v", err)
	}

	oldQuery, oldFind := nativeCOMQueryInterfaceCall, nativeCOMFindConnectionPointCall
	oldAdvise, oldUnadvise := nativeCOMAdviseCall, nativeCOMUnadviseCall
	oldRelease := nativeCOMReleaseCall
	oldSinkRelease := nativeEventSinkOwnerReleaseCall
	defer func() {
		nativeCOMQueryInterfaceCall, nativeCOMFindConnectionPointCall = oldQuery, oldFind
		nativeCOMAdviseCall, nativeCOMUnadviseCall = oldAdvise, oldUnadvise
		nativeCOMReleaseCall = oldRelease
		nativeEventSinkOwnerReleaseCall = oldSinkRelease
	}()

	var mu sync.Mutex
	containerReleases, pointReleases, sourceReleases, sinkOwnerReleases := 0, 0, 0, 0
	unadviseCalls := 0
	var advisedSink uintptr
	nativeCOMQueryInterfaceCall = func(function, pointer, iid, result uintptr) uintptr {
		if pointer != sourcePointer {
			t.Errorf("QueryInterface pointer=%#x; want source %#x", pointer, sourcePointer)
		}
		goruntime.GC()
		*(*uintptr)(unsafe.Pointer(result)) = containerPointer
		return 0
	}
	nativeCOMFindConnectionPointCall = func(function, container, iid, result uintptr) uintptr {
		if container != containerPointer {
			t.Errorf("FindConnectionPoint container=%#x; want %#x", container, containerPointer)
		}
		goruntime.GC()
		*(*uintptr)(unsafe.Pointer(result)) = pointPointer
		return 0
	}
	nativeCOMAdviseCall = func(function, point, sink, cookie uintptr) uintptr {
		if point != pointPointer || sink == 0 {
			t.Errorf("Advise point=%#x sink=%#x", point, sink)
		}
		advisedSink = sink
		if nativeEventAddRef(sink) == 0 {
			t.Error("fake COM Advise could not AddRef the event sink")
		}
		goruntime.GC()
		*(*uint32)(unsafe.Pointer(cookie)) = 91
		return uintptr(uint32(0x80004005))
	}
	nativeCOMUnadviseCall = func(function, point, cookie uintptr) uintptr {
		unadviseCalls++
		if point != pointPointer || cookie != 91 {
			t.Errorf("Unadvise point=%#x cookie=%d; want point=%#x cookie=91", point, cookie, pointPointer)
		}
		if unadviseCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		if advisedSink == 0 || nativeEventRelease(advisedSink) == 0 {
			t.Error("fake COM Unadvise could not release its event-sink reference")
		}
		return 0
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		mu.Lock()
		defer mu.Unlock()
		switch pointer {
		case containerPointer:
			containerReleases++
		case pointPointer:
			pointReleases++
		case sourcePointer:
			sourceReleases++
		default:
			t.Errorf("unexpected native COM Release pointer=%#x", pointer)
		}
	}
	nativeEventSinkOwnerReleaseCall = func(pointer uintptr) (uintptr, error) {
		mu.Lock()
		sinkOwnerReleases++
		mu.Unlock()
		return oldSinkRelease(pointer)
	}

	unsubscribe, subscribeErr := eventSource.SubscribeAutomationEvent("Changed", func([]AutomationEventArgument) error { return nil })
	if unsubscribe != nil {
		t.Fatal("SubscribeAutomationEvent returned an unsubscribe function after failed Advise")
	}
	var cleanupErr *NativeAutomationEventSourceCleanupError
	if !errors.As(subscribeErr, &cleanupErr) {
		t.Fatalf("SubscribeAutomationEvent error=%v; want retained cleanup error", subscribeErr)
	}
	if cleanupErr.Subscription == nil || cleanupErr.Point == nil || cleanupErr.Sink == nil || cleanupErr.Apartment != apartment {
		t.Fatal("setup rollback did not retain subscription, point, sink, and STA owners")
	}
	if cleanupErr.Subscription.Cookie() != 91 {
		t.Fatalf("retained failed-Advise cookie=%d; want 91", cleanupErr.Subscription.Cookie())
	}
	if unadviseCalls != 1 || pointReleases != 0 || sinkOwnerReleases != 0 {
		t.Fatalf("after failed rollback: Unadvise=%d point Release=%d sink owner Release=%d; want 1, 0, 0",
			unadviseCalls, pointReleases, sinkOwnerReleases)
	}
	if state := nativeEventState(advisedSink); state == nil || state.refs.Load() != 2 {
		t.Fatalf("failed rollback sink state=%v; want live sink with owner and connection-point references", state)
	}

	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("retry complete SubscribeAutomationEvent cleanup: %v", err)
	}
	if unadviseCalls != 2 || pointReleases != 1 || containerReleases != 1 || sinkOwnerReleases != 1 {
		t.Fatalf("final counts Unadvise=%d point Release=%d container Release=%d sink owner Release=%d; want 2, 1, 1, 1",
			unadviseCalls, pointReleases, containerReleases, sinkOwnerReleases)
	}
	if cleanupErr.Subscription != nil || cleanupErr.Point != nil || cleanupErr.Sink != nil || cleanupErr.Apartment != nil {
		t.Fatal("successful full cleanup retained COM owners")
	}
	if state := nativeEventState(advisedSink); state != nil {
		t.Fatalf("event sink remained registered after full cleanup: refs=%d", state.refs.Load())
	}
	if err := apartment.Do(func() error { return sourceReference.Close() }); err != nil {
		t.Fatalf("release fake source IDispatch: %v", err)
	}
	if sourceReleases != 1 {
		t.Fatalf("source Release calls=%d; want 1", sourceReleases)
	}
}


func TestNativeAutomationEventSourceSubscribeInvokeAndUnsubscribeLifecycle(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start source STA: %v", err)
	}
	defer apartment.Close()

	sourceObject, sourcePointer := newFakeNativeCOMObject(3)
	containerObject, containerPointer := newFakeNativeCOMObject(5)
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	// These fake COM objects cross the test seam as uintptr interface
	// addresses. Pin both their inline IUnknown cells and their separately
	// allocated vtable backing arrays while callbacks force garbage collection.
	var fixturePinner goruntime.Pinner
	fixturePinner.Pin(&sourceObject.object[0])
	fixturePinner.Pin(&sourceObject.vtable[0])
	fixturePinner.Pin(&containerObject.object[0])
	fixturePinner.Pin(&containerObject.vtable[0])
	fixturePinner.Pin(&pointObject.object[0])
	fixturePinner.Pin(&pointObject.vtable[0])
	defer func() {
		fixturePinner.Unpin()
		goruntime.KeepAlive(sourceObject)
		goruntime.KeepAlive(containerObject)
		goruntime.KeepAlive(pointObject)
	}()

	outgoingIID := NativeAutomationInterfaceID{Data1: 0x12345678, Data2: 0x4321}
	sourceReference, err := AdoptNativeAutomationDispatchReference(sourcePointer)
	if err != nil {
		t.Fatalf("adopt fake source IDispatch: %v", err)
	}
	eventSource, err := NewNativeAutomationEventSource(apartment, sourceReference, outgoingIID,
		[]NativeAutomationEventMember{{Name: "Changed", DISPID: 17, Parameters: []NativeAutomationEventParameter{{Name: "Value", DISPID: 0, Direction: "inout", ParameterType: "Long"}}}})
	if err != nil {
		t.Fatalf("create event source: %v", err)
	}

	oldQuery, oldFind := nativeCOMQueryInterfaceCall, nativeCOMFindConnectionPointCall
	oldAdvise, oldUnadvise := nativeCOMAdviseCall, nativeCOMUnadviseCall
	oldRelease := nativeCOMReleaseCall
	oldSinkRelease := nativeEventSinkOwnerReleaseCall
	defer func() {
		nativeCOMQueryInterfaceCall, nativeCOMFindConnectionPointCall = oldQuery, oldFind
		nativeCOMAdviseCall, nativeCOMUnadviseCall = oldAdvise, oldUnadvise
		nativeCOMReleaseCall = oldRelease
		nativeEventSinkOwnerReleaseCall = oldSinkRelease
	}()

	var mu sync.Mutex
	containerReleases, pointReleases, sourceReleases, sinkOwnerReleases := 0, 0, 0, 0
	unadviseCalls, adviseCalls := 0, 0
	var advisedSink uintptr
	nativeCOMQueryInterfaceCall = func(function, pointer, iid, result uintptr) uintptr {
		if pointer != sourcePointer {
			t.Errorf("QueryInterface pointer=%#x; want source %#x", pointer, sourcePointer)
		}
		goruntime.GC()
		*(*uintptr)(unsafe.Pointer(result)) = containerPointer
		return 0
	}
	nativeCOMFindConnectionPointCall = func(function, container, iid, result uintptr) uintptr {
		if container != containerPointer {
			t.Errorf("FindConnectionPoint container=%#x; want %#x", container, containerPointer)
		}
		goruntime.GC()
		*(*uintptr)(unsafe.Pointer(result)) = pointPointer
		return 0
	}
	nativeCOMAdviseCall = func(function, point, sink, cookie uintptr) uintptr {
		adviseCalls++
		if point != pointPointer || sink == 0 {
			t.Errorf("Advise point=%#x sink=%#x", point, sink)
		}
		advisedSink = sink
		if nativeEventAddRef(sink) == 0 {
			t.Error("fake COM Advise could not AddRef the event sink")
		}
		goruntime.GC()
		*(*uint32)(unsafe.Pointer(cookie)) = 92
		return 0
	}
	nativeCOMUnadviseCall = func(function, point, cookie uintptr) uintptr {
		unadviseCalls++
		if point != pointPointer || cookie != 92 {
			t.Errorf("Unadvise point=%#x cookie=%d; want point=%#x cookie=92", point, cookie, pointPointer)
		}
		if advisedSink == 0 || nativeEventRelease(advisedSink) == 0 {
			t.Error("fake COM Unadvise could not release its event-sink reference")
		}
		return 0
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		mu.Lock()
		defer mu.Unlock()
		switch pointer {
		case containerPointer:
			containerReleases++
		case pointPointer:
			pointReleases++
		case sourcePointer:
			sourceReleases++
		default:
			t.Errorf("unexpected native COM Release pointer=%#x", pointer)
		}
	}
	nativeEventSinkOwnerReleaseCall = func(pointer uintptr) (uintptr, error) {
		mu.Lock()
		sinkOwnerReleases++
		mu.Unlock()
		return oldSinkRelease(pointer)
	}

	var callbackCalls atomic.Int32
	var unsubscribe func()
	var unsubscribeFromCallback atomic.Bool
	var invokeLeasePreservedSink atomic.Bool
	unsubscribe, err = eventSource.SubscribeAutomationEvent("Changed", func(arguments []AutomationEventArgument) error {
		if len(arguments) != 1 {
			return fmt.Errorf("event argument count=%d; want 1", len(arguments))
		}
		if !arguments[0].ByReference || arguments[0].Reference == nil {
			return errors.New("event Value argument is not a live ByRef reference")
		}
		if arguments[0].Name != "Value" || arguments[0].Direction != "inout" {
			return fmt.Errorf("event argument metadata=%+v", arguments[0])
		}
		callbackCalls.Add(1)
		if err := arguments[0].Reference.Write(Long(99)); err != nil {
			return err
		}
		// Re-enter Unsubscribe from the owning STA while IDispatch::Invoke is
		// still active. The Invoke lease must keep the sink alive until return.
		unsubscribe()
		unsubscribeFromCallback.Store(true)
		// Unadvise and owner Close have completed, but the active Invoke must
		// still own the final sink reference until this handler returns.
		state := nativeEventState(advisedSink)
		if state == nil || state.refs.Load() != 1 {
			return fmt.Errorf("sink state after reentrant unsubscribe=%v; want one in-flight Invoke reference", state)
		}
		invokeLeasePreservedSink.Store(true)
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeAutomationEvent: %v", err)
	}
	if unsubscribe == nil {
		t.Fatal("SubscribeAutomationEvent returned nil unsubscribe function")
	}
	if adviseCalls != 1 || advisedSink == 0 {
		t.Fatalf("Advise calls=%d sink=%#x; want one live subscription", adviseCalls, advisedSink)
	}

	var nullIID nativeCOMGUID
	var callerValue int32 = 41
	var nativeArgument nativeVARIANTARGLayout
	nativeArgument.vt = uint16(AutomationVTI4 | AutomationVTByRef)
	params := nativeEventDISPPARAMS{ArgCount: 1}

	// The fake COM Invoke call receives uintptr addresses and can re-enter Go
	// while the caller's stack is active. uintptr conversion alone neither
	// keeps these objects alive nor prevents stack relocation, so pin every
	// Go-backed ABI buffer for the complete synchronous call.
	var argumentPinner goruntime.Pinner
	argumentPinner.Pin(&nullIID)
	argumentPinner.Pin(&callerValue)
	argumentPinner.Pin(&nativeArgument)
	argumentPinner.Pin(&params)
	defer argumentPinner.Unpin()

	binary.LittleEndian.PutUint64(nativeArgument.unionBytes()[:8], uint64(uintptr(unsafe.Pointer(&callerValue))))
	params.Args = uintptr(unsafe.Pointer(&nativeArgument))
	if hr := nativeEventInvoke(advisedSink, 17, uintptr(unsafe.Pointer(&nullIID)), 0, 1,
		uintptr(unsafe.Pointer(&params)), 0, 0, 0); hr != nativeCOMSOK {
		t.Fatalf("event Invoke HRESULT=%#x; want S_OK", hr)
	}
	if got := callbackCalls.Load(); got != 1 {
		t.Fatalf("event callback calls=%d; want 1", got)
	}
	if callerValue != 99 {
		t.Fatalf("caller ByRef LONG=%d; want 99", callerValue)
	}
	if !unsubscribeFromCallback.Load() {
		t.Fatal("event callback did not complete reentrant Unsubscribe")
	}
	if !invokeLeasePreservedSink.Load() {
		t.Fatal("in-flight Invoke did not retain the sink after reentrant Unsubscribe")
	}

	unsubscribe()
	unsubscribe() // Successful teardown is idempotent.
	if unadviseCalls != 1 || pointReleases != 1 || containerReleases != 1 || sinkOwnerReleases != 1 {
		t.Fatalf("teardown counts Unadvise=%d point Release=%d container Release=%d sink owner Release=%d; want 1, 1, 1, 1",
			unadviseCalls, pointReleases, containerReleases, sinkOwnerReleases)
	}
	if state := nativeEventState(advisedSink); state != nil {
		t.Fatalf("event sink remained registered after unsubscribe: refs=%d", state.refs.Load())
	}
	if err := apartment.Do(func() error { return sourceReference.Close() }); err != nil {
		t.Fatalf("release fake source IDispatch: %v", err)
	}
	if sourceReleases != 1 {
		t.Fatalf("source Release calls=%d; want 1", sourceReleases)
	}
}


func TestNativeAutomationEventUnsubscribeRetriesFailureAndIsIdempotent(t *testing.T) {
	var calls atomic.Int32
	unsubscribe := newNativeAutomationEventUnsubscribe(func() error {
		if calls.Add(1) == 1 {
			return errors.New("injected unsubscribe failure")
		}
		return nil
	})

	func() {
		defer func() {
			value := recover()
			if value == nil || !strings.Contains(fmt.Sprint(value), "injected unsubscribe failure") {
				t.Fatalf("first unsubscribe panic = %v, want injected cleanup failure", value)
			}
		}()
		unsubscribe()
	}()

	unsubscribe()
	unsubscribe()
	if got := calls.Load(); got != 2 {
		t.Fatalf("cleanup calls = %d, want one failed attempt and one successful attempt", got)
	}
}

func TestNativeAutomationEventUnsubscribeRejectsConcurrentCleanup(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	unsubscribe := newNativeAutomationEventUnsubscribe(func() error {
		calls.Add(1)
		close(entered)
		<-release
		return nil
	})

	firstDone := make(chan any, 1)
	go func() {
		defer func() { firstDone <- recover() }()
		unsubscribe()
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("first unsubscribe did not enter cleanup")
	}

	func() {
		defer func() {
			value := recover()
			if value == nil || !strings.Contains(fmt.Sprint(value), "already in progress") {
				t.Fatalf("concurrent unsubscribe panic = %v, want already-in-progress error", value)
			}
		}()
		unsubscribe()
	}()

	close(release)
	select {
	case value := <-firstDone:
		if value != nil {
			t.Fatalf("first unsubscribe unexpectedly panicked: %v", value)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("first unsubscribe did not finish")
	}

	unsubscribe()
	if got := calls.Load(); got != 1 {
		t.Fatalf("cleanup calls = %d, want exactly one successful cleanup", got)
	}
}
