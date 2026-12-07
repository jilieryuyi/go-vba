//go:build windows && amd64

package runtime

import (
	"errors"
	"runtime"
	"sync"
	"testing"
	"unsafe"
)

func newMarshaledTestCOMPointer() (uintptr, func()) {
	vtable := new([3]uintptr)
	vtable[0], vtable[1], vtable[2] = 1, 2, 3
	object := new([1]uintptr)
	object[0] = uintptr(unsafe.Pointer(&vtable[0]))
	return uintptr(unsafe.Pointer(&object[0])), func() {
		runtimeKeepAliveMarshaledTest(vtable, object)
	}
}

func runtimeKeepAliveMarshaledTest(values ...any) {
	for _, value := range values { runtime.KeepAlive(value) }
}

func TestNativeAutomationMarshaledInterfaceSTAtoMTAOneShot(t *testing.T) {
	source, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer source.Close()
	target, err := NewNativeAutomationMTA()
	if err != nil { t.Fatal(err) }
	defer target.Close()

	dispatch, keepDispatch := newMarshaledTestCOMPointer()
	defer keepDispatch()
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()
	unmarshaled, keepUnmarshaled := newMarshaledTestCOMPointer()
	defer keepUnmarshaled()

	originalAddRef, originalRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	originalMarshal, originalUnmarshal := nativeCOMMarshalCall, nativeCOMUnmarshalCall
	defer func() {
		nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease
		nativeCOMMarshalCall, nativeCOMUnmarshalCall = originalMarshal, originalUnmarshal
	}()

	var mu sync.Mutex
	var marshalThread, tempReleaseThread, unmarshalThread, streamReleaseThread, resultReleaseThread uint32
	var addRefCount, releaseCounts int
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if pointer != dispatch { t.Errorf("AddRef pointer=%#x want=%#x", pointer, dispatch) }
		addRefCount++
		return 2
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		mu.Lock()
		defer mu.Unlock()
		releaseCounts++
		switch pointer {
		case dispatch: tempReleaseThread = uint32(id)
		case stream: streamReleaseThread = uint32(id)
		case unmarshaled: resultReleaseThread = uint32(id)
		default: t.Errorf("unexpected Release pointer %#x", pointer)
		}
	}
	nativeCOMMarshalCall = func(iid, unknown, streamOut uintptr) uintptr {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		marshalThread = uint32(id)
		if unknown != dispatch { t.Errorf("marshal pointer=%#x want=%#x", unknown, dispatch) }
		*(*uintptr)(unsafe.Pointer(streamOut)) = stream
		return 0
	}
	nativeCOMUnmarshalCall = func(receivedStream, iid, resultOut uintptr) uintptr {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		unmarshalThread = uint32(id)
		if receivedStream != stream { t.Errorf("stream=%#x want=%#x", receivedStream, stream) }
		// CoGetInterfaceAndReleaseStream consumes and releases the stream.
		if err := releaseNativeAutomationInterface(receivedStream); err != nil { t.Errorf("release stream: %v", err) }
		*(*uintptr)(unsafe.Pointer(resultOut)) = unmarshaled
		return 0
	}

	reference, err := AdoptNativeAutomationDispatchReference(dispatch)
	if err != nil { t.Fatal(err) }
	lease, err := source.MarshalDispatchReference(reference)
	if err != nil { t.Fatal(err) }
	if lease == nil || lease.Consumed() { t.Fatal("new lease is nil or already consumed") }
	if marshalThread != source.threadID || tempReleaseThread != source.threadID {
		t.Fatalf("source thread mismatch: marshal=%d temp Release=%d source=%d", marshalThread, tempReleaseThread, source.threadID)
	}
	if addRefCount != 1 { t.Fatalf("temporary AddRef count=%d want=1", addRefCount) }

	targetReference, err := target.UnmarshalDispatchReference(lease)
	if err != nil { t.Fatal(err) }
	if !lease.Consumed() { t.Fatal("lease was not marked consumed") }
	if targetReference.Pointer() != unmarshaled { t.Fatalf("unmarshaled pointer=%#x want=%#x", targetReference.Pointer(), unmarshaled) }
	if err := target.Do(func() error { return targetReference.Close() }); err != nil { t.Fatal(err) }
	if unmarshalThread != target.threadID || streamReleaseThread != target.threadID || resultReleaseThread != target.threadID {
		t.Fatalf("target thread mismatch: unmarshal=%d stream Release=%d result Release=%d target=%d", unmarshalThread, streamReleaseThread, resultReleaseThread, target.threadID)
	}
	if err := target.UnmarshalDispatchReference(lease); !errors.Is(err, ErrNativeAutomationMarshaledInterfaceConsumed) {
		t.Fatalf("second unmarshal error=%v want consumed", err)
	}
	if err := source.Do(func() error { return reference.Close() }); err != nil { t.Fatal(err) }
}

func TestNativeAutomationMarshaledInterfaceUnmarshalFailureConsumesLease(t *testing.T) {
	target, err := NewNativeAutomationMTA()
	if err != nil { t.Fatal(err) }
	defer target.Close()
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()
	originalUnmarshal, originalRelease := nativeCOMUnmarshalCall, nativeCOMReleaseCall
	defer func() { nativeCOMUnmarshalCall, nativeCOMReleaseCall = originalUnmarshal, originalRelease }()
	released := 0
	nativeCOMReleaseCall = func(function, pointer uintptr) { if pointer == stream { released++ } }
	nativeCOMUnmarshalCall = func(received, iid, result uintptr) uintptr { if releaseErr := releaseNativeAutomationInterface(received); releaseErr != nil { t.Errorf("COM stream release: %v", releaseErr) }; return 0x80004005 }
	lease := &NativeAutomationMarshaledInterface{stream: stream}
	if _, err := target.UnmarshalDispatchReference(lease); err == nil { t.Fatal("expected unmarshal HRESULT failure") }
	if !lease.Consumed() { t.Fatal("failed unmarshal must still consume lease") }
	if released != 1 { t.Fatalf("CoGet stream Release count=%d want=1", released) }
	if _, err := target.UnmarshalDispatchReference(lease); !errors.Is(err, ErrNativeAutomationMarshaledInterfaceConsumed) {
		t.Fatalf("second unmarshal error=%v want consumed", err)
	}
}

func TestNativeAutomationMarshaledInterfaceCloseIsIdempotent(t *testing.T) {
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	releases := 0
	nativeCOMReleaseCall = func(function, pointer uintptr) { if pointer == stream { releases++ } }
	lease := &NativeAutomationMarshaledInterface{stream: stream}
	if err := lease.Close(); err != nil { t.Fatal(err) }
	if err := lease.Close(); err != nil { t.Fatal(err) }
	if releases != 1 { t.Fatalf("stream Release count=%d want=1", releases) }
}
