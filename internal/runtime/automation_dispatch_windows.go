//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"
)

type nativeDISPPARAMSLayout struct {
	rgvarg            uintptr
	rgdispidNamedArgs uintptr
	cArgs             uint32
	cNamedArgs        uint32
}

type NativeAutomationDispatchParameters struct {
	transactionMu sync.Mutex
	scope *AutomationResourceScope
	layout       nativeDISPPARAMSLayout
	arguments    *NativeAutomationVariantArgBuffer
	namedDISPIDs []int32
	byReferences []*NativeAutomationByRefArgument
	pendingByRefTransaction *AutomationOwnedReferenceTransaction
	ownedByRefTransaction *AutomationOwnedReferenceTransaction
	ordinaryByRefTransaction *AutomationReferenceTransaction
	terminalByRefError error
	byRefSyncAttempted bool
	lastByRefSyncError error
	invokeAttempted bool
	invokeHRESULT int32
}

func BuildNativeAutomationDispatchParameters(call AutomationInvokeCall, scope *AutomationResourceScope) (*NativeAutomationDispatchParameters, error) {
	if scope == nil {
		return nil, fmt.Errorf("nil Automation resource scope")
	}
	// Keep all intermediate BYREF cells, VARIANTARG buffers, and transaction
	// registrations alive until the complete DISPPARAMS build has committed.
	releaseUse, err := scope.BeginUse()
	if err != nil {
		return nil, fmt.Errorf("begin DISPPARAMS construction scope use: %w", err)
	}
	defer releaseUse()
	if uint64(len(call.Parameters.Arguments)) > uint64(^uint32(0)) || uint64(len(call.Parameters.NamedDISPIDs)) > uint64(^uint32(0)) {
		return nil, fmt.Errorf("DISPPARAMS argument count exceeds UINT limit")
	}
	if len(call.Parameters.NamedDISPIDs) > len(call.Parameters.Arguments) {
		return nil, fmt.Errorf("DISPPARAMS has %d named DISPIDs for %d arguments", len(call.Parameters.NamedDISPIDs), len(call.Parameters.Arguments))
	}
	// Enforce the Missing/ByRef boundary again at the native ABI entry point.
	// This function can be called directly without passing through the
	// platform-neutral DISPPARAMS builder.
	for i, argument := range call.Parameters.Arguments {
		if argument.Missing && (argument.ByReference || argument.Reference != nil) {
			return nil, fmt.Errorf("native DISPPARAMS argument %d (%q) is Missing but carries a ByRef reference", i, argument.Name)
		}
	}
	values := make([]AutomationValue, len(call.Parameters.Arguments))
	byReferences := make([]*NativeAutomationByRefArgument, len(call.Parameters.Arguments))
	aliases := make(map[any]AutomationReference)
	nativeByCell := make(map[AutomationReference]*NativeAutomationByRefArgument)

	// Resolve aliased ByRef inputs before allocating any native cells. If the
	// same caller variable is passed to both [out] and [in,out] formals, the
	// shared cell must retain the input value regardless of argument order.
	initialByRefValues := make(map[any]Variant)
	writebackByRefIdentity := make(map[any]bool)
	for _, argument := range call.Parameters.Arguments {
		if !argument.ByReference || argument.Reference == nil {
			continue
		}
		identity, err := dispatchReferenceIdentity(argument.Reference)
		if err != nil {
			return nil, fmt.Errorf("identify ByRef argument %q: %w", argument.Name, err)
		}
		// A shared caller variable is writable when at least one alias is
		// output-bearing. A pure [in] alias must never suppress a sibling
		// [out] or [in,out] parameter, regardless of argument order.
		if !strings.EqualFold(strings.TrimSpace(argument.Direction), "in") {
			writebackByRefIdentity[identity] = true
		}
	}
	for _, argument := range call.Parameters.Arguments {
		if !argument.ByReference || argument.Reference == nil || strings.EqualFold(strings.TrimSpace(argument.Direction), "out") {
			continue
		}
		identity, err := dispatchReferenceIdentity(argument.Reference)
		if err != nil {
			return nil, fmt.Errorf("identify ByRef input %q: %w", argument.Name, err)
		}
		if _, exists := initialByRefValues[identity]; exists { continue }
		initial, err := readDispatchReference(argument.Reference)
		if err != nil { return nil, fmt.Errorf("read ByRef input %q: %w", argument.Name, err) }
		initialByRefValues[identity] = initial.Clone()
	}

	for i, argument := range call.Parameters.Arguments {
		variant := argument.Value
		if argument.ByReference {
			if argument.Reference == nil {
				return nil, fmt.Errorf("native DISPPARAMS argument %d is ByRef but has no caller reference", i)
			}
			identity, identityErr := dispatchReferenceIdentity(argument.Reference)
			if identityErr != nil {
				return nil, fmt.Errorf("identify ByRef argument %d: %w", i, identityErr)
			}
			if !strings.EqualFold(strings.TrimSpace(argument.Direction), "out") {
				if initial, exists := initialByRefValues[identity]; exists {
					variant = initial.Clone()
				} else {
					var err error
					variant, err = readDispatchReference(argument.Reference)
					if err != nil { return nil, fmt.Errorf("read ByRef argument %d: %w", i, err) }
				}
			} else {
				// A pure [out] slot must not read the caller. If an input-bearing
				// alias exists, use its pre-snapshotted value for the shared cell.
				aliasedInput := false
				if initial, exists := initialByRefValues[identity]; exists {
					variant = initial.Clone()
					aliasedInput = true
				}
				if !aliasedInput {
					base := argument.AutomationType
					if base == AutomationVTEmpty { base = AutomationVTVariant }
					if base == AutomationVTArray|AutomationVTVariant {
						variant = UnallocatedArrayWithDefault(Empty())
					} else {
						zero, err := zeroAutomationByRefVariant(base)
						if err != nil { return nil, fmt.Errorf("initialize [out] ByRef argument %d: %w", i, err) }
						variant = zero
					}
				}
			}
		}
		if argument.Missing {
			variant = Missing()
		}
		encoded, err := VariantToAutomationValue(variant)
		if err != nil {
			return nil, fmt.Errorf("encode DISPPARAMS argument %d: %w", i, err)
		}
		if argument.ByReference && argument.AutomationType == AutomationVTUnknown && variant.Kind() == NothingKind {
			encoded.VARTYPE = AutomationVTUnknown
		}
		if argument.ByReference {
			baseType := argument.AutomationType
			if baseType == AutomationVTEmpty {
				if encoded.VARTYPE == AutomationVTEmpty { baseType = AutomationVTVariant } else { baseType = encoded.VARTYPE }
			}
			var cell AutomationReference
			createdCell := false
			identity, identityErr := dispatchReferenceIdentity(argument.Reference)
			if identityErr != nil {
				return nil, fmt.Errorf("identify ByRef argument %d: %w", i, identityErr)
			}
			cell = aliases[identity]
			if cell == nil {
				cellIdentity := fmt.Sprintf("dispatch:%T:%v", identity, identity)
				if baseType == AutomationVTDispatch || baseType == AutomationVTUnknown || automationValueHasOwnedObjectReference(encoded) {
					// encoded is a borrowed view of the caller's current Variant.
					// The staging cell must own an independent clone: adopting the
					// borrowed wrapper would let a later ByRef replacement close
					// the caller's original COM reference.
					ownedInitial, cloneErr := CloneOwnedAutomationValue(encoded)
					if cloneErr != nil {
						return nil, fmt.Errorf("clone initial ByRef object value: %w", cloneErr)
					}
					cell, err = NewAutomationOwnedReferenceCell(cellIdentity, ownedInitial)
					if err != nil {
						err = errors.Join(err, CloseOwnedAutomationValue(ownedInitial))
					}
				} else {
					cell, err = NewAutomationReferenceCell(cellIdentity, encoded)
				}
				if err != nil { return nil, err }
				aliases[identity] = cell
				createdCell = true
			}
			if cell == nil {
				cell, err = NewAutomationReferenceCell(fmt.Sprintf("dispatch-arg:%d", i), encoded)
				if err != nil { return nil, err }
			}
			var descriptor AutomationValue
			if ownedCell, ok := cell.(*AutomationOwnedReferenceCell); ok {
				descriptor, err = AutomationOwnedByRefValue(ownedCell, baseType)
			} else {
				descriptor, err = AutomationByRefValue(cell.(*AutomationReferenceCell), baseType)
			}
			if err != nil {
				// The owned cell is not attached to a native argument yet, so
				// no scope resource can close it if descriptor validation fails.
				// Retire it here and preserve any failed COM releases for retry.
				if createdCell {
					if ownedCell, ok := cell.(*AutomationOwnedReferenceCell); ok {
						err = errors.Join(err, ownedCell.Close(), ownedCell.RetryCleanup())
					}
				}
				return nil, fmt.Errorf("prepare ByRef argument %d: %w", i, err)
			}
			values[i] = AutomationValue{VARTYPE:AutomationVTEmpty}
			native := nativeByCell[cell]
			if native == nil {
				pureOut := strings.EqualFold(strings.TrimSpace(argument.Direction), "out")
				if pureOut {
					if _, hasInputAlias := initialByRefValues[identity]; hasInputAlias {
						native, err = BuildNativeAutomationByRefArgument(descriptor, scope)
					} else {
						native, err = BuildNativeAutomationByRefArgumentUninitialized(descriptor, scope)
					}
				} else {
					native, err = BuildNativeAutomationByRefArgument(descriptor, scope)
				}
				if err != nil {
					if ownedCell, ok := cell.(*AutomationOwnedReferenceCell); ok {
						err = errors.Join(err, ownedCell.Close(), ownedCell.RetryCleanup())
					}
					return nil, fmt.Errorf("marshal ByRef argument %d: %w", i, err)
				}
				if ownedCell, ok := cell.(*AutomationOwnedReferenceCell); ok { native.ownedCell = ownedCell }
				if writebackByRefIdentity[identity] {
					reference := argument.Reference
					native.SetWriteback(func(value Variant) error {
						_, err := writeDispatchReferenceScoped(reference, value)
						return err
					})
				}
				nativeByCell[cell] = native
			}
			if native.VARTYPE() != descriptor.VARTYPE {
				return nil, fmt.Errorf("aliased ByRef argument %d has VARTYPE %#x, but the shared reference was first marshaled as %#x", i, descriptor.VARTYPE, native.VARTYPE())
			}
			byReferences[i] = native
		} else {
			values[i] = encoded
		}
	}
	buffer, err := BuildNativeAutomationVariantArgBuffer(values, scope)
	if err != nil {
		return nil, err
	}
	result := &NativeAutomationDispatchParameters{
		scope:        scope,
		arguments:    buffer,
		namedDISPIDs: append([]int32(nil), call.Parameters.NamedDISPIDs...),
		byReferences: byReferences,
	}
	if buffer.Len() > 0 {
		result.layout.rgvarg = buffer.Pointer()
		for i, reference := range byReferences {
			if reference == nil { continue }
			layout := &buffer.layouts[i]
			layout.vt = uint16(reference.VARTYPE())
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(reference.Pointer()))
		}
	}
	if len(result.namedDISPIDs) > 0 {
		result.layout.rgdispidNamedArgs = uintptr(unsafe.Pointer(&result.namedDISPIDs[0]))
	}
	result.layout.cArgs = uint32(buffer.Len())
	result.layout.cNamedArgs = uint32(len(result.namedDISPIDs))

	// Capture caller-cell versions before the native Invoke begins. The
	// transaction snapshots are retained for the complete native call and
	// validated when the decoded results are committed.
	ordinaryCells := make([]*AutomationReferenceCell, 0)
	ownedCells := make([]*AutomationOwnedReferenceCell, 0)
	ordinarySeen := make(map[*AutomationReferenceCell]struct{})
	ownedSeen := make(map[*AutomationOwnedReferenceCell]struct{})
	for _, reference := range byReferences {
		if reference == nil { continue }
		if cell, ok := reference.cell.(*AutomationReferenceCell); ok {
			if _, exists := ordinarySeen[cell]; !exists {
				ordinarySeen[cell] = struct{}{}
				ordinaryCells = append(ordinaryCells, cell)
			}
		}
		if reference.ownedCell != nil {
			if _, exists := ownedSeen[reference.ownedCell]; !exists {
				ownedSeen[reference.ownedCell] = struct{}{}
				ownedCells = append(ownedCells, reference.ownedCell)
			}
		}
	}
	if len(ordinaryCells) > 0 {
		result.ordinaryByRefTransaction, err = BeginAutomationReferenceTransaction(ordinaryCells...)
		if err != nil { return nil, fmt.Errorf("snapshot ordinary ByRef cells before Invoke: %w", err) }
	}
	if len(ownedCells) > 0 {
		result.ownedByRefTransaction, err = BeginAutomationOwnedReferenceTransaction(ownedCells...)
		if err != nil {
			var cleanupErr error
			if result.ordinaryByRefTransaction != nil { cleanupErr = result.ordinaryByRefTransaction.Rollback() }
			return nil, errors.Join(fmt.Errorf("snapshot owned ByRef cells before Invoke: %w", err), cleanupErr)
		}
	}
	return result, nil
}

func (value *NativeAutomationDispatchParameters) Pointer() uintptr {
	if value == nil {
		return 0
	}
	return uintptr(unsafe.Pointer(&value.layout))
}

func (value *NativeAutomationDispatchParameters) KeepAlive() {
	if value == nil {
		return
	}
	runtime.KeepAlive(value.namedDISPIDs)
	runtime.KeepAlive(value.arguments)
	runtime.KeepAlive(value)
}

 
// CloseTransactions releases snapshots when a prepared DISPPARAMS is abandoned
// before SyncByReferences can commit them. It is registered with the call
// scope so every early Invoke failure has a deterministic cleanup path.
func (value *NativeAutomationDispatchParameters) CloseTransactions() error {
	if value == nil { return nil }
	value.transactionMu.Lock()
	defer value.transactionMu.Unlock()
	var result error
	if value.pendingByRefTransaction != nil {
		if err := value.pendingByRefTransaction.RetryCleanup(); err != nil {
			result = errors.Join(result, fmt.Errorf("retry pending ByRef cleanup: %w", err))
		} else {
			value.pendingByRefTransaction = nil
			value.ownedByRefTransaction = nil
		}
	}
	if value.ownedByRefTransaction != nil && value.pendingByRefTransaction == nil {
		tx := value.ownedByRefTransaction
		if err := tx.Rollback(); err != nil {
			// Rollback closes private snapshots and staged replacements. A
			// failed COM Release is retained inside the transaction; keep the
			// transaction reachable so a later CloseTransactions call can
			// retry it instead of silently dropping the cleanup obligation.
			value.pendingByRefTransaction = tx
			result = errors.Join(result, fmt.Errorf("rollback owned ByRef snapshot: %w", err))
		}
		value.ownedByRefTransaction = nil
	}
	if value.ordinaryByRefTransaction != nil {
		if err := value.ordinaryByRefTransaction.Rollback(); err != nil && !strings.Contains(err.Error(), "closed") {
			result = errors.Join(result, fmt.Errorf("rollback ordinary ByRef snapshot: %w", err))
		}
		value.ordinaryByRefTransaction = nil
	}
	return result
}

// NativeAutomationInvokeStatus records the native IDispatch::Invoke result.
// It is deliberately independent from ByRef synchronization: a failing
// HRESULT does not imply that the server left [in,out] arguments untouched.
type NativeAutomationInvokeStatus struct {
	Attempted bool
	HRESULT int32
	Succeeded bool
}

// InvokeStatus returns the HRESULT snapshot recorded after the native call.
func (value *NativeAutomationDispatchParameters) InvokeStatus() NativeAutomationInvokeStatus {
	if value == nil || !value.invokeAttempted { return NativeAutomationInvokeStatus{} }
	return NativeAutomationInvokeStatus{Attempted: true, HRESULT: value.invokeHRESULT, Succeeded: value.invokeHRESULT >= 0}
}

// NativeAutomationByRefSyncOutcome describes synchronization of native
// Invoke ByRef results back into runtime and caller storage.
type NativeAutomationByRefSyncOutcome uint8

const (
	NativeAutomationByRefSyncUnknown NativeAutomationByRefSyncOutcome = iota
	NativeAutomationByRefSyncPending
	NativeAutomationByRefSyncComplete
	NativeAutomationByRefSyncRetryPending
	NativeAutomationByRefSyncCleanupPending
	NativeAutomationByRefSyncFailed
)

func (outcome NativeAutomationByRefSyncOutcome) String() string {
	switch outcome {
	case NativeAutomationByRefSyncPending: return "pending"
	case NativeAutomationByRefSyncComplete: return "complete"
	case NativeAutomationByRefSyncRetryPending: return "retry_pending"
	case NativeAutomationByRefSyncCleanupPending: return "cleanup_pending"
	case NativeAutomationByRefSyncFailed: return "failed"
	default: return "unknown"
	}
}

// NativeAutomationByRefSyncStatus reports whether native ByRef outputs have
// reached runtime cells and caller storage. Retryable callbacks and native
// cleanup are reported separately from terminal transaction conflicts.
type NativeAutomationByRefSyncStatus struct {
	Outcome NativeAutomationByRefSyncOutcome
	Complete bool
	Retryable bool
	PendingArguments int
	CleanupPending bool
	LastError error
}

// ByRefStatus returns a snapshot of the current native ByRef synchronization.
func (value *NativeAutomationDispatchParameters) ByRefStatus() NativeAutomationByRefSyncStatus {
	if value == nil { return NativeAutomationByRefSyncStatus{Outcome: NativeAutomationByRefSyncUnknown, Complete: true} }
	value.transactionMu.Lock()
	defer value.transactionMu.Unlock()
	status := NativeAutomationByRefSyncStatus{Outcome: NativeAutomationByRefSyncPending, LastError: value.lastByRefSyncError}
	seen := make(map[*NativeAutomationByRefArgument]struct{}, len(value.byReferences))
	for _, reference := range value.byReferences {
		if reference == nil { continue }
		if _, ok := seen[reference]; ok { continue }
		seen[reference] = struct{}{}
		if !reference.syncComplete || (reference.writeback != nil && !reference.writebackComplete) {
			status.PendingArguments++
		}
	}
	if value.terminalByRefError != nil {
		status.Outcome = NativeAutomationByRefSyncFailed
		return status
	}
	if value.pendingByRefTransaction != nil {
		status.Outcome = NativeAutomationByRefSyncCleanupPending
		status.CleanupPending = true
		status.Retryable = true
		return status
	}
	if status.PendingArguments == 0 {
		status.Outcome = NativeAutomationByRefSyncComplete
		status.Complete = true
		return status
	}
	if value.byRefSyncAttempted && value.lastByRefSyncError != nil {
		status.Outcome = NativeAutomationByRefSyncRetryPending
		status.Retryable = true
	}
	return status
}

func NativeAutomationDISPPARAMSSize() uintptr { return unsafe.Sizeof(nativeDISPPARAMSLayout{}) }


// SyncByReferences decodes every unique native ByRef cell before publishing
// any result. Owned cells are staged through one transaction, so an invalid
// later argument cannot leave an earlier owned cell updated. Caller-storage
// callbacks run only after cell publication and remain individually retryable.
func (value *NativeAutomationDispatchParameters) SyncByReferences() error {
	return value.syncByReferencesWithScopeLease(true)
}

// syncByReferencesWithScopeLease reuses an existing caller lease when the
// synchronization is part of a larger operation (notably IDispatch::Invoke).
// A scope Close request rejects new top-level leases, but must not interrupt
// ByRef writeback that is still protected by the Invoke operation's lease.
func (value *NativeAutomationDispatchParameters) syncByReferencesWithScopeLease(acquireScopeLease bool) (result error) {
	if value == nil { return nil }
	if value.scope == nil { return fmt.Errorf("native DISPPARAMS has no resource scope") }
	if acquireScopeLease {
		releaseUse, err := value.scope.BeginUse()
		if err != nil { return fmt.Errorf("begin DISPPARAMS ByRef sync scope use: %w", err) }
		defer releaseUse()
	}
	value.transactionMu.Lock()
	defer value.transactionMu.Unlock()
	value.byRefSyncAttempted = true
	defer func() { value.lastByRefSyncError = result }()
	if value.pendingByRefTransaction != nil {
		if err := value.pendingByRefTransaction.RetryCleanup(); err != nil {
			return fmt.Errorf("retry ByRef transaction cleanup: %w", err)
		}
		value.pendingByRefTransaction = nil
		value.ownedByRefTransaction = nil
	}
	if value.terminalByRefError != nil {
		return value.terminalByRefError
	}
	seen := make(map[*NativeAutomationByRefArgument]struct{}, len(value.byReferences))
	arguments := make([]*NativeAutomationByRefArgument, 0, len(value.byReferences))
	staged := make(map[*AutomationOwnedReferenceCell]AutomationValue)
	for _, reference := range value.byReferences {
		if reference == nil { continue }
		if _, ok := seen[reference]; ok { continue }
		seen[reference] = struct{}{}
		if reference.syncComplete { continue }

		var decoded AutomationValue
		if reference.base == AutomationVTDispatch {
			if reference.pendingDispatchValue == nil {
				var err error
				decoded, err = reference.readNative()
				if err != nil { return fmt.Errorf("decode ByRef dispatch result: %w", err) }
				reference.pendingDispatchValue = &decoded
			}
			decoded = *reference.pendingDispatchValue
		} else {
			if reference.pendingValue == nil {
				var err error
				decoded, err = reference.readNative()
				if err != nil { return fmt.Errorf("decode ByRef result VARTYPE %#x: %w", reference.base, err) }
				reference.pendingValue = &decoded
			}
			decoded = *reference.pendingValue
		}

		cellWritten := reference.pendingCellWritten
		if reference.base == AutomationVTDispatch { cellWritten = reference.pendingDispatchCellWritten }
		if reference.ownedCell != nil && !cellWritten {
			staged[reference.ownedCell] = decoded
		}
		arguments = append(arguments, reference)
	}

	// Prepare both transaction families before publication. The coordinator
	// validates every snapshot first, then publishes both cell families under
	// one shared boundary; no family can commit while the other later conflicts.
	if len(staged) > 0 {
		cells := make([]*AutomationOwnedReferenceCell, 0, len(staged))
		for cell := range staged { cells = append(cells, cell) }
		tx := value.ownedByRefTransaction
		var err error
		if tx == nil {
			tx, err = BeginAutomationOwnedReferenceTransaction(cells...)
			if err != nil { return fmt.Errorf("begin ByRef result transaction: %w", err) }
			value.ownedByRefTransaction = tx
		}
		if err := tx.StageBatch(staged); err != nil {
			rollbackErr := tx.Rollback()
			value.pendingByRefTransaction = tx
			value.ownedByRefTransaction = nil
			return errors.Join(fmt.Errorf("stage ByRef result batch: %w", err), rollbackErr)
		}
	}

	ordinary := make(map[*AutomationReferenceCell]AutomationValue)
	ordinaryReferences := make([]*NativeAutomationByRefArgument, 0)
	externalReferences := make([]*NativeAutomationByRefArgument, 0)
	for _, reference := range arguments {
		if reference.ownedCell != nil { continue }
		written := reference.pendingCellWritten
		if reference.base == AutomationVTDispatch { written = reference.pendingDispatchCellWritten }
		if written { continue }
		var decoded AutomationValue
		if reference.base == AutomationVTDispatch { decoded = *reference.pendingDispatchValue } else { decoded = *reference.pendingValue }
		if cell, ok := reference.cell.(*AutomationReferenceCell); ok {
			ordinary[cell] = decoded
			ordinaryReferences = append(ordinaryReferences, reference)
			continue
		}
		externalReferences = append(externalReferences, reference)
	}
	if len(ordinary) > 0 {
		cells := make([]*AutomationReferenceCell, 0, len(ordinary))
		for cell := range ordinary { cells = append(cells, cell) }
		tx := value.ordinaryByRefTransaction
		var err error
		if tx == nil {
			tx, err = BeginAutomationReferenceTransaction(cells...)
			if err != nil {
				if value.ownedByRefTransaction != nil {
					ownedTx := value.ownedByRefTransaction
					rollbackErr := ownedTx.Rollback()
					value.pendingByRefTransaction = ownedTx
					value.ownedByRefTransaction = nil
					return errors.Join(fmt.Errorf("begin ordinary ByRef result transaction: %w", err), rollbackErr)
				}
				return fmt.Errorf("begin ordinary ByRef result transaction: %w", err)
			}
			value.ordinaryByRefTransaction = tx
		}
		if err := tx.StageBatch(ordinary); err != nil {
			_ = tx.Rollback()
			value.ordinaryByRefTransaction = nil
			if value.ownedByRefTransaction != nil {
				ownedTx := value.ownedByRefTransaction
				rollbackErr := ownedTx.Rollback()
				value.pendingByRefTransaction = ownedTx
				value.ownedByRefTransaction = nil
				return errors.Join(fmt.Errorf("stage ordinary ByRef result batch: %w", err), rollbackErr)
			}
			return fmt.Errorf("stage ordinary ByRef result batch: %w", err)
		}
	}

	if value.ownedByRefTransaction != nil || value.ordinaryByRefTransaction != nil {
		ownedTx, ordinaryTx := value.ownedByRefTransaction, value.ordinaryByRefTransaction
		if err := commitAutomationByRefTransactions(ownedTx, ordinaryTx); err != nil {
			var cleanupErr *AutomationOwnedReferenceCommitCleanupError
			if errors.As(err, &cleanupErr) {
				// The coordinator's typed cleanup error means both cell families
				// were published. Mark every internal cell write complete before
				// returning so cleanup retry cannot publish either family twice.
				for _, reference := range arguments {
					if reference.ownedCell != nil {
						if reference.base == AutomationVTDispatch { reference.pendingDispatchCellWritten = true } else { reference.pendingCellWritten = true }
						continue
					}
					if _, ok := reference.cell.(*AutomationReferenceCell); ok {
						if reference.base == AutomationVTDispatch { reference.pendingDispatchCellWritten = true } else { reference.pendingCellWritten = true }
					}
				}
				value.pendingByRefTransaction = ownedTx
				value.ownedByRefTransaction = nil
				value.ordinaryByRefTransaction = nil
				return fmt.Errorf("commit ByRef result batch cleanup: %w", err)
			}
			value.terminalByRefError = fmt.Errorf("commit ByRef result batch: %w", err)
			if ownedTx != nil {
				value.pendingByRefTransaction = ownedTx
				value.ownedByRefTransaction = nil
			}
			value.ordinaryByRefTransaction = nil
			return value.terminalByRefError
		}
		value.ownedByRefTransaction = nil
		value.ordinaryByRefTransaction = nil
		for _, reference := range arguments {
			if reference.ownedCell != nil {
				if reference.base == AutomationVTDispatch { reference.pendingDispatchCellWritten = true } else { reference.pendingCellWritten = true }
			}
		}
		for _, reference := range ordinaryReferences {
			if reference.base == AutomationVTDispatch { reference.pendingDispatchCellWritten = true } else { reference.pendingCellWritten = true }
		}
	}

	// Custom AutomationReference implementations cannot join the in-process
	// transaction. Their legacy callbacks run only after internal publication.
	for _, reference := range externalReferences {
		var decoded AutomationValue
		if reference.base == AutomationVTDispatch { decoded = *reference.pendingDispatchValue } else { decoded = *reference.pendingValue }
		if err := writeAutomationReference(reference.cell, decoded); err != nil {
			return fmt.Errorf("publish external ByRef cell VARTYPE %#x: %w", reference.base, err)
		}
		if reference.base == AutomationVTDispatch { reference.pendingDispatchCellWritten = true } else { reference.pendingCellWritten = true }
	}

	// Original caller storage is external code. It is deliberately invoked
	// after all runtime cells have been published, and each successful
	// callback is remembered so retries never repeat completed writebacks.
	var writebackErr error
	for _, reference := range arguments {
		if reference.writeback != nil && !reference.writebackComplete {
			var decoded AutomationValue
			if reference.base == AutomationVTDispatch { decoded = *reference.pendingDispatchValue } else { decoded = *reference.pendingValue }
			converted, err := AutomationValueToVariant(decoded)
			if err == nil { err = writeNativeAutomationByRefCallback(reference.writeback, converted) }
			if err != nil {
				var cleanupErr error
				if reference.base == AutomationVTDispatch {
					// A rejected caller writeback cannot retain either half of
					// the unpublished dispatch output. The decoded wrapper owns
					// the native IDispatch** result, while the staging cell owns
					// a separate clone committed by the ByRef transaction.
					// Match NativeAutomationByRefArgument.sync: release both
					// before returning, preserving retry state if either Release
					// fails.
					if reference.pendingDispatchValue != nil {
						cleanupErr = closeNativeAutomationDispatchValue(*reference.pendingDispatchValue)
					}
					if cleanupErr == nil && reference.pendingDispatchCellWritten {
						cleanupErr = writeAutomationReference(reference.cell, AutomationValue{VARTYPE: AutomationVTDispatch})
					}
					if cleanupErr == nil {
						reference.pendingDispatchValue = nil
						reference.pendingDispatchCellWritten = false
						reference.dispatchSynced = true
						reference.syncComplete = true
					}
				}
				writebackErr = errors.Join(writebackErr, fmt.Errorf("write back caller ByRef storage: %w", errors.Join(err, cleanupErr)))
				continue
			}
			reference.writebackComplete = true
		}
		if reference.base == AutomationVTDispatch {
			reference.pendingDispatchValue = nil
			reference.pendingDispatchCellWritten = false
			reference.dispatchSynced = true
		} else {
			reference.pendingValue = nil
			reference.pendingCellWritten = false
		}
		reference.syncComplete = true
	}
	return writebackErr
}

func zeroAutomationByRefVariant(base AutomationVARTYPE) (Variant, error) {
	switch base {
	case AutomationVTVariant:
		return Empty(), nil
	case AutomationVTArray | AutomationVTVariant:
		return UnallocatedArrayWithDefault(Empty()), nil
	case AutomationVTBSTR:
		return String(""), nil
	case AutomationVTDispatch, AutomationVTUnknown:
		return Nothing(), nil
	case AutomationVTI2:
		return Integer(0), nil
	case AutomationVTI4:
		return Long(0), nil
	case AutomationVTI8:
		return LongLong(0), nil
	case AutomationVTUI1:
		return Byte(0), nil
	case AutomationVTBool:
		return Boolean(false), nil
	case AutomationVTR4:
		return Single(0), nil
	case AutomationVTR8:
		return Double(0), nil
	case AutomationVTDate:
		return Date(time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)), nil
	case AutomationVTCurrency:
		return Currency(0), nil
	default:
		return Variant{}, fmt.Errorf("no typed zero value for ByRef VARTYPE %#x", base)
	}
}
