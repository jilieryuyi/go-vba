package runtime

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// AutomationReference is the minimal storage contract retained by a VT_BYREF descriptor.
type AutomationReference interface {
	Identity() string
	Read() (AutomationValue, uint64, error)
	Write(AutomationValue) error
}

// AutomationReferenceCell is a stable, non-owning, platform-neutral storage
// cell for a COM VT_BYREF argument. Multiple parameter descriptors that refer
// to the same native location must share this cell (and therefore its identity).
// Its snapshots recursively copy AutomationValue containers and array bounds,
// but retain ordinary VT_UNKNOWN/VT_DISPATCH object payloads by identity. Those
// object references remain borrowed: this cell does not AddRef, clone, or Close
// them. Use AutomationOwnedReferenceCell when the cell must own native references.
// The native adapter remains responsible for synchronizing borrowed COM storage
// for the duration of Invoke.
type AutomationReferenceCell struct {
	mu       sync.RWMutex
	identity string
	value    AutomationValue
	version  uint64
	declaredType AutomationVARTYPE
	hasDeclaredType bool
}

// NewAutomationReferenceCell creates a non-owning structural snapshot of the
// initial value. Nested array containers and bounds are copied, while ordinary
// COM object payloads remain borrowed and retain their original identity. The
// initial value must be a non-ByRef Automation value.
func NewAutomationReferenceCell(identity string, initial AutomationValue) (*AutomationReferenceCell, error) {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return nil, fmt.Errorf("Automation reference cell: identity is required")
	}
	if initial.VARTYPE&AutomationVTByRef != 0 {
		return nil, fmt.Errorf("Automation reference cell: initial value must not be VT_BYREF")
	}
	if err := initial.Validate(); err != nil {
		return nil, fmt.Errorf("Automation reference cell: invalid initial value: %w", err)
	}
	return &AutomationReferenceCell{identity: identity, value: cloneAutomationValue(initial)}, nil
}

// Identity returns the stable identity used to group aliased parameter slots.
func (c *AutomationReferenceCell) Identity() string {
	if c == nil {
		return ""
	}
	return c.identity
}

// Read returns a structural snapshot and its monotonically increasing version.
// The caller owns the copied Go containers, but any ordinary COM object payload
// inside the snapshot is still borrowed and must not be released by the caller.
func (c *AutomationReferenceCell) Read() (AutomationValue, uint64, error) {
	if c == nil {
		return AutomationValue{}, 0, fmt.Errorf("Automation reference cell is nil")
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return cloneAutomationValue(c.value), c.version, nil
}

// Write atomically replaces the cell value. Multi-cell calls should use an
// AutomationReferenceTransaction so observers cannot see partial writeback.
func (c *AutomationReferenceCell) Write(value AutomationValue) error {
	if c == nil {
		return fmt.Errorf("Automation reference cell is nil")
	}
	if value.VARTYPE&AutomationVTByRef != 0 {
		return fmt.Errorf("Automation reference cell: cannot store a VT_BYREF descriptor")
	}
	if err := value.Validate(); err != nil {
		return fmt.Errorf("Automation reference cell: invalid value: %w", err)
	}
	automationReferenceCommitMu.Lock()
	defer automationReferenceCommitMu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hasDeclaredType && c.declaredType != AutomationVTVariant && value.VARTYPE != c.declaredType {
		return fmt.Errorf("Automation reference cell %q requires VARTYPE %#x, got %#x", c.identity, c.declaredType, value.VARTYPE)
	}
	c.value = cloneAutomationValue(value)
	c.version++
	return nil
}

// AutomationByRefValue creates a VT_BYREF descriptor that retains the cell,
// rather than copying its current value into the descriptor.
func validateAutomationByRefBaseType(baseType AutomationVARTYPE) error {
	if baseType&AutomationVTByRef != 0 || (baseType&AutomationVTArray != 0 && baseType != AutomationVTArray|AutomationVTVariant) {
		return fmt.Errorf("Automation ByRef value: unsupported base VARTYPE %#x", baseType)
	}
	return nil
}

func AutomationByRefValue(cell *AutomationReferenceCell, baseType AutomationVARTYPE) (AutomationValue, error) {
	if cell == nil {
		return AutomationValue{}, fmt.Errorf("Automation ByRef value: reference cell is nil")
	}
	if err := validateAutomationByRefBaseType(baseType); err != nil {
		return AutomationValue{}, err
	}
	cell.mu.Lock()
	defer cell.mu.Unlock()
	current := cell.value
	if baseType != AutomationVTVariant && current.VARTYPE != baseType {
		return AutomationValue{}, fmt.Errorf("Automation ByRef value: cell contains VARTYPE %#x, descriptor requires %#x", current.VARTYPE, baseType)
	}
	if cell.hasDeclaredType && cell.declaredType != baseType {
		return AutomationValue{}, fmt.Errorf("Automation ByRef value: cell %q already declared as VARTYPE %#x", cell.identity, cell.declaredType)
	}
	cell.declaredType = baseType
	cell.hasDeclaredType = true
	return AutomationValue{VARTYPE: baseType | AutomationVTByRef, Reference: cell}, nil
}

// AutomationByRefTransactionOutcome is the common business outcome exposed by
// ordinary and ownership-aware Automation ByRef transactions.
type AutomationByRefTransactionOutcome uint8

const (
	AutomationByRefTransactionUnknown AutomationByRefTransactionOutcome = iota
	AutomationByRefTransactionActive
	AutomationByRefTransactionCommitted
	AutomationByRefTransactionRolledBack
	AutomationByRefTransactionConflicted
)

func (outcome AutomationByRefTransactionOutcome) String() string {
	switch outcome {
	case AutomationByRefTransactionActive:
		return "active"
	case AutomationByRefTransactionCommitted:
		return "committed"
	case AutomationByRefTransactionRolledBack:
		return "rolled_back"
	case AutomationByRefTransactionConflicted:
		return "conflicted"
	default:
		return "unknown"
	}
}

// AutomationByRefTransactionStatus separates publication outcome from cleanup
// completion. Owned transactions may be committed while COM Release retries remain.
type AutomationByRefTransactionStatus struct {
	Outcome AutomationByRefTransactionOutcome
	CleanupComplete bool
}

// AutomationReferenceTransaction stages a set of aliased or independent
// reference-cell updates and publishes them at one atomic commit boundary.
type AutomationReferenceTransaction struct {
	mu        sync.Mutex
	snapshots map[*AutomationReferenceCell]automationReferenceSnapshot
	staged    map[*AutomationReferenceCell]AutomationValue
	closed    bool
	state     AutomationByRefTransactionOutcome
}

type automationReferenceSnapshot struct {
	value   AutomationValue
	version uint64
}

var automationReferenceCommitMu sync.Mutex

// BeginAutomationReferenceTransaction snapshots each distinct cell exactly
// once. Repeated pointers represent aliases and share one transaction slot.
// Distinct cells must not claim the same identity.
func BeginAutomationReferenceTransaction(cells ...*AutomationReferenceCell) (*AutomationReferenceTransaction, error) {
	tx := &AutomationReferenceTransaction{
		snapshots: make(map[*AutomationReferenceCell]automationReferenceSnapshot, len(cells)),
		staged:    make(map[*AutomationReferenceCell]AutomationValue),
		state:     AutomationByRefTransactionActive,
	}
	identities := make(map[string]*AutomationReferenceCell, len(cells))
	automationReferenceCommitMu.Lock()
	defer automationReferenceCommitMu.Unlock()
	for _, cell := range cells {
		if cell == nil {
			return nil, fmt.Errorf("Automation reference transaction: nil cell")
		}
		if prior, ok := identities[cell.identity]; ok && prior != cell {
			return nil, fmt.Errorf("Automation reference transaction: identity %q belongs to multiple cells", cell.identity)
		}
		identities[cell.identity] = cell
		if _, exists := tx.snapshots[cell]; exists {
			continue
		}
		value, version, err := cell.Read()
		if err != nil {
			return nil, err
		}
		tx.snapshots[cell] = automationReferenceSnapshot{value: value, version: version}
	}
	return tx, nil
}

// Read returns the transaction's staged value when present, otherwise its
// begin-time snapshot. It never silently refreshes a stale snapshot.
func (tx *AutomationReferenceTransaction) Read(cell *AutomationReferenceCell) (AutomationValue, error) {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.closed {
		return AutomationValue{}, fmt.Errorf("Automation reference transaction is closed")
	}
	if _, ok := tx.snapshots[cell]; !ok {
		return AutomationValue{}, fmt.Errorf("Automation reference cell is outside this transaction")
	}
	if value, ok := tx.staged[cell]; ok {
		return cloneAutomationValue(value), nil
	}
	return cloneAutomationValue(tx.snapshots[cell].value), nil
}

// Stage validates and records a replacement without mutating the cell.
func (tx *AutomationReferenceTransaction) Stage(cell *AutomationReferenceCell, value AutomationValue) error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.closed {
		return fmt.Errorf("Automation reference transaction is closed")
	}
	if _, ok := tx.snapshots[cell]; !ok {
		return fmt.Errorf("Automation reference cell is outside this transaction")
	}
	if value.VARTYPE&AutomationVTByRef != 0 {
		return fmt.Errorf("Automation reference transaction: cannot stage a VT_BYREF descriptor")
	}
	if err := value.Validate(); err != nil {
		return fmt.Errorf("Automation reference transaction: invalid staged value: %w", err)
	}
	cell.mu.RLock()
	declaredType, hasDeclaredType := cell.declaredType, cell.hasDeclaredType
	cell.mu.RUnlock()
	if hasDeclaredType && declaredType != AutomationVTVariant && value.VARTYPE != declaredType {
		return fmt.Errorf("Automation reference transaction: cell %q requires VARTYPE %#x, got %#x", cell.identity, declaredType, value.VARTYPE)
	}
	tx.staged[cell] = cloneAutomationValue(value)
	return nil
}

// StageBatch validates every member before replacing any staged value.
// This gives ordinary reference cells the same all-or-nothing batch staging
// semantics as owned Automation reference cells.
func (tx *AutomationReferenceTransaction) StageBatch(values map[*AutomationReferenceCell]AutomationValue) error {
	if tx == nil { return fmt.Errorf("Automation reference transaction is nil") }
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.closed { return fmt.Errorf("Automation reference transaction is closed") }
	validated := make(map[*AutomationReferenceCell]AutomationValue, len(values))
	for cell, value := range values {
		if cell == nil { return fmt.Errorf("Automation reference transaction: nil cell") }
		if _, ok := tx.snapshots[cell]; !ok {
			return fmt.Errorf("Automation reference cell %q is outside this transaction", cell.identity)
		}
		if value.VARTYPE&AutomationVTByRef != 0 {
			return fmt.Errorf("Automation reference transaction: cannot stage a VT_BYREF descriptor")
		}
		if err := value.Validate(); err != nil {
			return fmt.Errorf("Automation reference transaction: invalid staged value for %q: %w", cell.identity, err)
		}
		cell.mu.RLock()
		declaredType, hasDeclaredType := cell.declaredType, cell.hasDeclaredType
		cell.mu.RUnlock()
		if hasDeclaredType && declaredType != AutomationVTVariant && value.VARTYPE != declaredType {
			return fmt.Errorf("Automation reference transaction: cell %q requires VARTYPE %#x, got %#x", cell.identity, declaredType, value.VARTYPE)
		}
		validated[cell] = cloneAutomationValue(value)
	}
	for cell, value := range validated { tx.staged[cell] = value }
	return nil
}

// Commit publishes every staged cell together, or publishes none if any
// cell changed since the transaction snapshot was captured.
func (tx *AutomationReferenceTransaction) Commit() error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.closed {
		return fmt.Errorf("Automation reference transaction is closed")
	}
	automationReferenceCommitMu.Lock()
	defer automationReferenceCommitMu.Unlock()

	cells := make([]*AutomationReferenceCell, 0, len(tx.snapshots))
	for cell := range tx.snapshots {
		cells = append(cells, cell)
	}
	// Lock cells in stable identity order to avoid lock-order inversion.
	sortAutomationReferenceCells(cells)
	for _, cell := range cells {
		cell.mu.Lock()
	}
	defer func() {
		for i := len(cells) - 1; i >= 0; i-- {
			cells[i].mu.Unlock()
		}
	}()
	for cell, snapshot := range tx.snapshots {
		if cell.version != snapshot.version {
			tx.closed = true
			tx.state = AutomationByRefTransactionConflicted
			return fmt.Errorf("Automation reference transaction conflict at %q", cell.identity)
		}
	}
	for cell, value := range tx.staged {
		if cell.hasDeclaredType && cell.declaredType != AutomationVTVariant && value.VARTYPE != cell.declaredType {
			tx.closed = true
			tx.state = AutomationByRefTransactionConflicted
			return fmt.Errorf("Automation reference transaction: cell %q requires VARTYPE %#x, got %#x", cell.identity, cell.declaredType, value.VARTYPE)
		}
	}
	for cell, value := range tx.staged {
		cell.value = cloneAutomationValue(value)
		cell.version++
	}
	tx.closed = true
	tx.state = AutomationByRefTransactionCommitted
	return nil
}

// Rollback discards all staged values and closes the transaction.
func (tx *AutomationReferenceTransaction) Rollback() error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.closed {
		return fmt.Errorf("Automation reference transaction is closed")
	}
	tx.staged = nil
	tx.closed = true
	tx.state = AutomationByRefTransactionRolledBack
	return nil
}

// Status reports the common transaction outcome. Ordinary cells have no
// external cleanup phase, so every terminal outcome is cleanup-complete.
func (tx *AutomationReferenceTransaction) Status() AutomationByRefTransactionStatus {
	if tx == nil { return AutomationByRefTransactionStatus{Outcome: AutomationByRefTransactionUnknown, CleanupComplete: true} }
	tx.mu.Lock()
	defer tx.mu.Unlock()
	state := tx.state
	if state == AutomationByRefTransactionUnknown && !tx.closed { state = AutomationByRefTransactionActive }
	return AutomationByRefTransactionStatus{Outcome: state, CleanupComplete: state != AutomationByRefTransactionActive}
}

// cloneAutomationValue copies the AutomationValue tree structure, not COM
// object ownership. Object payloads and VT_BYREF reference cells are retained
// by identity; ownership-aware deep copies use CloneOwnedAutomationValue.
func cloneAutomationValue(value AutomationValue) AutomationValue {
	out := AutomationValue{
		VARTYPE: value.VARTYPE,
		Value: value.Value,
		Bounds: append([]ArrayBound(nil), value.Bounds...),
		Reference: value.Reference,
	}
	switch payload := value.Value.(type) {
	case AutomationBSTR:
		out.Value = payload.Clone()
	case []uint16:
		out.Value = cloneUTF16Units(payload)
	case []AutomationValue:
		cloned := make([]AutomationValue, len(payload))
		for i := range payload {
			cloned[i] = cloneAutomationValue(payload[i])
		}
		out.Value = cloned
	}
	return out
}

func sortAutomationReferenceCells(cells []*AutomationReferenceCell) {
	for i := 1; i < len(cells); i++ {
		for j := i; j > 0 && cells[j].identity < cells[j-1].identity; j-- {
			cells[j], cells[j-1] = cells[j-1], cells[j]
		}
	}
}

// AutomationReferenceCallbackPanicError preserves a panic raised by a host
// implementation of the AutomationReference storage contract.
type AutomationReferenceCallbackPanicError struct {
	Operation string
	Value     any
}

func (err *AutomationReferenceCallbackPanicError) Error() string {
	if err == nil {
		return "AutomationReference callback panicked"
	}
	if err.Operation == "" {
		return fmt.Sprintf("AutomationReference callback panicked: %s", describeAutomationPanicValue(err.Value))
	}
	return fmt.Sprintf("%s panicked: %s", err.Operation, describeAutomationPanicValue(err.Value))
}

// describeAutomationPanicValue prevents a hostile Stringer or error payload
// from causing a second panic while the original callback panic is reported.
func describeAutomationPanicValue(value any) (description string) {
	completed := false
	defer func() {
		if !completed {
			description = fmt.Sprintf("<panic payload of type %T; formatting panicked>", value)
		}
	}()
	description = fmt.Sprintf("%v", value)
	completed = true
	if strings.Contains(description, "(PANIC=") {
		return fmt.Sprintf("<panic payload of type %T; formatting panicked>", value)
	}
	return description
}

func (err *AutomationReferenceCallbackPanicError) Unwrap() error {
	if err == nil {
		return nil
	}
	cause, _ := err.Value.(error)
	return cause
}

// readAutomationReference contains panics at the host/runtime reference boundary.
func readAutomationReference(reference AutomationReference) (value AutomationValue, version uint64, err error) {
	completed := false
	defer func() {
		if !completed {
			value = AutomationValue{}
			version = 0
			err = &AutomationReferenceCallbackPanicError{Operation: "AutomationReference.Read", Value: recover()}
		}
	}()
	value, version, err = reference.Read()
	completed = true
	return value, version, err
}

// readAutomationReferenceSnapshot closes an independently-owned partial
// snapshot when a provider reports both a value and an error. The built-in
// owned cell currently returns an empty value on failure, but the callback
// boundary must not leak resources from other ownership-aware implementations.
func readAutomationReferenceSnapshot(reference AutomationReference) (AutomationValue, uint64, error) {
	value, version, err := readAutomationReference(reference)
	if err != nil {
		if _, independentlyOwned := reference.(interface{ ownsAutomationReferenceSnapshots() }); independentlyOwned {
			err = errors.Join(err, closeAutomationReferenceSnapshot(reference, value))
		}
	}
	return value, version, err
}

// writeAutomationReference contains panics at the host/runtime reference boundary.
// A panic may follow a partial host-side mutation, so callers must retain the
// writeback obligation and apply their normal compensation/retry policy.
func writeAutomationReference(reference AutomationReference, value AutomationValue) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &AutomationReferenceCallbackPanicError{Operation: "AutomationReference.Write", Value: recover()}
		}
	}()
	err = reference.Write(value)
	completed = true
	return err
}
