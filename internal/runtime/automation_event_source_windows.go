//go:build windows && amd64

package runtime

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// NativeAutomationEventSource adapts a COM connection point to the
// interpreter's AutomationEventSource contract. The source dispatch reference
// and STA must remain alive for the lifetime of every subscription.
type NativeAutomationEventSourceCleanupError struct {
	Cause error
	Apartment *NativeAutomationSTA
	Subscription *NativeAutomationEventSubscription
	Point *NativeAutomationConnectionPoint
	Sink *NativeAutomationEventSink

	retryMu sync.Mutex
}

func (err *NativeAutomationEventSourceCleanupError) Error() string {
	if err == nil { return "<nil>" }
	return fmt.Sprintf("%v (COM event source cleanup remains pending)", err.Cause)
}
func (err *NativeAutomationEventSourceCleanupError) Unwrap() error { if err == nil { return nil }; return err.Cause }
func (err *NativeAutomationEventSourceCleanupError) RetryCleanup() error {
	if err == nil {
		return nil
	}

	// Cleanup errors can be handed to multiple shutdown paths (for example,
	// subscription rollback and Context.Close). Serialize retries because the
	// method mutates the retained COM owners as each teardown stage succeeds.
	err.retryMu.Lock()
	defer err.retryMu.Unlock()

	if err.Apartment == nil {
		if err.Subscription == nil && err.Point == nil && err.Sink == nil {
			return nil
		}
		return errors.New("COM event source cleanup retains owners but has no STA apartment")
	}
	apartment := err.Apartment
	return apartment.Do(func() error {
		if err.Subscription != nil {
			if cause := err.Subscription.Unadvise(); cause != nil {
				return cause
			}
		}
		if cause := retryNativeAutomationEventByRefCleanupOnSTA(apartment); cause != nil {
			return cause
		}
		if err.Point != nil {
			if cause := err.Point.Close(); cause != nil {
				return cause
			}
		}
		if err.Sink != nil {
			if cause := err.Sink.Close(); cause != nil {
				return cause
			}
		}
		err.Subscription, err.Point, err.Sink, err.Apartment = nil, nil, nil, nil
		return nil
	})
}

type NativeAutomationEventSource struct {
	apartment *NativeAutomationSTA
	source *NativeAutomationDispatchReference
	outgoingIID NativeAutomationInterfaceID
	members map[string]NativeAutomationEventMember
}

// NewNativeAutomationEventSource creates a metadata-aware event source for a
// COM object and one outgoing dispinterface. The caller retains ownership of
// source and apartment; Close subscriptions before closing either.
func NewNativeAutomationEventSource(apartment *NativeAutomationSTA, source *NativeAutomationDispatchReference, outgoingIID NativeAutomationInterfaceID, members []NativeAutomationEventMember) (*NativeAutomationEventSource, error) {
	if apartment == nil { return nil, errors.New("nil COM source STA") }
	if source == nil { return nil, errors.New("nil COM source IDispatch reference") }
	if outgoingIID == (NativeAutomationInterfaceID{}) { return nil, errors.New("outgoing event IID must be non-zero") }
	if len(members) == 0 { return nil, errors.New("outgoing dispinterface has no event members") }
	byName := make(map[string]NativeAutomationEventMember, len(members))
	byID := make(map[int32]NativeAutomationEventMember, len(members))
	for _, member := range members {
		key := strings.ToLower(strings.TrimSpace(member.Name))
		if key == "" { return nil, errors.New("event member name cannot be empty") }
		if _, exists := byName[key]; exists { return nil, fmt.Errorf("duplicate outgoing event name %q", member.Name) }
		if _, exists := byID[member.DISPID]; exists { return nil, fmt.Errorf("duplicate outgoing event DISPID %d", member.DISPID) }
		member.Name = strings.TrimSpace(member.Name)
		member.Parameters = append([]NativeAutomationEventParameter(nil), member.Parameters...)
		parameterNames := make(map[string]struct{}, len(member.Parameters))
		parameterIDs := make(map[int32]struct{}, len(member.Parameters))
		for i := range member.Parameters {
			parameter := &member.Parameters[i]
			parameter.Name = strings.TrimSpace(parameter.Name)
			if parameter.Name == "" { return nil, fmt.Errorf("event %q has an empty parameter name", member.Name) }
			nameKey := strings.ToLower(parameter.Name)
			if _, exists := parameterNames[nameKey]; exists { return nil, fmt.Errorf("event %q has duplicate parameter name %q", member.Name, parameter.Name) }
			if _, exists := parameterIDs[parameter.DISPID]; exists { return nil, fmt.Errorf("event %q has duplicate parameter DISPID %d", member.Name, parameter.DISPID) }
			parameterNames[nameKey] = struct{}{}
			parameterIDs[parameter.DISPID] = struct{}{}
			parameter.Default = parameter.Default.Clone()
		}
		byName[key] = member
		byID[member.DISPID] = member
	}
	return &NativeAutomationEventSource{apartment: apartment, source: source, outgoingIID: outgoingIID, members: byName}, nil
}

// nativeAutomationAdviseCleanupSubscription extracts the retained cookie
// from a failed Advise error, including when lease-release errors are joined
// around the typed NativeAutomationAdviseError.
func nativeAutomationAdviseCleanupSubscription(err error) *NativeAutomationEventSubscription {
	var adviseErr *NativeAutomationAdviseError
	if !errors.As(err, &adviseErr) || adviseErr == nil {
		return nil
	}
	return adviseErr.Subscription
}

// SubscribeAutomationEvent attaches a synchronous event callback. The
// returned unsubscribe closure is idempotent and retryable. Since the shared
// AutomationEventSource contract uses func() rather than func() error, a
// native cleanup failure is surfaced as a panic; GoVBA's WithEvents cleanup
// boundary captures it and retains the closure for a later retry.
func (source *NativeAutomationEventSource) SubscribeAutomationEvent(eventName string, handler func([]AutomationEventArgument) error) (func(), error) {
	if source == nil || source.apartment == nil || source.source == nil { return nil, errors.New("COM event source is not initialized") }
	if handler == nil { return nil, errors.New("nil Automation event handler") }
	member, ok := source.members[strings.ToLower(strings.TrimSpace(eventName))]
	if !ok { return nil, fmt.Errorf("unknown outgoing event %q", eventName) }

	// STA helpers own their own Do calls. Do not wrap them in another Do:
	// the STA queue is synchronous and nested Do would wait on itself.
	point, err := source.apartment.FindConnectionPoint(source.source, source.outgoingIID)
	if err != nil { return nil, err }
	sink, err := NewNativeAutomationEventSinkWithMetadata(source.outgoingIID, func(call NativeAutomationEventCall) error {
		// IDispatch::Invoke may arrive on a COM caller thread other than the
		// source object's owning STA. Marshal synchronously to that STA before
		// entering the interpreter. The Invoke stack remains blocked, so native
		// VT_BYREF pointers and their resource scopes stay valid until write-back
		// and callback cleanup have completed.
		return dispatchNativeAutomationEventOnApartment(source.apartment, member, call, handler)
	}, []NativeAutomationEventMember{member})
	if err != nil {
		if closeErr := rollbackNativeAutomationEventSubscription(source.apartment, nil, point, nil); closeErr != nil {
			return nil, &NativeAutomationEventSourceCleanupError{Cause: errors.Join(err, closeErr), Apartment: source.apartment, Point: point}
		}
		return nil, err
	}
	if err := sink.setApartment(source.apartment); err != nil {
		cleanupErr := rollbackNativeAutomationEventSubscription(source.apartment, nil, point, sink)
		if cleanupErr != nil {
			return nil, &NativeAutomationEventSourceCleanupError{Cause: errors.Join(err, cleanupErr), Apartment: source.apartment, Point: point, Sink: sink}
		}
		return nil, err
	}
	subscription, err := source.apartment.AdviseEventSink(point, sink)
	if err != nil {
		// Advise can fail after COM has nevertheless returned a live cookie.
		// AdviseEventSink preserves that cookie in NativeAutomationAdviseError
		// rather than returning a live subscription alongside the error. Recover
		// it here so the setup rollback cannot release the connection point or
		// sink while the failed-Advise registration is still active.
		if subscription == nil {
			subscription = nativeAutomationAdviseCleanupSubscription(err)
		}
		cleanupErr := rollbackNativeAutomationEventSubscription(source.apartment, subscription, point, sink)
		if cleanupErr != nil {
			return nil, &NativeAutomationEventSourceCleanupError{Cause: errors.Join(err, cleanupErr), Apartment: source.apartment, Subscription: subscription, Point: point, Sink: sink}
		}
		return nil, err
	}

	return newNativeAutomationEventUnsubscribe(func() error {
		return closeNativeAutomationEventSubscription(source.apartment, subscription, point, sink, member.Name)
	}), nil
}

 
// rollbackNativeAutomationEventSubscription unwinds a partially constructed
// subscription as one accepted STA task. This prevents STA.Close from landing
// between Unadvise, connection-point release, and sink release during setup
// failure, just as it must not split the normal unsubscribe transaction.
func rollbackNativeAutomationEventSubscription(
	apartment *NativeAutomationSTA,
	subscription *NativeAutomationEventSubscription,
	point *NativeAutomationConnectionPoint,
	sink *NativeAutomationEventSink,
) error {
	if apartment == nil {
		return errors.New("nil COM event source STA")
	}
	return apartment.Do(func() error {
		if subscription != nil {
			if err := apartment.UnadviseEventSubscription(subscription); err != nil {
				return fmt.Errorf("rollback COM event subscription: %w", err)
			}
			if err := RetryNativeAutomationEventByRefCleanup(apartment); err != nil {
				return fmt.Errorf("rollback COM event ByRef cleanup: %w", err)
			}
		}
		if point != nil {
			if err := apartment.CloseConnectionPoint(point); err != nil {
				return fmt.Errorf("rollback COM event connection point: %w", err)
			}
		}
		if sink != nil {
			if err := sink.Close(); err != nil {
				return fmt.Errorf("rollback COM event sink: %w", err)
			}
		}
		return nil
	})
}

// newNativeAutomationEventUnsubscribe coordinates idempotent teardown without
// holding its state mutex while COM cleanup synchronously enters the owning
// STA. Holding that mutex across STA.Do can deadlock when an in-flight event
// callback re-enters the same unsubscribe closure on the STA thread.
func newNativeAutomationEventUnsubscribe(cleanup func() error) func() {
	var mu sync.Mutex
	closed := false
	closing := false
	return func() {
		mu.Lock()
		if closed {
			mu.Unlock()
			return
		}
		if closing {
			mu.Unlock()
			panic("COM event unsubscribe already in progress")
		}
		closing = true
		mu.Unlock()

		finished := false
		defer func() {
			// Also restore retryability if a cleanup implementation panics.
			if !finished {
				mu.Lock()
				closing = false
				mu.Unlock()
			}
		}()

		var err error
		if cleanup == nil {
			err = errors.New("nil COM event unsubscribe cleanup")
		} else {
			err = cleanup()
		}

		mu.Lock()
		closing = false
		if err == nil {
			closed = true
		}
		mu.Unlock()
		finished = true
		if err != nil {
			panic(err)
		}
	}
}

func dispatchNativeAutomationEvent(member NativeAutomationEventMember, call NativeAutomationEventCall, handler func([]AutomationEventArgument) error) (returnErr error) {
	if call.DISPID != member.DISPID { return nil }
	arguments, err := member.Arguments(call)
	if err != nil { return err }

	// AutomationArguments creates owned clones for by-value object arguments
	// because the native VARIANTARG storage expires when Invoke returns. Those
	// clones only need to live through this synchronous callback; the receiving
	// interpreter may acquire its own environment-owned references. ByRef
	// values remain borrowed from the caller and must never be released here.
	defer func() {
		var cleanupErr error
		for i := len(arguments)-1; i >= 0; i-- {
			if arguments[i].ByReference {
				continue
			}
			cleanupErr = errors.Join(cleanupErr, CloseAutomationVariantObjects(arguments[i].Value))
		}
		returnErr = errors.Join(returnErr, cleanupErr)
	}()
	return handler(arguments)
}


// dispatchNativeAutomationEventOnApartment keeps all interpreter-facing event
// work on the source object's owning STA. Do is inline when Invoke is already
// running on that STA and synchronously marshals calls arriving on other
// threads. This is intentionally synchronous: VT_BYREF storage is owned by
// the caller and is valid only until the native Invoke callback returns.
func dispatchNativeAutomationEventOnApartment(
	apartment *NativeAutomationSTA,
	member NativeAutomationEventMember,
	call NativeAutomationEventCall,
	handler func([]AutomationEventArgument) error,
) error {
	if apartment == nil {
		return errors.New("nil COM event source STA")
	}
	if handler == nil {
		return errors.New("nil Automation event handler")
	}
	return apartment.Do(func() error {
		return dispatchNativeAutomationEvent(member, call, handler)
	})
}


// closeNativeAutomationEventSubscription tears down one native event
// subscription in ownership order. It deliberately leaves the connection point
// and sink alive when ByRef cleanup fails, so the returned unsubscribe closure
// can be retried without losing the apartment or COM resource owners.
func closeNativeAutomationEventSubscription(
	apartment *NativeAutomationSTA,
	subscription *NativeAutomationEventSubscription,
	point *NativeAutomationConnectionPoint,
	sink *NativeAutomationEventSink,
	eventName string,
) error {
	if apartment == nil { return errors.New("nil COM event source STA") }

	// Treat teardown as one STA transaction. If each stage used a separate
	// Do call, Close could stop the apartment after Unadvise but before the
	// ByRef retry, connection-point release, or sink release. Once this task
	// is accepted, the STA worker drains the entire teardown before exiting.
	return apartment.Do(func() error {
		if err := apartment.UnadviseEventSubscription(subscription); err != nil {
			return fmt.Errorf("unsubscribe COM event %s: %w", eventName, err)
		}
		if err := RetryNativeAutomationEventByRefCleanup(apartment); err != nil {
			return fmt.Errorf("retry COM event ByRef cleanup %s: %w", eventName, err)
		}
		if err := apartment.CloseConnectionPoint(point); err != nil {
			return fmt.Errorf("close COM event connection point %s: %w", eventName, err)
		}
		if err := sink.Close(); err != nil {
			return fmt.Errorf("close COM event sink %s: %w", eventName, err)
		}
		return nil
	})
}
