package runtime

import (
	"fmt"
	"sync"
)

// AutomationOwnedValue is a synchronized owner for one AutomationValue tree.
// It makes the ownership boundary explicit without changing Variant's
// language-level object identity or the shallow-copy semantics of Variant.Clone.
type AutomationOwnedValue struct {
	mu sync.Mutex
	value AutomationValue
	closed bool
}

// AdoptAutomationOwnedValue takes responsibility for the owned references
// already present in value. The caller must not independently close or mutate
// those wrappers after a successful adoption.
func AdoptAutomationOwnedValue(value AutomationValue) (*AutomationOwnedValue, error) {
	if err := value.Validate(); err != nil {
		return nil, fmt.Errorf("adopt Automation value: %w", err)
	}
	return &AutomationOwnedValue{value: value}, nil
}

// NewAutomationOwnedValue creates an independent owner by cloning every
// explicitly owned COM object reference in value.
func NewAutomationOwnedValue(value AutomationValue) (*AutomationOwnedValue, error) {
	clone, err := CloneOwnedAutomationValue(value)
	if err != nil {
		return nil, fmt.Errorf("clone Automation value for ownership: %w", err)
	}
	return AdoptAutomationOwnedValue(clone)
}

// Snapshot returns a separately owned copy. The returned value must be
// closed with CloseOwnedAutomationValue or adopted by another owner.
func (owned *AutomationOwnedValue) Snapshot() (AutomationValue, error) {
	if owned == nil {
		return AutomationValue{}, fmt.Errorf("Automation owned value is nil")
	}
	owned.mu.Lock()
	defer owned.mu.Unlock()
	if owned.closed {
		return AutomationValue{}, fmt.Errorf("Automation owned value is closed")
	}
	return CloneOwnedAutomationValue(owned.value)
}

// Replace transfers ownership of replacement into this owner and returns
// the previous value to the caller. The caller becomes responsible for closing
// the returned value; no COM Release is performed inside the transfer.
func (owned *AutomationOwnedValue) Replace(replacement AutomationValue) (AutomationValue, error) {
	if owned == nil {
		return AutomationValue{}, fmt.Errorf("Automation owned value is nil")
	}
	if err := replacement.Validate(); err != nil {
		return AutomationValue{}, fmt.Errorf("replace Automation owned value: %w", err)
	}
	owned.mu.Lock()
	defer owned.mu.Unlock()
	if owned.closed {
		return AutomationValue{}, fmt.Errorf("Automation owned value is closed")
	}
	previous := owned.value
	owned.value = replacement
	return previous, nil
}

// Take transfers the currently owned value to the caller without cloning.
// The owner becomes closed and will no longer release the transferred value.
func (owned *AutomationOwnedValue) Take() (AutomationValue, error) {
	if owned == nil {
		return AutomationValue{}, fmt.Errorf("Automation owned value is nil")
	}
	owned.mu.Lock()
	defer owned.mu.Unlock()
	if owned.closed {
		return AutomationValue{}, fmt.Errorf("Automation owned value is closed")
	}
	value := owned.value
	owned.value = AutomationValue{}
	owned.closed = true
	return value, nil
}

// Close releases the value's owned references. If a release fails, the value
// remains attached so a subsequent Close can retry the outstanding cleanup.
func (owned *AutomationOwnedValue) Close() error {
	if owned == nil {
		return nil
	}
	owned.mu.Lock()
	defer owned.mu.Unlock()
	if owned.closed {
		return nil
	}
	if err := CloseOwnedAutomationValue(owned.value); err != nil {
		return err
	}
	owned.value = AutomationValue{}
	owned.closed = true
	return nil
}
