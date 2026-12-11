//go:build windows && amd64

package runtime

import (
	"errors"
	"fmt"
	"testing"
)

func TestDispatchNativeAutomationEventOnApartmentMarshalsCallerThread(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start STA: %v", err)
	}
	defer apartment.Close()

	member := NativeAutomationEventMember{
		Name: "Changed",
		DISPID: 17,
		Parameters: []NativeAutomationEventParameter{{Name: "Value", DISPID: 0, Direction: "in"}},
	}
	call := NativeAutomationEventCall{DISPID: 17, Arguments: []NativeAutomationEventArgument{{Value: Long(42)}}}
	callbackThread := make(chan bool, 1)
	callbackValue := make(chan int64, 1)
	result := make(chan error, 1)

	go func() {
		result <- dispatchNativeAutomationEventOnApartment(apartment, member, call, func(arguments []AutomationEventArgument) error {
			callbackThread <- apartment.currentThread()
			if len(arguments) != 1 {
				return fmt.Errorf("callback argument count = %d, want 1", len(arguments))
			}
			value, valueErr := arguments[0].Value.Int64()
			if valueErr != nil {
				return valueErr
			}
			callbackValue <- value
			return nil
		})
	}()
	if err := <-result; err != nil {
		t.Fatalf("dispatch event: %v", err)
	}
	if !<-callbackThread {
		t.Fatal("event handler did not execute on the source STA thread")
	}
	if got := <-callbackValue; got != 42 {
		t.Fatalf("event argument value = %d, want 42", got)
	}
}

func TestDispatchNativeAutomationEventOnApartmentRunsInlineWhenReentrant(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start STA: %v", err)
	}
	defer apartment.Close()

	member := NativeAutomationEventMember{Name: "Changed", DISPID: 18}
	call := NativeAutomationEventCall{DISPID: 18}
	var invoked bool
	err = apartment.Do(func() error {
		return dispatchNativeAutomationEventOnApartment(apartment, member, call, func([]AutomationEventArgument) error {
			invoked = apartment.currentThread()
			return nil
		})
	})
	if err != nil {
		t.Fatalf("reentrant event dispatch: %v", err)
	}
	if !invoked {
		t.Fatal("reentrant event handler did not execute inline on the STA")
	}
}

func TestDispatchNativeAutomationEventOnApartmentRejectsClosedSTA(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start STA: %v", err)
	}
	if err := apartment.Close(); err != nil {
		t.Fatalf("close STA: %v", err)
	}
	err = dispatchNativeAutomationEventOnApartment(apartment, NativeAutomationEventMember{Name: "Changed", DISPID: 19}, NativeAutomationEventCall{DISPID: 19}, func([]AutomationEventArgument) error {
		t.Fatal("handler must not run after STA shutdown")
		return nil
	})
	if !errors.Is(err, ErrNativeAutomationApartmentClosed) {
		t.Fatalf("dispatch error = %v, want closed apartment error", err)
	}
}
