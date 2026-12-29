//go:build windows && amd64

package runtime

import (
	"errors"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unsafe"
)

func newMarshaledTestCOMPointer() (uintptr, func()) {
	vtable := new([3]uintptr)
	vtable[0], vtable[1], vtable[2] = 1, 2, 3
	object := new([1]uintptr)
	object[0] = uintptr(unsafe.Pointer(&vtable[0]))
	var pin runtime.Pinner
	pin.Pin(&vtable[0])
	pin.Pin(&object[0])
	return uintptr(unsafe.Pointer(&object[0])), func() {
		pin.Unpin()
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
	originalReleaseMarshalData := nativeCOMReleaseMarshalDataCall
	defer func() {
		nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease
		nativeCOMMarshalCall, nativeCOMUnmarshalCall = originalMarshal, originalUnmarshal
		nativeCOMReleaseMarshalDataCall = originalReleaseMarshalData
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
		runtime.GC()
		if got := *(*nativeCOMGUID)(unsafe.Pointer(iid)); got != nativeCOMGUID(nativeCOMIIDDispatch) {
			t.Errorf("marshal IID=%#v want IID_IDispatch", got)
		}
		*(*uintptr)(unsafe.Pointer(streamOut)) = stream
		return 0
	}
	nativeCOMUnmarshalCall = func(receivedStream, iid, resultOut uintptr) uintptr {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		unmarshalThread = uint32(id)
		if receivedStream != stream { t.Errorf("stream=%#x want=%#x", receivedStream, stream) }
		runtime.GC()
		if got := *(*nativeCOMGUID)(unsafe.Pointer(iid)); got != nativeCOMGUID(nativeCOMIIDDispatch) {
			t.Errorf("unmarshal IID=%#v want IID_IDispatch", got)
		}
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
	if _, err := target.UnmarshalDispatchReference(lease); !errors.Is(err, ErrNativeAutomationMarshaledInterfaceConsumed) {
		t.Fatalf("second unmarshal error=%v want consumed", err)
	}
	if err := source.Do(func() error { return reference.Close() }); err != nil { t.Fatal(err) }
}

func TestNativeAutomationMarshalFailedHRESULTReleasesUnexpectedStreamForRetry(t *testing.T) {
	unknown, keepUnknown := newMarshaledTestCOMPointer()
	defer keepUnknown()
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()

	oldMarshal, oldRelease := nativeCOMMarshalCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMMarshalCall = oldMarshal
		nativeCOMReleaseCall = oldRelease
	}()

	const failedHRESULT = uintptr(0x80004005)
	panicCause := errors.New("injected unexpected IStream Release panic")
	var temporaryReleases, streamReleases int
	nativeCOMMarshalCall = func(iid, pointer, streamOut uintptr) uintptr {
		if pointer != unknown {
			t.Errorf("marshal pointer=%#x want=%#x", pointer, unknown)
		}
		*(*uintptr)(unsafe.Pointer(streamOut)) = stream
		return failedHRESULT
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		switch pointer {
		case unknown:
			temporaryReleases++
		case stream:
			streamReleases++
			if streamReleases == 1 {
				panic(panicCause)
			}
		default:
			t.Errorf("unexpected Release pointer %#x", pointer)
		}
	}

	_, err := marshalNativeAutomationPointer(unknown, NativeAutomationInterfaceID(nativeCOMIIDDispatch))
	if err == nil || !strings.Contains(err.Error(), "CoMarshalInterThreadInterfaceInStream failed") || !errors.Is(err, panicCause) {
		t.Fatalf("marshal error=%v want failed HRESULT and retained stream Release panic", err)
	}
	var cleanupErr *NativeAutomationReferenceCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("marshal error type=%T want *NativeAutomationReferenceCleanupError", err)
	}
	if cleanupErr.Cleanup == nil {
		t.Fatal("unexpected IStream output Release obligation was not retained")
	}
	if temporaryReleases != 1 || streamReleases != 1 {
		t.Fatalf("initial Release attempts: temporary=%d stream=%d want=1/1", temporaryReleases, streamReleases)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("retry unexpected IStream Release: %v", err)
	}
	if temporaryReleases != 1 || streamReleases != 2 {
		t.Fatalf("Release attempts after retry: temporary=%d stream=%d want=1/2", temporaryReleases, streamReleases)
	}
}


func TestNativeAutomationMarshalFailureRetainsBothReleaseRetries(t *testing.T) {
	unknown, keepUnknown := newMarshaledTestCOMPointer()
	defer keepUnknown()
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()

	oldMarshal, oldRelease := nativeCOMMarshalCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMMarshalCall = oldMarshal
		nativeCOMReleaseCall = oldRelease
	}()

	const failedHRESULT = uintptr(0x80004005)
	temporaryReleasePanic := errors.New("injected temporary Release panic")
	streamReleasePanic := errors.New("injected unexpected stream Release panic")
	var temporaryReleases, streamReleases int
	var cleanupOrder []string
	nativeCOMMarshalCall = func(iid, pointer, streamOut uintptr) uintptr {
		if pointer != unknown {
			t.Errorf("marshal pointer=%#x want=%#x", pointer, unknown)
		}
		*(*uintptr)(unsafe.Pointer(streamOut)) = stream
		return failedHRESULT
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		switch pointer {
		case unknown:
			cleanupOrder = append(cleanupOrder, "temporary")
			temporaryReleases++
			if temporaryReleases == 1 {
				panic(temporaryReleasePanic)
			}
		case stream:
			cleanupOrder = append(cleanupOrder, "stream")
			streamReleases++
			if streamReleases == 1 {
				panic(streamReleasePanic)
			}
		default:
			t.Errorf("unexpected Release pointer %#x", pointer)
		}
	}

	_, err := marshalNativeAutomationPointer(unknown, NativeAutomationInterfaceID(nativeCOMIIDDispatch))
	if err == nil || !errors.Is(err, temporaryReleasePanic) || !errors.Is(err, streamReleasePanic) {
		t.Fatalf("marshal error=%v want failed HRESULT and both Release panics", err)
	}
	var cleanupErr *NativeAutomationReferenceCleanupError
	if !errors.As(err, &cleanupErr) || cleanupErr == nil || cleanupErr.Cleanup == nil {
		t.Fatalf("marshal error=%T %v want combined retryable cleanup", err, err)
	}
	if temporaryReleases != 1 || streamReleases != 1 {
		t.Fatalf("initial Release attempts: temporary=%d stream=%d want=1/1", temporaryReleases, streamReleases)
	}
	if got, want := strings.Join(cleanupOrder, ","), "temporary,stream"; got != want {
		t.Fatalf("initial cleanup order=%q want=%q", got, want)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("retry both failed Release obligations: %v", err)
	}
	if temporaryReleases != 2 || streamReleases != 2 {
		t.Fatalf("Release attempts after retry: temporary=%d stream=%d want=2/2", temporaryReleases, streamReleases)
	}
	if got, want := strings.Join(cleanupOrder, ","), "temporary,stream,temporary,stream"; got != want {
		t.Fatalf("cleanup order=%q want=%q", got, want)
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 0 || !status.CleanupComplete {
		t.Fatalf("combined cleanup status=%#v want zero owned complete scope", status)
	}
}

func TestNativeAutomationMarshalFailureRetriesMarshalDataBeforeStreamRelease(t *testing.T) {
	unknown, keepUnknown := newMarshaledTestCOMPointer()
	defer keepUnknown()
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()

	oldMarshal, oldRelease, oldReleaseData := nativeCOMMarshalCall, nativeCOMReleaseCall, nativeCOMReleaseMarshalDataCall
	defer func() {
		nativeCOMMarshalCall = oldMarshal
		nativeCOMReleaseCall = oldRelease
		nativeCOMReleaseMarshalDataCall = oldReleaseData
	}()

	var temporaryReleaseAttempts, streamReleaseAttempts, releaseMarshalDataAttempts int
	var cleanupOrder []string
	temporaryReleasePanic := errors.New("injected temporary AddRef Release panic")
	marshalDataPanic := errors.New("injected CoReleaseMarshalData panic")
	nativeCOMMarshalCall = func(iid, pointer, streamOut uintptr) uintptr {
		if pointer != unknown {
			t.Errorf("marshal pointer=%#x want=%#x", pointer, unknown)
		}
		*(*uintptr)(unsafe.Pointer(streamOut)) = stream
		return 0
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		switch pointer {
		case unknown:
			cleanupOrder = append(cleanupOrder, "temporary-release")
			temporaryReleaseAttempts++
			if temporaryReleaseAttempts == 1 {
				panic(temporaryReleasePanic)
			}
		case stream:
			cleanupOrder = append(cleanupOrder, "stream-release")
			streamReleaseAttempts++
		default:
			t.Errorf("unexpected Release pointer %#x", pointer)
		}
	}
	nativeCOMReleaseMarshalDataCall = func(pointer uintptr) uintptr {
		if pointer != stream {
			t.Errorf("CoReleaseMarshalData stream=%#x want=%#x", pointer, stream)
		}
		cleanupOrder = append(cleanupOrder, "marshal-data")
		releaseMarshalDataAttempts++
		if releaseMarshalDataAttempts == 1 {
			panic(marshalDataPanic)
		}
		return 0
	}

	_, err := marshalNativeAutomationPointer(unknown, NativeAutomationInterfaceID(nativeCOMIIDDispatch))
	if !errors.Is(err, temporaryReleasePanic) || !errors.Is(err, marshalDataPanic) {
		t.Fatalf("marshal cleanup error=%v want both injected panics", err)
	}
	var cleanupErr *NativeAutomationReferenceCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("marshal cleanup error type=%T want *NativeAutomationReferenceCleanupError", err)
	}
	if cleanupErr.Cleanup == nil {
		t.Fatal("failed marshal rollback did not retain its cleanup scope")
	}
	if temporaryReleaseAttempts != 1 || releaseMarshalDataAttempts != 1 || streamReleaseAttempts != 0 {
		t.Fatalf("initial attempts: temporary Release=%d marshal data=%d stream Release=%d want 1/1/0",
			temporaryReleaseAttempts, releaseMarshalDataAttempts, streamReleaseAttempts)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("retry marshaled stream rollback: %v", err)
	}
	if temporaryReleaseAttempts != 2 || releaseMarshalDataAttempts != 2 || streamReleaseAttempts != 1 {
		t.Fatalf("after retry: temporary Release=%d marshal data=%d stream Release=%d want 2/2/1",
			temporaryReleaseAttempts, releaseMarshalDataAttempts, streamReleaseAttempts)
	}
	if got, want := strings.Join(cleanupOrder, ","), "temporary-release,marshal-data,temporary-release,marshal-data,stream-release"; got != want {
		t.Fatalf("cleanup order=%q want=%q", got, want)
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 0 || !status.CleanupComplete {
		t.Fatalf("completed marshal cleanup status=%#v want zero owned complete scope", status)
	}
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
	nativeCOMUnmarshalCall = func(received, iid, result uintptr) uintptr {
		if received != stream {
			t.Errorf("unmarshal stream=%#x want=%#x", received, stream)
		}
		if iid == 0 {
			t.Error("CoGetInterfaceAndReleaseStream received a NULL IID")
		} else if got := *(*nativeCOMGUID)(unsafe.Pointer(iid)); got != nativeCOMIIDDispatch {
			t.Errorf("unmarshal IID=%#v want IID_IDispatch (%#v)", got, nativeCOMIIDDispatch)
		}
		if result == 0 {
			t.Error("CoGetInterfaceAndReleaseStream received a NULL result pointer")
		}
		if releaseErr := releaseNativeAutomationInterface(received); releaseErr != nil {
			t.Errorf("COM stream release: %v", releaseErr)
		}
		return 0x80004005
	}
	lease := &NativeAutomationMarshaledInterface{
		stream: stream,
		iid: NativeAutomationInterfaceID(nativeCOMIIDDispatch),
	}
	if _, err := target.UnmarshalDispatchReference(lease); err == nil { t.Fatal("expected unmarshal HRESULT failure") }
	if !lease.Consumed() { t.Fatal("failed unmarshal must still consume lease") }
	if released != 1 { t.Fatalf("CoGet stream Release count=%d want=1", released) }
	if _, err := target.UnmarshalDispatchReference(lease); !errors.Is(err, ErrNativeAutomationMarshaledInterfaceConsumed) {
		t.Fatalf("second unmarshal error=%v want consumed", err)
	}
}

func TestNativeAutomationMarshaledInterfaceRetainsFailedUnexpectedOutputRelease(t *testing.T) {
	target, err := NewNativeAutomationMTA()
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()

	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()
	result, keepResult := newMarshaledTestCOMPointer()
	defer keepResult()

	oldUnmarshal, oldRelease := nativeCOMUnmarshalCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMUnmarshalCall = oldUnmarshal
		nativeCOMReleaseCall = oldRelease
	}()

	streamReleases := 0
	resultReleases := 0
	panicCause := errors.New("injected unexpected output Release panic")
	nativeCOMUnmarshalCall = func(received, iid, resultOut uintptr) uintptr {
		if received != stream {
			t.Errorf("unmarshal stream=%#x want=%#x", received, stream)
		}
		streamReleases++
		*(*uintptr)(unsafe.Pointer(resultOut)) = result
		return 0x80004005
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer == stream {
			t.Errorf("unexpected second stream Release")
			return
		}
		if pointer != result {
			t.Errorf("Release pointer=%#x want result=%#x", pointer, result)
			return
		}
		resultReleases++
		if resultReleases == 1 {
			panic(panicCause)
		}
	}

	lease := &NativeAutomationMarshaledInterface{stream: stream}
	_, err = target.UnmarshalInterfaceReference(lease)
	if !errors.Is(err, panicCause) {
		t.Fatalf("unmarshal error=%v want retained output Release panic", err)
	}
	var cleanupErr *NativeAutomationReferenceCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("unmarshal error type=%T want *NativeAutomationReferenceCleanupError", err)
	}
	if cleanupErr.Cleanup == nil {
		t.Fatal("failed unexpected output Release did not retain cleanup scope")
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 1 || status.CleanupComplete {
		t.Fatalf("pending output cleanup status=%#v want one owned incomplete resource", status)
	}
	if streamReleases != 1 || resultReleases != 1 {
		t.Fatalf("initial releases: stream=%d result=%d want 1/1", streamReleases, resultReleases)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("retry unexpected output Release: %v", err)
	}
	if resultReleases != 2 {
		t.Fatalf("result Release attempts=%d want=2", resultReleases)
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 0 || !status.CleanupComplete {
		t.Fatalf("completed output cleanup status=%#v want zero owned complete scope", status)
	}
	if !lease.Consumed() {
		t.Fatal("failed unmarshal must leave one-shot stream consumed")
	}
}


func TestNativeAutomationMarshaledInterfaceCloseIsIdempotent(t *testing.T) {
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()
	originalRelease := nativeCOMReleaseCall
	originalReleaseMarshalData := nativeCOMReleaseMarshalDataCall
	defer func() { nativeCOMReleaseCall = originalRelease; nativeCOMReleaseMarshalDataCall = originalReleaseMarshalData }()
	releases := 0
	nativeCOMReleaseCall = func(function, pointer uintptr) { if pointer == stream { releases++ } }
	releaseMarshalDataCalls := 0
	nativeCOMReleaseMarshalDataCall = func(pointer uintptr) uintptr { if pointer != stream { t.Errorf("CoReleaseMarshalData stream=%#x want=%#x", pointer, stream) }; releaseMarshalDataCalls++; return 0 }
	lease := &NativeAutomationMarshaledInterface{stream: stream}
	if err := lease.Close(); err != nil { t.Fatal(err) }
	if err := lease.Close(); err != nil { t.Fatal(err) }
	if releases != 1 { t.Fatalf("stream Release count=%d want=1", releases) }
	if releaseMarshalDataCalls != 1 { t.Fatalf("CoReleaseMarshalData count=%d want=1", releaseMarshalDataCalls) }
}

func TestNativeAutomationMarshaledInterfacePreservesCustomIID(t *testing.T) {
	source, err := NewNativeAutomationMTA()
	if err != nil { t.Fatal(err) }
	defer source.Close()
	target, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer target.Close()
	input, keepInput := newMarshaledTestCOMPointer()
	defer keepInput()
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()
	output, keepOutput := newMarshaledTestCOMPointer()
	defer keepOutput()
	iid := NativeAutomationInterfaceID{Data1: 0x12345678, Data2: 0x1111, Data3: 0x2222, Data4: [8]byte{1,2,3,4,5,6,7,8}}
	originalAddRef, originalRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	originalMarshal, originalUnmarshal := nativeCOMMarshalCall, nativeCOMUnmarshalCall
	defer func() {
		nativeCOMAddRefCall, nativeCOMReleaseCall = originalAddRef, originalRelease
		nativeCOMMarshalCall, nativeCOMUnmarshalCall = originalMarshal, originalUnmarshal
	}()
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr { return 2 }
	nativeCOMReleaseCall = func(function, pointer uintptr) {}
	nativeCOMMarshalCall = func(iidPointer, pointer, streamOut uintptr) uintptr {
		got := *(*NativeAutomationInterfaceID)(unsafe.Pointer(iidPointer))
		if got != iid { t.Errorf("marshal IID=%+v want=%+v", got, iid) }
		if pointer != input { t.Errorf("marshal pointer=%#x want=%#x", pointer, input) }
		*(*uintptr)(unsafe.Pointer(streamOut)) = stream
		return 0
	}
	nativeCOMUnmarshalCall = func(receivedStream, iidPointer, resultOut uintptr) uintptr {
		got := *(*NativeAutomationInterfaceID)(unsafe.Pointer(iidPointer))
		if got != iid { t.Errorf("unmarshal IID=%+v want=%+v", got, iid) }
		if releaseErr := releaseNativeAutomationInterface(receivedStream); releaseErr != nil { t.Errorf("stream Release: %v", releaseErr) }
		*(*uintptr)(unsafe.Pointer(resultOut)) = output
		return 0
	}
	inputRef := &NativeAutomationInterfaceReference{pointer: input, iid: iid}
	lease, err := source.MarshalInterfaceReference(inputRef)
	if err != nil { t.Fatal(err) }
	if lease.IID() != iid { t.Fatalf("lease IID=%+v want=%+v", lease.IID(), iid) }
	result, err := target.UnmarshalInterfaceReference(lease)
	if err != nil { t.Fatal(err) }
	if result.IID() != iid || result.Pointer() != output { t.Fatalf("unmarshaled ref IID=%+v pointer=%#x", result.IID(), result.Pointer()) }
	if err := target.Do(func() error { return result.Close() }); err != nil { t.Fatal(err) }
	if err := source.Do(func() error { return inputRef.Close() }); err != nil { t.Fatal(err) }
}

func TestNativeAutomationDispatchUnmarshalRejectsCustomIIDWithoutConsuming(t *testing.T) {
	source, err := NewNativeAutomationMTA()
	if err != nil { t.Fatal(err) }
	defer source.Close()
	target, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer target.Close()
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()
	lease := &NativeAutomationMarshaledInterface{
		stream: stream,
		iid: NativeAutomationInterfaceID{Data1: 0x87654321},
	}
	if _, err := target.UnmarshalDispatchReference(lease); err == nil {
		t.Fatal("expected IID mismatch error")
	}
	if lease.Consumed() {
		t.Fatal("IID mismatch must not consume the marshaling lease")
	}
	originalRelease := nativeCOMReleaseCall
	originalReleaseMarshalData := nativeCOMReleaseMarshalDataCall
	defer func() { nativeCOMReleaseCall = originalRelease; nativeCOMReleaseMarshalDataCall = originalReleaseMarshalData }()
	releases := 0
	nativeCOMReleaseCall = func(function, pointer uintptr) { if pointer == stream { releases++ } }
	nativeCOMReleaseMarshalDataCall = func(pointer uintptr) uintptr { return 0 }
	if err := source.CloseMarshaledInterface(lease); err != nil { t.Fatal(err) }
	if releases != 1 { t.Fatalf("abandoned stream Release count=%d want=1", releases) }
}

func TestNativeAutomationMarshaledInterfaceCloseRetriesReleaseMarshalData(t *testing.T) {
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()
	originalRelease := nativeCOMReleaseCall
	originalReleaseMarshalData := nativeCOMReleaseMarshalDataCall
	defer func() { nativeCOMReleaseCall = originalRelease; nativeCOMReleaseMarshalDataCall = originalReleaseMarshalData }()
	releaseCalls, marshalCalls := 0, 0
	nativeCOMReleaseCall = func(function, pointer uintptr) { if pointer == stream { releaseCalls++ } }
	nativeCOMReleaseMarshalDataCall = func(pointer uintptr) uintptr {
		marshalCalls++
		if marshalCalls == 1 { return 0x80004005 }
		return 0
	}
	lease := &NativeAutomationMarshaledInterface{stream: stream}
	if err := lease.Close(); err == nil { t.Fatal("expected first CoReleaseMarshalData failure") }
	if lease.closed || lease.stream != stream { t.Fatal("failed marshal-data release must retain stream for retry") }
	if releaseCalls != 0 { t.Fatalf("IStream Release count=%d want=0", releaseCalls) }
	if err := lease.Close(); err != nil { t.Fatal(err) }
	if marshalCalls != 2 { t.Fatalf("CoReleaseMarshalData calls=%d want=2", marshalCalls) }
	if releaseCalls != 1 { t.Fatalf("IStream Release calls=%d want=1", releaseCalls) }
	if err := lease.Close(); err != nil { t.Fatal(err) }
	if marshalCalls != 2 || releaseCalls != 1 { t.Fatal("idempotent close repeated native cleanup") }
}

func TestNativeAutomationMarshaledInterfaceCloseDoesNotRepeatMarshalDataRelease(t *testing.T) {
	stream, keepStream := newMarshaledTestCOMPointer()
	defer keepStream()
	originalRelease := nativeCOMReleaseCall
	originalReleaseMarshalData := nativeCOMReleaseMarshalDataCall
	defer func() { nativeCOMReleaseCall = originalRelease; nativeCOMReleaseMarshalDataCall = originalReleaseMarshalData }()
	releaseCalls, marshalCalls := 0, 0
	nativeCOMReleaseMarshalDataCall = func(pointer uintptr) uintptr { marshalCalls++; return 0 }
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer == stream { releaseCalls++ }
	}
	// A panic is converted to a Release error by the shared COM release helper.
	nativeCOMReleaseCall = func(function, pointer uintptr) { if pointer == stream { releaseCalls++; panic("simulated Release failure") } }
	lease := &NativeAutomationMarshaledInterface{stream: stream}
	if err := lease.Close(); err == nil { t.Fatal("expected stream Release failure") }
	if !lease.marshalDataReleased || lease.closed { t.Fatal("successful CoReleaseMarshalData must be remembered while stream remains retryable") }
	nativeCOMReleaseCall = func(function, pointer uintptr) { if pointer == stream { releaseCalls++ } }
	if err := lease.Close(); err != nil { t.Fatal(err) }
	if marshalCalls != 1 { t.Fatalf("CoReleaseMarshalData calls=%d want=1", marshalCalls) }
	if releaseCalls != 2 { t.Fatalf("IStream Release attempts=%d want=2", releaseCalls) }
}
