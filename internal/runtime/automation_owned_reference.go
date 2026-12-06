package runtime

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// AutomationOwnedReferenceCell is an ownership-aware counterpart to
// AutomationReferenceCell. It is intended for native COM-backed ByRef slots;
// the original cell remains unchanged for ordinary Host/VBA object aliases.
type AutomationOwnedReferenceCell struct {
	mu sync.Mutex
	cleanupMu sync.Mutex
	identity string
	owner *AutomationOwnedValue
	version uint64
	closed bool
	pending []*AutomationOwnedValue
	declaredType AutomationVARTYPE
	hasDeclaredType bool
}

// NewAutomationOwnedReferenceCell adopts initial: after success the caller
// must not close or mutate its owned wrappers independently.
func NewAutomationOwnedReferenceCell(identity string, initial AutomationValue) (*AutomationOwnedReferenceCell, error) {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return nil, fmt.Errorf("owned Automation reference cell: identity is required")
	}
	owner, err := AdoptAutomationOwnedValue(initial)
	if err != nil {
		return nil, err
	}
	return &AutomationOwnedReferenceCell{identity: identity, owner: owner}, nil
}

// ownsAutomationReferenceSnapshots marks Read results as independently owned.
func (*AutomationOwnedReferenceCell) ownsAutomationReferenceSnapshots() {}

// Identity returns the stable alias identity for this reference slot.
func (cell *AutomationOwnedReferenceCell) Identity() string {
	if cell == nil { return "" }
	return cell.identity
}

// AutomationOwnedByRefValue creates a VT_BYREF descriptor backed by an
// ownership-aware cell. The descriptor retains the cell, not a snapshot.
func AutomationOwnedByRefValue(cell *AutomationOwnedReferenceCell, baseType AutomationVARTYPE) (AutomationValue, error) {
	if cell == nil { return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: reference cell is nil") }
	if baseType&AutomationVTByRef != 0 || (baseType&AutomationVTArray != 0 && baseType != AutomationVTArray|AutomationVTVariant) {
		return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: unsupported base VARTYPE %#x", baseType)
	}
	cell.mu.Lock()
	defer cell.mu.Unlock()
	if cell.closed || cell.owner == nil { return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: reference cell is closed") }
	current, err := cell.owner.Snapshot()
	if err != nil { return AutomationValue{}, err }
	defer CloseOwnedAutomationValue(current)
	if baseType != AutomationVTVariant && current.VARTYPE != baseType {
		return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: cell contains VARTYPE %#x, descriptor requires %#x", current.VARTYPE, baseType)
	}
	if cell.hasDeclaredType && cell.declaredType != baseType {
		return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: cell %q already declared as VARTYPE %#x", cell.identity, cell.declaredType)
	}
	cell.declaredType = baseType
	cell.hasDeclaredType = true
	return AutomationValue{VARTYPE: baseType | AutomationVTByRef, Reference: cell}, nil
}

// Read returns a separately owned snapshot. The caller must close or adopt it.
func (cell *AutomationOwnedReferenceCell) Read() (AutomationValue, uint64, error) {
	if cell == nil { return AutomationValue{}, 0, fmt.Errorf("owned Automation reference cell is nil") }
	cell.mu.Lock()
	defer cell.mu.Unlock()
	if cell.closed || cell.owner == nil { return AutomationValue{}, cell.version, fmt.Errorf("owned Automation reference cell is closed") }
	value, err := cell.owner.Snapshot()
	return value, cell.version, err
}

// Write clones the incoming value before publishing it, then releases the
// previous value after the atomic pointer swap.
func (cell *AutomationOwnedReferenceCell) Write(value AutomationValue) error {
	if cell == nil { return fmt.Errorf("owned Automation reference cell is nil") }
	next, err := NewAutomationOwnedValue(value)
	if err != nil { return err }
	cell.mu.Lock()
	if cell.closed {
		cell.mu.Unlock()
		if closeErr := next.Close(); closeErr != nil {
			cell.mu.Lock()
			cell.pending = append(cell.pending, next)
			cell.mu.Unlock()
			return errors.Join(fmt.Errorf("owned Automation reference cell is closed"), closeErr)
		}
		return fmt.Errorf("owned Automation reference cell is closed")
	}
	if cell.hasDeclaredType && cell.declaredType != AutomationVTVariant && next.value.VARTYPE != cell.declaredType {
		expected := cell.declaredType
		cell.mu.Unlock()
		if closeErr := next.Close(); closeErr != nil {
			cell.mu.Lock()
			cell.pending = append(cell.pending, next)
			cell.mu.Unlock()
			return errors.Join(fmt.Errorf("owned Automation reference cell %q requires VARTYPE %#x", cell.identity, expected), closeErr)
		}
		return fmt.Errorf("owned Automation reference cell %q requires VARTYPE %#x", cell.identity, expected)
	}
	old := cell.owner
	cell.owner = next
	cell.version++
	cell.mu.Unlock()
	if old == nil { return nil }
	if err := old.Close(); err != nil {
		cell.mu.Lock()
		cell.pending = append(cell.pending, old)
		cell.mu.Unlock()
		return err
	}
	return nil
}

// Close releases the cell's currently owned value.
func (cell *AutomationOwnedReferenceCell) Close() error {
	if cell == nil { return nil }
	cell.mu.Lock()
	if cell.closed {
		cell.mu.Unlock()
		return nil
	}
	owner := cell.owner
	cell.owner = nil
	cell.closed = true
	cell.version++
	if owner != nil { cell.pending = append(cell.pending, owner) }
	cell.mu.Unlock()
	return cell.RetryCleanup()
}

// RetryCleanup retries releases that previously failed during Write or Close.
// The cleanup mutex serializes drain/restore cycles, while cell.mu is never held
// across an Automation Release callback. Host callbacks may re-enter the cell
// (for example, to inspect its closed state) without deadlocking the owner.
func (cell *AutomationOwnedReferenceCell) RetryCleanup() error {
	if cell == nil { return nil }
	cell.cleanupMu.Lock()
	defer cell.cleanupMu.Unlock()

	cell.mu.Lock()
	pending := cell.pending
	cell.pending = nil
	cell.mu.Unlock()

	failed, err := closeOwnedValueList(pending)
	cell.mu.Lock()
	// Preserve older failed obligations ahead of cleanup work queued while
	// callbacks were running. A later Retry therefore retains acquisition order.
	cell.pending = append(failed, cell.pending...)
	cell.mu.Unlock()
	return err
}

func closeOwnedValueList(values []*AutomationOwnedValue) ([]*AutomationOwnedValue, error) {
	var result error
	failed := make([]*AutomationOwnedValue, 0, len(values))
	for _, owner := range values {
		if owner == nil { continue }
		if err := owner.Close(); err != nil {
			result = errors.Join(result, err)
			failed = append(failed, owner)
		}
	}
	return failed, result
}

// AutomationOwnedReferenceTransaction stages independent owned snapshots and
// transfers staged owners into cells only after every version check succeeds.
type AutomationOwnedReferenceTransaction struct {
	mu sync.Mutex
	snapshots map[*AutomationOwnedReferenceCell]automationOwnedReferenceSnapshot
	staged map[*AutomationOwnedReferenceCell]*AutomationOwnedValue
	pending []*AutomationOwnedValue
	closed bool
}

type automationOwnedReferenceSnapshot struct {
	owner *AutomationOwnedValue
	version uint64
}

var automationOwnedReferenceCommitMu sync.Mutex

// BeginAutomationOwnedReferenceTransaction snapshots each distinct cell once.
// Repeated pointers are aliases; distinct cells must have distinct identities.
func BeginAutomationOwnedReferenceTransaction(cells ...*AutomationOwnedReferenceCell) (*AutomationOwnedReferenceTransaction, error) {
	tx := &AutomationOwnedReferenceTransaction{
		snapshots: make(map[*AutomationOwnedReferenceCell]automationOwnedReferenceSnapshot, len(cells)),
		staged: make(map[*AutomationOwnedReferenceCell]*AutomationOwnedValue),
	}
	identities := make(map[string]*AutomationOwnedReferenceCell, len(cells))
	automationOwnedReferenceCommitMu.Lock()
	defer automationOwnedReferenceCommitMu.Unlock()
	ordered := make([]*AutomationOwnedReferenceCell, 0, len(cells))
	for _, cell := range cells {
		if cell == nil { return nil, fmt.Errorf("owned Automation transaction: nil cell") }
		if prior, ok := identities[cell.identity]; ok && prior != cell {
			return nil, fmt.Errorf("owned Automation transaction: identity %q belongs to multiple cells", cell.identity)
		}
		identities[cell.identity] = cell
		if _, ok := tx.snapshots[cell]; !ok {
			ordered = append(ordered, cell)
		}
	}
	sortAutomationOwnedReferenceCells(ordered)
	for _, cell := range ordered { cell.mu.Lock() }
	for _, cell := range ordered {
		if cell.closed || cell.owner == nil {
			for i := len(ordered)-1; i >= 0; i-- { ordered[i].mu.Unlock() }
			return nil, fmt.Errorf("owned Automation reference cell %q is closed", cell.identity)
		}
		snapshot, err := cell.owner.Snapshot()
		if err != nil {
			for _, prior := range tx.snapshots { _ = prior.owner.Close() }
			for i := len(ordered)-1; i >= 0; i-- { ordered[i].mu.Unlock() }
			return nil, fmt.Errorf("snapshot owned Automation cell %q: %w", cell.identity, err)
		}
		owner, err := AdoptAutomationOwnedValue(snapshot)
		if err != nil {
			_ = CloseOwnedAutomationValue(snapshot)
			for _, prior := range tx.snapshots { _ = prior.owner.Close() }
			for i := len(ordered)-1; i >= 0; i-- { ordered[i].mu.Unlock() }
			return nil, err
		}
		tx.snapshots[cell] = automationOwnedReferenceSnapshot{owner: owner, version: cell.version}
	}
	for i := len(ordered)-1; i >= 0; i-- { ordered[i].mu.Unlock() }
	return tx, nil
}

// Read returns a fresh independently owned copy of the staged value or
// begin-time snapshot. The caller is responsible for closing that copy.
func (tx *AutomationOwnedReferenceTransaction) Read(cell *AutomationOwnedReferenceCell) (AutomationValue, error) {
	if tx == nil { return AutomationValue{}, fmt.Errorf("owned Automation transaction is nil") }
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.closed { return AutomationValue{}, fmt.Errorf("owned Automation transaction is closed") }
	if _, ok := tx.snapshots[cell]; !ok { return AutomationValue{}, fmt.Errorf("owned Automation cell is outside this transaction") }
	if staged := tx.staged[cell]; staged != nil { return staged.Snapshot() }
	return tx.snapshots[cell].owner.Snapshot()
}

// Stage creates a private owned copy. Re-staging releases the previous staged
// copy only after the replacement copy has been created successfully.
func (tx *AutomationOwnedReferenceTransaction) Stage(cell *AutomationOwnedReferenceCell, value AutomationValue) error {
	if tx == nil { return fmt.Errorf("owned Automation transaction is nil") }
	next, err := NewAutomationOwnedValue(value)
	if err != nil { return err }
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.closed {
		if closeErr := next.Close(); closeErr != nil {
			tx.pending = append(tx.pending, next)
			return errors.Join(fmt.Errorf("owned Automation transaction is closed"), closeErr)
		}
		return fmt.Errorf("owned Automation transaction is closed")
	}
	if _, ok := tx.snapshots[cell]; !ok {
		if closeErr := next.Close(); closeErr != nil {
			tx.pending = append(tx.pending, next)
			return errors.Join(fmt.Errorf("owned Automation cell is outside this transaction"), closeErr)
		}
		return fmt.Errorf("owned Automation cell is outside this transaction")
	}
	cell.mu.Lock()
	declaredType, hasDeclaredType := cell.declaredType, cell.hasDeclaredType
	cell.mu.Unlock()
	if hasDeclaredType && declaredType != AutomationVTVariant && next.value.VARTYPE != declaredType {
		if closeErr := next.Close(); closeErr != nil {
			tx.pending = append(tx.pending, next)
			return errors.Join(fmt.Errorf("owned Automation cell %q requires VARTYPE %#x", cell.identity, declaredType), closeErr)
		}
		return fmt.Errorf("owned Automation cell %q requires VARTYPE %#x", cell.identity, declaredType)
	}
	old := tx.staged[cell]
	tx.staged[cell] = next
	if old != nil { return old.Close() }
	return nil
}

// Commit validates every version before transferring any staged owner. Once
// published, old cell values and transaction snapshots are released.
func (tx *AutomationOwnedReferenceTransaction) Commit() error {
	if tx == nil { return fmt.Errorf("owned Automation transaction is nil") }
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.closed { return fmt.Errorf("owned Automation transaction is closed") }
	automationOwnedReferenceCommitMu.Lock()
	defer automationOwnedReferenceCommitMu.Unlock()
	cells := make([]*AutomationOwnedReferenceCell, 0, len(tx.snapshots))
	for cell := range tx.snapshots { cells = append(cells, cell) }
	sortAutomationOwnedReferenceCells(cells)
	for _, cell := range cells { cell.mu.Lock() }
	for cell, snapshot := range tx.snapshots {
		if cell.closed || cell.version != snapshot.version {
			for i := len(cells)-1; i >= 0; i-- { cells[i].mu.Unlock() }
			tx.closed = true
			return errors.Join(fmt.Errorf("owned Automation transaction conflict at %q", cell.identity), tx.closePendingLocked())
		}
	}
	oldOwners := make([]*AutomationOwnedValue, 0, len(tx.staged))
	for cell, next := range tx.staged {
		oldOwners = append(oldOwners, cell.owner)
		cell.owner = next
		cell.version++
		tx.staged[cell] = nil
	}
	for i := len(cells)-1; i >= 0; i-- { cells[i].mu.Unlock() }
	tx.closed = true
	var cleanupErr error
	for _, old := range oldOwners {
		if err := old.Close(); err != nil {
			cleanupErr = errors.Join(cleanupErr, err)
			tx.pending = append(tx.pending, old)
		}
	}
	cleanupErr = errors.Join(cleanupErr, tx.closeSnapshotsLocked())
	return cleanupErr
}

// Rollback releases staged replacements and snapshots without mutating cells.
func (tx *AutomationOwnedReferenceTransaction) Rollback() error {
	if tx == nil { return nil }
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.closed { return fmt.Errorf("owned Automation transaction is closed") }
	tx.closed = true
	return tx.closePendingLocked()
}

func (tx *AutomationOwnedReferenceTransaction) closePendingLocked() error {
	var result error
	for cell, owner := range tx.staged {
		if owner == nil { delete(tx.staged, cell); continue }
		if err := owner.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("staged cell %q: %w", cell.identity, err))
		} else {
			delete(tx.staged, cell)
		}
	}
	result = errors.Join(result, tx.closeSnapshotsLocked())
	return result
}

func (tx *AutomationOwnedReferenceTransaction) closeSnapshotsLocked() error {
	var result error
	for cell, snapshot := range tx.snapshots {
		if snapshot.owner == nil { delete(tx.snapshots, cell); continue }
		if err := snapshot.owner.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("snapshot cell %q: %w", cell.identity, err))
		} else {
			delete(tx.snapshots, cell)
		}
	}
	return result
}

// RetryCleanup retries COM releases retained after failed transaction cleanup.
func (tx *AutomationOwnedReferenceTransaction) RetryCleanup() error {
	if tx == nil { return nil }
	tx.mu.Lock()
	defer tx.mu.Unlock()
	var result error
	failed := make([]*AutomationOwnedValue, 0, len(tx.pending))
	for _, owner := range tx.pending {
		if err := owner.Close(); err != nil {
			result = errors.Join(result, err)
			failed = append(failed, owner)
		}
	}
	tx.pending = failed
	result = errors.Join(result, tx.closePendingLocked())
	return result
}

func sortAutomationOwnedReferenceCells(cells []*AutomationOwnedReferenceCell) {
	for i := 1; i < len(cells); i++ {
		for j := i; j > 0 && cells[j].identity < cells[j-1].identity; j-- {
			cells[j], cells[j-1] = cells[j-1], cells[j]
		}
	}
}
