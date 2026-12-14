package interpreter

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// HostArgumentLeaseAcquireError reports a failed acquisition and any
// failures while releasing leases acquired earlier in the same attempt.
// Both causes remain discoverable through errors.Is / errors.As.
type HostArgumentLeaseAcquireError struct {
	Key          string
	Cause        error
	CleanupError error
}

func (e *HostArgumentLeaseAcquireError) Error() string {
	if e == nil {
		return "<nil>"
	}
	message := fmt.Sprintf("acquire Host ByRef lease %q: %s", e.Key, safeHostErrorMessage(e.Cause))
	if e.CleanupError != nil {
		message += fmt.Sprintf("; cleanup previously acquired leases: %s", safeHostErrorMessage(e.CleanupError))
	}
	return message
}

func (e *HostArgumentLeaseAcquireError) Unwrap() []error {
	if e == nil {
		return nil
	}
	causes := make([]error, 0, 2)
	if e.Cause != nil {
		causes = append(causes, e.Cause)
	}
	if e.CleanupError != nil {
		causes = append(causes, e.CleanupError)
	}
	return causes
}

type hostArgumentLeaseRequest struct {
	key       string
	reference runtime.ArgumentReference
}

// acquireHostArgumentLeases acquires each unique Host location at most once.
// The first wrapper for an identity remains the staging and write-back proxy.
// Lease capability is negotiated independently: the first lease-capable
// wrapper among aliases protects that same logical Host location.
// HostArgumentLeaseAcquirePanicError preserves a panic raised by an Adapter
// while acquiring a lease, together with failures while releasing leases that
// had already been acquired. Callers recovering the panic can inspect Value
// and use errors.Is / errors.As on the cleanup failure.
type HostArgumentLeaseAcquirePanicError struct {
	Key          string
	Value        any
	CleanupError error
	// Cleanup retains the exact retry handle for leases whose release failed
	// while unwinding the acquisition panic. The invocation boundary must
	// transfer it to EvaluationContext before re-propagating the panic.
	Cleanup func() error
}

func (e *HostArgumentLeaseAcquirePanicError) Error() string {
	if e == nil {
		return "<nil>"
	}
	message := fmt.Sprintf("Host ByRef lease acquisition panicked for %q: %s", e.Key, safeHostPanicMessage(e.Value))
	if e.CleanupError != nil {
		message += fmt.Sprintf("; cleanup previously acquired leases: %s", safeHostErrorMessage(e.CleanupError))
	}
	return message
}

func (e *HostArgumentLeaseAcquirePanicError) Unwrap() []error {
	if e == nil {
		return nil
	}
	causes := make([]error, 0, 2)
	if cause, ok := e.Value.(error); ok && cause != nil {
		causes = append(causes, cause)
	}
	if e.CleanupError != nil {
		causes = append(causes, e.CleanupError)
	}
	return causes
}

func acquireHostArgumentLeases(requests []hostArgumentLeaseRequest) (releaseResult func() error, resultErr error) {
	// A location may be represented by several interchangeable wrappers.
	// Keep the first lease-capable wrapper, not merely the first wrapper: the
	// first staging proxy may implement legacy ArgumentReference only while a
	// later alias supplies the optional lease capability for the same identity.
	byKey := make(map[string]runtime.ArgumentReferenceLease, len(requests))
	for _, request := range requests {
		if request.reference == nil {
			continue
		}
		leased, ok := request.reference.(runtime.ArgumentReferenceLease)
		if !ok || leased == nil {
			continue
		}
		leaseValue := reflect.ValueOf(leased)
		switch leaseValue.Kind() {
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
			if leaseValue.IsNil() {
				return nil, &HostArgumentLeaseAcquireError{
					Key: request.key, Cause: errors.New("nil Host ByRef lease provider"),
				}
			}
		}
		if _, exists := byKey[request.key]; !exists {
			byKey[request.key] = leased
		}
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	type acquiredLease struct {
		key     string
		release func() error
	}
	acquired := make([]acquiredLease, 0, len(keys))
	acquiringKey := ""
	// A failed release remains an owned obligation. Successful releases are
	// detached immediately; subsequent calls retry only the failed suffix.
// Keep the retained slice in acquisition order so every retry remains LIFO.
// The callback itself is not invoked while holding releaseMu: Host adapters
// may re-enter cleanup. A concurrent/re-entrant caller observes an explicit
// in-progress error instead of racing the ownership queue or double-releasing.
	var releaseMu sync.Mutex
	releasing := false
	releaseAll := func() error {
		releaseMu.Lock()
		if releasing {
			releaseMu.Unlock()
			return errors.New("Host ByRef lease release is already in progress")
		}
		releasing = true
		pending := append([]acquiredLease(nil), acquired...)
		releaseMu.Unlock()

		failed := make([]acquiredLease, 0, len(pending))
		var releaseErrors []error
		for i := len(pending) - 1; i >= 0; i-- {
			if err := callHostLeaseRelease(pending[i].release); err != nil {
				releaseErrors = append(releaseErrors, fmt.Errorf("release Host ByRef lease %q: %w", pending[i].key, err))
				failed = append(failed, pending[i])
			}
		}
		for left, right := 0, len(failed)-1; left < right; left, right = left+1, right-1 {
			failed[left], failed[right] = failed[right], failed[left]
		}

		releaseMu.Lock()
		acquired = failed
		releasing = false
		releaseMu.Unlock()
		return errors.Join(releaseErrors...)
	}
	// A buggy adapter may panic while acquiring a later location. Do not leak
	// leases already acquired for earlier locations. Use an independent
	// completion flag because recover() may return nil for panic(nil).
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			cleanupErr := releaseAll()
			var retryCleanup func() error
			if cleanupErr != nil {
				retryCleanup = releaseAll
			}
			panic(&HostArgumentLeaseAcquirePanicError{
				Key: acquiringKey, Value: recovered,
				CleanupError: cleanupErr, Cleanup: retryCleanup,
			})
		}
	}()

	for _, key := range keys {
		acquiringKey = key
		leased := byKey[key]
		release, err := leased.AcquireArgumentLease()
		if err != nil {
			// A partially acquired lease is the newest obligation, so append it
			// before the common LIFO release path. Preserve its retry closure if
			// that first release attempt also fails.
			if release != nil {
				acquired = append(acquired, acquiredLease{key: key, release: release})
			}
			cleanupErr := releaseAll()
			var retryCleanup func() error
			if cleanupErr != nil {
				retryCleanup = releaseAll
			}
			completed = true
			return retryCleanup, &HostArgumentLeaseAcquireError{Key: key, Cause: err, CleanupError: cleanupErr}
		}
		if release == nil {
			cleanupErr := releaseAll()
			var retryCleanup func() error
			if cleanupErr != nil {
				retryCleanup = releaseAll
			}
			completed = true
			return retryCleanup, &HostArgumentLeaseAcquireError{
				Key: key, Cause: errors.New("nil release function"), CleanupError: cleanupErr,
			}
		}
		acquired = append(acquired, acquiredLease{key: key, release: release})
	}
	completed = true
	return releaseAll, nil
}

// hostLeaseCallbackError snapshots callback diagnostics while preserving
// errors.Is/errors.As traversal to the original Host error.
type hostLeaseCallbackError struct {
	message string
	cause   error
}

func (e *hostLeaseCallbackError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return e.message
}

func (e *hostLeaseCallbackError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func safeHostErrorMessage(err error) (message string) {
	if err == nil {
		return ""
	}
	completed := false
	defer func() {
		if !completed {
			_ = recover()
			message = "Host callback error formatter panicked"
		}
	}()
	message = err.Error()
	completed = true
	return message
}

func safeHostPanicMessage(value any) (message string) {
	completed := false
	defer func() {
		if !completed {
			_ = recover()
			message = "Host callback panic value formatter panicked"
		}
	}()
	message = fmt.Sprint(value)
	completed = true
	if isPanicFormattingPlaceholder(message) {
		return "Host callback panic value formatter panicked"
	}
	return message
}

func callHostLeaseRelease(release func() error) (err error) {
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			var cause error
			if value, ok := recovered.(error); ok {
				cause = value
			}
			err = &hostLeaseCallbackError{
				message: "Host lease release panicked: " + safeHostPanicMessage(recovered),
				cause: cause,
			}
		}
	}()
	err = release()
	completed = true
	if err != nil {
		return &hostLeaseCallbackError{
			message: "Host lease release failed: " + safeHostErrorMessage(err),
			cause: err,
		}
	}
	return nil
}

// acquireHostArgumentLeasesForContext centralizes cleanup ownership at the
// EvaluationContext boundary. Both Host Procedure and Class Member calls use
// this helper so acquisition errors and panics transfer retryable cleanup in
// exactly the same way.
func acquireHostArgumentLeasesForContext(
	ctx *EvaluationContext,
	requests []hostArgumentLeaseRequest,
) (release func() error, err error) {
	if ctx == nil {
		return nil, errors.New("acquire Host ByRef leases: nil EvaluationContext")
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			if panicErr, ok := recovered.(*HostArgumentLeaseAcquirePanicError); ok && panicErr.Cleanup != nil {
				ctx.retainPendingHostLeaseCleanup(panicErr.Cleanup)
			}
			panic(recovered)
		}
	}()
	release, err = acquireHostArgumentLeases(requests)
	if err != nil && release != nil {
		ctx.retainPendingHostLeaseCleanup(release)
	}
	return release, err
}
