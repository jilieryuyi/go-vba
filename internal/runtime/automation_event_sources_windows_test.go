//go:build windows && amd64

package runtime

import (
	"errors"
	goruntime "runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
