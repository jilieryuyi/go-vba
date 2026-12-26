package interpreter

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/token"
)

type classDefinition struct {
	module               *ast.Module
	projectIdentity      string
	options              semantic.ModuleOptions
	fields               []*ast.VariableDeclarator
	fieldAccess          map[string]ast.AccessModifier
	procedures           map[string][]*ast.ProcedureDeclaration
	events               map[string]*ast.EventDeclaration
	withEventsFields     map[string]bool
	withEventsTypes      map[string]string
	defaultMember        string
	implements           []string
	implementsIdentities []string
}

// HostByRefWritebackError reports a failed publication and any destinations
// whose compensating restore also failed. The instance retains those restores
// so an adapter can explicitly retry them after the underlying Host is ready.
type HostByRefWritebackError struct {
	ArgumentIndex        int
	CommitError          error
	CompensationErrors   []error
	PendingCompensations int
}

func (e *HostByRefWritebackError) Error() string {
	if e == nil {
		return "Host ByRef write-back failed"
	}
	message := safeHostByRefErrorMessage(e.CommitError)
	if message == "" {
		message = "unknown Host write-back failure"
	}
	message = fmt.Sprintf("write ByRef argument %d: %s", e.ArgumentIndex, message)
	// Compensating restores are separate Host failures, so their diagnostics
	// belong in the message as well as in CompensationErrors.
	for _, compensationErr := range e.CompensationErrors {
		detail := safeHostByRefErrorMessage(compensationErr)
		if detail == "" {
			detail = "unknown Host compensation failure"
		}
		message += "; " + detail
	}
	return fmt.Sprintf("%s (pending compensations: %d)", message, e.PendingCompensations)
}

func (e *HostByRefWritebackError) Unwrap() []error {
	if e == nil {
		return nil
	}
	causes := make([]error, 0, 1+len(e.CompensationErrors))
	if e.CommitError != nil {
		causes = append(causes, e.CommitError)
	}
	causes = append(causes, e.CompensationErrors...)
	return causes
}

// HostByRefCompensationPanicError converts a panic raised by a Host
// reference during explicit compensation retry into an error. The recovery
// queue is retained unchanged so the adapter may retry after reconciling the
// callback failure.
type hostByRefCallbackError struct {
	message string
	cause   error
}

func (e *hostByRefCallbackError) Error() string {
	if e == nil {
		return "Host ByRef callback failed"
	}
	return e.message
}

func (e *hostByRefCallbackError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// safeHostByRefErrorMessage formats a Host-supplied error without letting a
// panicking Error method escape into the interpreter. A Host error formatter is
// untrusted code: it may panic anywhere its message is needed, including from a
// deferred recovery handler where an escaping panic would lose bookkeeping.
func safeHostByRefErrorMessage(err error) (message string) {
	if err == nil {
		return ""
	}
	completed := false
	defer func() {
		if !completed {
			_ = recover()
			message = "error formatter panicked"
		}
	}()
	message = err.Error()
	completed = true
	return message
}

func preserveHostByRefCallbackError(err error) error {
	if err == nil {
		return nil
	}
	return &hostByRefCallbackError{message: safeHostByRefErrorMessage(err), cause: err}
}

// recordHostByRefRecoveryFailure stores the outcome of one failed callback.
// The Host-supplied error message is formatted before the recovery mutex is
// acquired because formatting may panic: holding the mutex across an
// unrecovered Host panic would deadlock the recovery pass's deferred handler,
// which needs the same mutex to restore its bookkeeping.
func (o *classInstance) recordHostByRefRecoveryFailure(
	item *hostByRefRecovery,
	status HostByRefCompensationStatus,
	kind HostByRefCompensationFailureKind,
	err error,
) {
	message := safeHostByRefErrorMessage(err)
	o.byRefRecoveryMu.Lock()
	item.status = status
	item.lastError = message
	item.failureKind = kind
	o.byRefRecoveryMu.Unlock()
}

type HostByRefCompensationPanicError struct {
	ArgumentIndex int
	PanicValue    any
}

func hostByRefPanicValueMessage(value any) (message string) {
	completed := false
	defer func() {
		if !completed {
			_ = recover()
			message = "panic value formatting panicked"
		}
	}()
	message = fmt.Sprint(value)
	completed = true
	if isPanicFormattingPlaceholder(message) {
		return "panic value formatting panicked"
	}
	return message
}

func (e *HostByRefCompensationPanicError) Error() string {
	if e == nil {
		return "Host ByRef compensation callback panicked"
	}
	return fmt.Sprintf("retry restore ByRef argument %d panicked: %s", e.ArgumentIndex, hostByRefPanicValueMessage(e.PanicValue))
}

// Unwrap preserves an error-valued Host panic payload for errors.Is/errors.As.
func (e *HostByRefCompensationPanicError) Unwrap() error {
	if e == nil {
		return nil
	}
	cause, _ := e.PanicValue.(error)
	return cause
}

// HostByRefCompensationStatus describes the lifecycle of one retained restore.
type HostByRefCompensationStatus string

const (
	HostByRefCompensationPending  HostByRefCompensationStatus = "pending"
	HostByRefCompensationRetrying HostByRefCompensationStatus = "retrying"
	HostByRefCompensationFailed   HostByRefCompensationStatus = "failed"
)

// HostByRefCompensationFailureKind classifies the latest unsuccessful callback outcome.
type HostByRefCompensationFailureKind string

const (
	HostByRefCompensationFailureNone         HostByRefCompensationFailureKind = ""
	HostByRefCompensationFailureWriteError   HostByRefCompensationFailureKind = "write_error"
	HostByRefCompensationFailurePanic        HostByRefCompensationFailureKind = "panic"
	HostByRefCompensationFailureReleaseError HostByRefCompensationFailureKind = "release_error"
	HostByRefCompensationFailureAcquireError HostByRefCompensationFailureKind = "acquire_error"
)

// HostByRefCompensationQueueStats is an immutable point-in-time summary of a class instance's recovery queue.
type HostByRefCompensationQueueStats struct {
	Total                  int
	Pending                int
	Retrying               int
	Failed                 int
	RecoveryLeaseSupported int
	RecoveryLeaseHeld      int
	RestoreCompleted       int
	AcquireErrors          int
	WriteErrors            int
	ReleaseErrors          int
	Panics                 int
}

// HostByRefContextRecoveryStats aggregates recovery queues for instances still owned by an EvaluationContext.
// Instance counts describe the context registry; Queue is the sum of retained task snapshots.
type HostByRefContextRecoveryStats struct {
	RegisteredInstances          int
	InstancesWithPendingRecovery int
	Queue                        HostByRefCompensationQueueStats
}

// HostByRefCompensationTask is a read-only snapshot of a retained Host restore.
// Task IDs are unique within one class instance's lifetime.
type HostByRefCompensationTask struct {
	ID            uint64
	ArgumentIndex int
	Status        HostByRefCompensationStatus
	// LastError is the most recent failed compensation attempt, if any.
	LastError string
	// Attempts counts compensation callback invocations, including the initial rollback.
	Attempts uint64
	// FailureKind distinguishes an ordinary callback error from an uncertain panic outcome.
	FailureKind HostByRefCompensationFailureKind
	// RecoveryLeaseSupported reports whether the adapter exposes a long-lived recovery lease.
	RecoveryLeaseSupported bool
	// RecoveryLeaseHeld reports whether this task currently retains the lease release callback.
	RecoveryLeaseHeld bool
	// RestoreCompleted reports that the original value was restored and only lease cleanup may remain.
	RestoreCompleted bool
}

type hostByRefRecovery struct {
	id                    uint64
	argumentIndex         int
	reference             runtime.ArgumentReference
	original              runtime.Variant
	status                HostByRefCompensationStatus
	lastError             string
	attempts              uint64
	failureKind           HostByRefCompensationFailureKind
	recoveryLease         runtime.ArgumentReferenceRecoveryLease
	recoveryLeaseRelease  func() error
	recoveryLeaseAcquired bool
	restoreCompleted      bool
}

var errHostByRefRecoveryInProgress = errors.New("Host ByRef compensation retry already in progress")
var ErrHostByRefCompensationTaskNotFound = errors.New("Host ByRef compensation task not found")
var ErrHostByRefCompensationIDExhausted = errors.New("Host ByRef compensation task identifier space exhausted")

var ErrClassInstanceByRefRecoveryPending = errors.New("VBA class instance has pending Host ByRef compensation")
var ErrClassInstanceByRefRecoveryInProgress = errors.New("VBA class instance Host ByRef compensation is in progress")

func (o *classInstance) beginHostByRefRecoveryShutdown() error {
	if o == nil {
		return nil
	}
	o.byRefRecoveryMu.Lock()
	defer o.byRefRecoveryMu.Unlock()
	if o.byRefRecoveryClosing || o.byRefRecoveryActive {
		return ErrClassInstanceByRefRecoveryInProgress
	}
	o.byRefRecoveryClosing = true
	return nil
}

// requireHostByRefRecoveryDrained reports Host compensations that are still
// owed to external storage. Field and Static teardown must wait for them, but
// the one-shot Class_Terminate callback must not: a termination body routinely
// enqueues new compensations itself, so rejecting it would make the pending
// obligation unreachable through the instance's own lifecycle.
func (o *classInstance) requireHostByRefRecoveryDrained() error {
	if o == nil {
		return nil
	}
	o.byRefRecoveryMu.Lock()
	defer o.byRefRecoveryMu.Unlock()
	if len(o.pendingByRefRecovery) != 0 {
		return ErrClassInstanceByRefRecoveryPending
	}
	return nil
}

func (o *classInstance) endHostByRefRecoveryShutdown() {
	if o == nil {
		return
	}
	o.byRefRecoveryMu.Lock()
	o.byRefRecoveryClosing = false
	o.byRefRecoveryMu.Unlock()
}

// PendingHostByRefCompensations reports restores retained after failed Host
// ByRef compensation. It does not invoke Host callbacks.
func (o *classInstance) PendingHostByRefCompensations() int {
	if o == nil {
		return 0
	}
	o.byRefRecoveryMu.Lock()
	defer o.byRefRecoveryMu.Unlock()
	return len(o.pendingByRefRecovery)
}

// HostByRefCompensationQueueStats returns an atomic point-in-time summary.
// It never invokes adapter callbacks or exposes retained references.
func (o *classInstance) HostByRefCompensationQueueStats() HostByRefCompensationQueueStats {
	var stats HostByRefCompensationQueueStats
	if o == nil {
		return stats
	}
	o.byRefRecoveryMu.Lock()
	defer o.byRefRecoveryMu.Unlock()
	for _, item := range o.pendingByRefRecovery {
		if item == nil {
			continue
		}
		stats.Total++
		switch item.status {
		case HostByRefCompensationPending:
			stats.Pending++
		case HostByRefCompensationRetrying:
			stats.Retrying++
		case HostByRefCompensationFailed:
			stats.Failed++
		}
		if item.recoveryLease != nil {
			stats.RecoveryLeaseSupported++
		}
		if item.recoveryLeaseRelease != nil {
			stats.RecoveryLeaseHeld++
		}
		if item.restoreCompleted {
			stats.RestoreCompleted++
		}
		switch item.failureKind {
		case HostByRefCompensationFailureAcquireError:
			stats.AcquireErrors++
		case HostByRefCompensationFailureWriteError:
			stats.WriteErrors++
		case HostByRefCompensationFailureReleaseError:
			stats.ReleaseErrors++
		case HostByRefCompensationFailurePanic:
			stats.Panics++
		}
	}
	return stats
}

// HostByRefCompensationTasks returns stable task identifiers and lifecycle
// states without invoking Host callbacks.
func (o *classInstance) HostByRefCompensationTasks() []HostByRefCompensationTask {
	if o == nil {
		return nil
	}
	o.byRefRecoveryMu.Lock()
	defer o.byRefRecoveryMu.Unlock()
	tasks := make([]HostByRefCompensationTask, 0, len(o.pendingByRefRecovery))
	for _, item := range o.pendingByRefRecovery {
		if item == nil {
			continue
		}
		tasks = append(tasks, HostByRefCompensationTask{
			ID: item.id, ArgumentIndex: item.argumentIndex, Status: item.status, LastError: item.lastError, Attempts: item.attempts, FailureKind: item.failureKind,
			RecoveryLeaseSupported: item.recoveryLease != nil,
			RecoveryLeaseHeld:      item.recoveryLeaseRelease != nil,
			RestoreCompleted:       item.restoreCompleted,
		})
	}
	return tasks
}

func (o *classInstance) nextHostByRefRecoveryIDLocked() uint64 {
	// Zero is reserved as an exhausted-ID sentinel. Never wrap to one: a
	// wrapped identifier could alias a still-pending recovery task and make
	// task-specific retries ambiguous.
	if o == nil || o.byRefRecoveryIDExhausted {
		return 0
	}
	if o.nextByRefRecoveryID == ^uint64(0) {
		o.byRefRecoveryIDExhausted = true
		return 0
	}
	o.nextByRefRecoveryID++
	return o.nextByRefRecoveryID
}

// RetryHostByRefCompensation retries retained restores in their original
// reverse-publication order. Host callbacks run without the recovery mutex held.
func (o *classInstance) RetryHostByRefCompensation() error {
	return o.retryHostByRefCompensation(nil)
}

// RetryHostByRefCompensationTask retries only the task with the supplied ID.
// Other retained tasks are left untouched and keep their queue order.
func (o *classInstance) RetryHostByRefCompensationTask(id uint64) error {
	if id == 0 {
		return ErrHostByRefCompensationTaskNotFound
	}
	return o.retryHostByRefCompensation(&id)
}

func (o *classInstance) retryHostByRefCompensation(taskID *uint64) (result error) {
	if o == nil {
		return ErrObjectDisposed
	}
	o.byRefRecoveryMu.Lock()
	if o.byRefRecoveryClosing {
		o.byRefRecoveryMu.Unlock()
		return ErrClassInstanceByRefRecoveryInProgress
	}
	if o.byRefRecoveryActive {
		o.byRefRecoveryMu.Unlock()
		return errHostByRefRecoveryInProgress
	}
	pending := make([]*hostByRefRecovery, 0, len(o.pendingByRefRecovery))
	for _, item := range o.pendingByRefRecovery {
		if item == nil {
			continue
		}
		if taskID == nil || item.id == *taskID {
			pending = append(pending, item)
		}
	}
	if len(pending) == 0 {
		o.byRefRecoveryMu.Unlock()
		if taskID != nil {
			return ErrHostByRefCompensationTaskNotFound
		}
		return nil
	}
	o.byRefRecoveryActive = true
	for _, item := range pending {
		item.status = HostByRefCompensationRetrying
	}
	o.byRefRecoveryMu.Unlock()
	currentArgumentIndex := 0
	currentFailureKind := HostByRefCompensationFailurePanic
	completedPass := false
	var currentItem *hostByRefRecovery
	completed := make(map[*hostByRefRecovery]bool, len(pending))
	attempted := make(map[*hostByRefRecovery]bool, len(pending))
	failures := make([]error, 0)
	defer func() {
		if !completedPass {
			recovered := recover()
			panicMessage := hostByRefPanicValueMessage(recovered)
			panicErr := &HostByRefCompensationPanicError{
				ArgumentIndex: currentArgumentIndex,
				PanicValue:    recovered,
			}
			// Preserve ordinary callback failures observed earlier in this pass.
			// The task snapshots retain their individual states, while the returned
			// error must also report the complete outcome of this retry attempt.
			result = errors.Join(result, errors.Join(failures...), panicErr)
			o.byRefRecoveryMu.Lock()
			// A callback that returned successfully is complete and must not be
			// replayed. The callback active at panic time has an uncertain outcome;
			// retain it as failed. Later entries were never attempted and remain pending.
			// Preserve the live queue, including tasks outside a targeted retry
			// and tasks appended concurrently while the callback was running.
			retained := make([]*hostByRefRecovery, 0, len(o.pendingByRefRecovery))
			for _, item := range o.pendingByRefRecovery {
				if item == nil {
					continue
				}
				if completed[item] {
					continue
				}
				if item == currentItem {
					item.status = HostByRefCompensationFailed
					item.lastError = "Host ByRef compensation callback panicked: " + panicMessage
					item.failureKind = currentFailureKind
				} else if selected := containsHostByRefRecovery(pending, item); selected && !attempted[item] {
					// Only entries not reached by this pass return to Pending.
					// Earlier callbacks that returned errors already have a durable
					// Failed state and must not be downgraded by a later panic.
					item.status = HostByRefCompensationPending
				}
				retained = append(retained, item)
			}
			o.pendingByRefRecovery = retained
			o.byRefRecoveryMu.Unlock()
		}
		o.byRefRecoveryMu.Lock()
		o.byRefRecoveryActive = false
		o.byRefRecoveryMu.Unlock()
	}()

	for _, item := range pending {
		if item == nil {
			continue
		}
		currentItem = item
		currentArgumentIndex = item.argumentIndex
		attempted[item] = true
		o.byRefRecoveryMu.Lock()
		item.attempts++
		o.byRefRecoveryMu.Unlock()
		o.byRefRecoveryMu.Lock()
		restoreCompleted := item.restoreCompleted
		recoveryLease := item.recoveryLease
		release := item.recoveryLeaseRelease
		o.byRefRecoveryMu.Unlock()
		if !restoreCompleted {
			// A callback returned alongside an acquisition error represents
			// cleanup ownership, not a usable lease. Release it before attempting
			// a fresh acquisition; never write Host state under that partial lease.
			// Without a lease to re-acquire, the callback is the only ownership
			// handle, so the restore proceeds under it and the release is retried
			// afterwards.
			o.byRefRecoveryMu.Lock()
			leaseAcquired := item.recoveryLeaseAcquired
			o.byRefRecoveryMu.Unlock()
			if release != nil && !leaseAcquired && recoveryLease != nil {
				currentFailureKind = HostByRefCompensationFailureReleaseError
				if err := releaseHostByRefRecoveryLease(release); err != nil {
					o.recordHostByRefRecoveryFailure(item, HostByRefCompensationFailed, HostByRefCompensationFailureReleaseError, err)
					failures = append(failures, fmt.Errorf("release partial ByRef recovery lease for argument %d: %w", item.argumentIndex, preserveHostByRefCallbackError(err)))
					continue
				}
				o.byRefRecoveryMu.Lock()
				item.recoveryLeaseRelease = nil
				release = nil
				o.byRefRecoveryMu.Unlock()
			}
			if recoveryLease != nil && release == nil {
				currentFailureKind = HostByRefCompensationFailureAcquireError
				var err error
				release, err = acquireHostByRefRecoveryLease(recoveryLease)
				if err == nil && release == nil {
					err = errors.New("adapter returned nil recovery lease release function")
				}
				// Preserve a cleanup callback even when acquisition also reports
				// an error: the adapter may have acquired a lease partially.
				if release != nil {
					o.byRefRecoveryMu.Lock()
					item.recoveryLeaseRelease = release
					item.recoveryLeaseAcquired = err == nil
					o.byRefRecoveryMu.Unlock()
				}
				if err != nil {
					o.recordHostByRefRecoveryFailure(item, HostByRefCompensationFailed, HostByRefCompensationFailureAcquireError, err)
					failures = append(failures, fmt.Errorf("acquire ByRef recovery lease for argument %d: %w", item.argumentIndex, preserveHostByRefCallbackError(err)))
					continue
				}
			}
			currentFailureKind = HostByRefCompensationFailurePanic
			if err := item.reference.Write(item.original.Clone()); err != nil {
				o.recordHostByRefRecoveryFailure(item, HostByRefCompensationFailed, HostByRefCompensationFailureWriteError, err)
				failures = append(failures, fmt.Errorf("retry restore ByRef argument %d: %w", item.argumentIndex, preserveHostByRefCallbackError(err)))
				continue
			}
			o.byRefRecoveryMu.Lock()
			item.restoreCompleted = true
			o.byRefRecoveryMu.Unlock()
		}
		if release != nil {
			currentFailureKind = HostByRefCompensationFailureReleaseError
			if err := releaseHostByRefRecoveryLease(release); err != nil {
				o.recordHostByRefRecoveryFailure(item, HostByRefCompensationFailed, HostByRefCompensationFailureReleaseError, err)
				failures = append(failures, fmt.Errorf("release ByRef recovery lease for argument %d: %w", item.argumentIndex, preserveHostByRefCallbackError(err)))
				continue
			}
			o.byRefRecoveryMu.Lock()
			item.recoveryLeaseRelease = nil
			item.recoveryLeaseAcquired = false
			o.byRefRecoveryMu.Unlock()
		}
		completed[item] = true
	}

	o.byRefRecoveryMu.Lock()
	// Keep failed older entries ahead of entries appended while Host callbacks
	// ran. This preserves FIFO age (and therefore reverse-publication order)
	// across overlapping invocations without holding the mutex during callbacks.
	// Remove only selected tasks whose restore succeeded. Failed selected
	// tasks and untouched tasks retain their original relative order.
	remaining := make([]*hostByRefRecovery, 0, len(o.pendingByRefRecovery))
	for _, item := range o.pendingByRefRecovery {
		if item == nil {
			continue
		}
		if completed[item] {
			continue
		}
		remaining = append(remaining, item)
	}
	o.pendingByRefRecovery = remaining
	o.byRefRecoveryMu.Unlock()
	completedPass = true
	return errors.Join(failures...)
}

// hostByRefRecoveryLeasePanicError converts adapter panics into ordinary
// errors without discarding an error-valued panic payload. Keeping the payload
// in the unwrap chain lets callers classify the adapter's original cause.
type hostByRefRecoveryLeasePanicError struct {
	callback string
	value    any
}

func (e *hostByRefRecoveryLeasePanicError) Error() string {
	if e == nil {
		return "Host ByRef recovery lease callback panicked"
	}
	return fmt.Sprintf("Host ByRef recovery lease %s panicked: %s", e.callback, hostByRefPanicValueMessage(e.value))
}

func (e *hostByRefRecoveryLeasePanicError) Unwrap() error {
	if e == nil {
		return nil
	}
	cause, _ := e.value.(error)
	return cause
}

func acquireHostByRefRecoveryLease(reference runtime.ArgumentReferenceRecoveryLease) (release func() error, err error) {
	if reference == nil {
		return nil, nil
	}
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			release = nil
			err = &hostByRefRecoveryLeasePanicError{callback: "acquisition", value: recovered}
		}
	}()
	release, err = reference.AcquireArgumentRecoveryLease()
	completed = true
	return release, err
}

func releaseHostByRefRecoveryLease(release func() error) (err error) {
	if release == nil {
		return nil
	}
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			err = &hostByRefRecoveryLeasePanicError{callback: "release", value: recovered}
		}
	}()
	err = release()
	completed = true
	return err
}

func containsHostByRefRecovery(items []*hostByRefRecovery, target *hostByRefRecovery) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

// ErrClassInitializeFailed reports that VBA Class_Initialize returned an error
// or panicked. Construction is rolled back and no instance is returned.
var ErrClassInitializeFailed = errors.New("VBA Class_Initialize callback failed")

// ErrClassTerminateFailed reports that the one-shot VBA Class_Terminate
// callback returned an error or panicked. Instance resource cleanup still runs;
// callers must not retry the callback, but may inspect this error separately
// from retryable resource-cleanup failures.
var ErrClassTerminateFailed = errors.New("VBA Class_Terminate callback failed")

type classInstance struct {
	context                  *EvaluationContext
	class                    *classDefinition
	fields                   *Environment
	staticLocals             map[string]*Environment
	staticLocalsMu           sync.Mutex
	pendingArgumentMu        sync.Mutex
	pendingArgumentCells     []*variable
	byRefRecoveryMu          sync.Mutex
	pendingByRefRecovery     []*hostByRefRecovery
	nextByRefRecoveryID      uint64
	byRefRecoveryIDExhausted bool
	byRefRecoveryActive      bool
	byRefRecoveryClosing     bool
	initialized              bool
	initializing              bool
	initializationCleanupMu   sync.Mutex
	initializationCleanupErr  error
	initializationFrames      []*classInitializationFrameCleanup
	constructorRollback      bool
	terminating              bool
	terminationDone          bool
	disposed                 bool
	disposing                bool
	eventMu                  sync.RWMutex
	withEventsMu             sync.Mutex
	withEventsDetachActive   bool
	withEventsDetachRetry    bool
	withEventsBinding        map[string]bool
	withEventsCommits        int
	eventClosed              bool
	activeEventCallbacks     int
	activeInvocations        int
	listeners                map[string]map[uint64]EventHandler
	nextListener             uint64
	withEventsUnsubs         map[string][]func()
	withEventsGeneration     map[string]uint64
	referenceMu              sync.Mutex
	references               int64
	referenceDisposing       bool
	cleanupToken             *CleanupDependencyToken
}

type classInitializationFrameCleanup struct {
	frame     *Environment
	arguments []procedureArgument
}

func (o *classInstance) isInitializing() bool {
	if o == nil {
		return false
	}
	o.initializationCleanupMu.Lock()
	defer o.initializationCleanupMu.Unlock()
	return o.initializing
}

func (o *classInstance) retainInitializationFrame(frame *Environment, arguments []procedureArgument) {
	if o == nil || frame == nil {
		return
	}
	copyArguments := append([]procedureArgument(nil), arguments...)
	o.initializationCleanupMu.Lock()
	o.initializationFrames = append(o.initializationFrames, &classInitializationFrameCleanup{frame: frame, arguments: copyArguments})
	o.initializationCleanupMu.Unlock()
}

// cleanupInitializationFrames drains nested procedure activations in reverse
// call order. A failed frame is transferred to the Context retry queue; failed
// ByVal binding cleanup retains its own retry handle in the Context as usual.
func (o *classInstance) cleanupInitializationFrames() error {
	if o == nil {
		return nil
	}
	o.initializationCleanupMu.Lock()
	batch := o.initializationFrames
	o.initializationFrames = nil
	o.initializationCleanupMu.Unlock()
	var result error
	for i := len(batch) - 1; i >= 0; i-- {
		item := batch[i]
		if item == nil {
			continue
		}
		if closeErr := closeProcedureActivation(item.frame); closeErr != nil {
			result = errors.Join(result, closeErr)
			if o.context != nil {
				if retainErr := o.context.retainPendingFrameCleanup(item.frame); retainErr != nil {
					result = errors.Join(result, retainErr)
				}
			}
		}
		if o.context != nil {
			if releaseErr := o.context.releaseBoundArgumentValues(item.arguments); releaseErr != nil {
				result = errors.Join(result, releaseErr)
			}
		}
	}
	return result
}

// cleanupInitializationArguments releases the caller-side ByVal bindings for
// initializer activations after their frames have been visited through their
// owning Static Environment subtrees. The frames themselves must not be closed
// here: doing so would make the Static parent retry the same failed frame in
// the same constructor rollback pass.
func (o *classInstance) cleanupInitializationArguments() error {
	if o == nil {
		return nil
	}
	o.initializationCleanupMu.Lock()
	batch := o.initializationFrames
	o.initializationFrames = nil
	o.initializationCleanupMu.Unlock()
	var result error
	for i := len(batch) - 1; i >= 0; i-- {
		item := batch[i]
		if item == nil || o.context == nil {
			continue
		}
		if err := o.context.releaseBoundArgumentValues(item.arguments); err != nil {
			result = errors.Join(result, err)
		}
	}
	return result
}

func (o *classInstance) addInitializationCleanupError(err error) {
	if o == nil || err == nil {
		return
	}
	o.initializationCleanupMu.Lock()
	o.initializationCleanupErr = errors.Join(o.initializationCleanupErr, err)
	o.initializationCleanupMu.Unlock()
}

func (c *EvaluationContext) RegisterClassModule(module *ast.Module) error {
	if c == nil {
		return fmt.Errorf("%w: nil evaluation context", ErrUnsupportedStatement)
	}
	release, err := c.beginOperation()
	if err != nil {
		return err
	}
	defer release()
	c.classRegistrationMu.Lock()
	defer c.classRegistrationMu.Unlock()
	return c.registerClassModuleWithIdentity(module, c.projectIdentity)
}

// registerClassModule performs validation and publication while the caller
// owns classRegistrationMu and an EvaluationContext operation lease.
func (c *EvaluationContext) registerClassModuleWithIdentity(module *ast.Module, projectIdentity string) error {
	if c == nil || module == nil || module.Kind != ast.ClassModule || strings.TrimSpace(module.Name) == "" {
		return fmt.Errorf("%w: expected a named Class Module", ErrUnsupportedStatement)
	}
	if err := c.ensureOpen(); err != nil {
		return err
	}
	key := normalizeIdentifier(module.Name)
	identityKey := classDefinitionIdentityKey(projectIdentity, module.Name)
	if c.classesByIdentity != nil && c.classesByIdentity[identityKey] != nil {
		return fmt.Errorf("%w: class identity %s", ErrDuplicateProcedure, identityKey)
	}
	classOptions := c.Options
	if len(module.Options) > 0 {
		analyzed, diagnostics := semantic.AnalyzeModuleOptions(module)
		if len(diagnostics) > 0 {
			return fmt.Errorf("class module %s options: %s", module.Name, diagnostics[0].Message)
		}
		classOptions = analyzed
	}
	definition := &classDefinition{
		module:           module,
		projectIdentity:  projectIdentity,
		options:          classOptions,
		fieldAccess:      make(map[string]ast.AccessModifier),
		procedures:       make(map[string][]*ast.ProcedureDeclaration),
		events:           make(map[string]*ast.EventDeclaration),
		withEventsFields: make(map[string]bool),
		withEventsTypes:  make(map[string]string),
	}
	for _, declaration := range module.Declarations {
		switch item := declaration.(type) {
		case *ast.VariableDeclaration:
			if item == nil {
				continue
			}
			definition.fields = append(definition.fields, item.Variables...)
			for _, field := range item.Variables {
				if field != nil {
					fieldKey := normalizeIdentifier(field.Name)
					definition.fieldAccess[fieldKey] = item.Access
					if item.IsWithEvents {
						if field.IsAsNew {
							return fmt.Errorf("%w: WithEvents field %s cannot use As New", ErrUnsupportedStatement, field.Name)
						}
						if field.IsArray || len(field.Dimensions) > 0 {
							return fmt.Errorf("%w: WithEvents field %s cannot be an array", ErrUnsupportedStatement, field.Name)
						}
						definition.withEventsFields[fieldKey] = true
						if field.Type != nil {
							definition.withEventsTypes[fieldKey] = field.Type.Name
						}
					}
				}
			}
		case *ast.ProcedureDeclaration:
			if item == nil {
				continue
			}
			if item.Kind != ast.SubProcedure && item.Kind != ast.FunctionProcedure &&
				item.Kind != ast.PropertyGetProcedure && item.Kind != ast.PropertyLetProcedure && item.Kind != ast.PropertySetProcedure {
				continue
			}
			procedureKey := normalizeIdentifier(item.Name)
			for _, existing := range definition.procedures[procedureKey] {
				if existing.Kind == item.Kind {
					return fmt.Errorf("%w: class member %s.%s", ErrDuplicateProcedure, module.Name, item.Name)
				}
			}
			definition.procedures[procedureKey] = append(definition.procedures[procedureKey], item)
		case *ast.EventDeclaration:
			if item == nil {
				continue
			}
			eventKey := normalizeIdentifier(item.Name)
			if _, exists := definition.events[eventKey]; exists {
				return fmt.Errorf("%w: class event %s.%s", ErrDuplicateProcedure, module.Name, item.Name)
			}
			definition.events[eventKey] = item
		}
	}
	if err := validateEnumDeclarations(module); err != nil {
		return fmt.Errorf("class %s enums: %w", module.Name, err)
	}
	if err := validateModuleProcedureTypes(module, c); err != nil {
		return fmt.Errorf("class %s declarations: %w", module.Name, err)
	}
	if err := validateClassFieldTypes(module, c); err != nil {
		return fmt.Errorf("class %s fields: %w", module.Name, err)
	}
	if err := validateClassLifecycleProcedures(definition); err != nil {
		return fmt.Errorf("%w: class %s: %v", ErrUnsupportedStatement, module.Name, err)
	}
	if err := validatePropertyAccessorContracts(c, definition); err != nil {
		return fmt.Errorf("%w: class %s: %v", ErrInvalidInterfaceImplementation, module.Name, err)
	}
	seenInterfaces := make(map[string]bool)
	for _, interfaceName := range module.Implements {
		contract, err := c.resolveImplementedInterface(interfaceName)
		if err != nil {
			// resolveImplementedInterface already supplies the compatibility
			// ErrInvalidInterfaceImplementation wrapper when appropriate.
			// Preserve its complete error chain so retryable registry-busy
			// errors remain discoverable through errors.Is.
			return fmt.Errorf("%s implements %s: %w", module.Name, interfaceName, err)
		}
		identity := classDefinitionIdentityKey(contract.projectIdentity, contract.module.Name)
		if identity == "" || seenInterfaces[identity] {
			return fmt.Errorf("%w: duplicate or empty interface %q in %s", ErrInvalidInterfaceImplementation, interfaceName, module.Name)
		}
		seenInterfaces[identity] = true
		if err := validateInterfaceImplementation(module.Name, definition, contract); err != nil {
			return err
		}
		definition.implements = append(definition.implements, contract.module.Name)
		definition.implementsIdentities = append(definition.implementsIdentities, identity)
	}
	defaultMember, err := resolveClassDefaultMember(module.Name, module.Attributes, definition.procedures)
	if err != nil {
		return err
	}
	definition.defaultMember = defaultMember
	// The legacy unqualified index can represent only one definition per VBA
	// name. Keep its first registration stable; project-bound New expressions
	// and adapters resolve through the identity index below.
	if c.classes[key] == nil {
		c.classes[key] = definition
	}
	if c.classesByIdentity == nil {
		c.classesByIdentity = make(map[string]*classDefinition)
	}
	c.classesByIdentity[identityKey] = definition
	return nil
}

// attributeNumber reads the integer literal forms accepted for
// VB_UserMemId, including hexadecimal/octal notation and a leading sign.
// Floating-point literals are deliberately rejected to match semantic analysis.
func attributeNumber(expression ast.Expression) (int64, bool) {
	switch value := expression.(type) {
	case *ast.LiteralExpression:
		if value == nil || value.Token.Kind != token.IntegerLiteral {
			return 0, false
		}
		lexeme := strings.ReplaceAll(strings.TrimSpace(value.Token.Lexeme), "_", "")
		lexeme = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(lexeme, "&"), "%"), "^")
		if lexeme == "" {
			return 0, false
		}
		if len(lexeme) > 2 && strings.EqualFold(lexeme[:2], "&H") {
			parsed, err := strconv.ParseUint(lexeme[2:], 16, 64)
			if err != nil || parsed > uint64(^uint64(0)>>1) {
				return 0, false
			}
			return int64(parsed), true
		}
		if len(lexeme) > 2 && strings.EqualFold(lexeme[:2], "&O") {
			parsed, err := strconv.ParseUint(lexeme[2:], 8, 64)
			if err != nil || parsed > uint64(^uint64(0)>>1) {
				return 0, false
			}
			return int64(parsed), true
		}
		parsed, err := strconv.ParseInt(lexeme, 10, 64)
		return parsed, err == nil
	case *ast.UnaryExpression:
		if value == nil || (value.Operator.Kind != token.Plus && value.Operator.Kind != token.Minus) {
			return 0, false
		}
		number, ok := attributeNumber(value.Operand)
		if !ok {
			return 0, false
		}
		if value.Operator.Kind == token.Minus {
			if number == -1<<63 {
				return 0, false
			}
			return -number, true
		}
		return number, true
	default:
		return 0, false
	}
}

// resolveClassDefaultMember validates member-scoped VB_UserMemId attributes
// before exposing a default member. Invalid metadata must fail class
// registration rather than silently producing an object with no default.
// resolveClassDefaultMember validates member-scoped VB_UserMemId attributes
// before exposing a default member. Invalid metadata must fail class
// registration rather than silently producing an object with no default.
func resolveClassDefaultMember(className string, attributes []*ast.Attribute, procedures map[string][]*ast.ProcedureDeclaration) (string, error) {
	const suffix = ".VB_UserMemId"
	defaultMember := ""
	seenDefaultAttribute := false
	for _, attribute := range attributes {
		if attribute == nil {
			continue
		}
		name := strings.TrimSpace(attribute.Name)
		if len(name) <= len(suffix) || !strings.EqualFold(name[len(name)-len(suffix):], suffix) {
			continue
		}
		memberName := strings.TrimSpace(name[:len(name)-len(suffix)])
		if memberName == "" || attribute.Value == nil {
			return "", fmt.Errorf("%w: invalid VB_UserMemId attribute in class %s", ErrUnsupportedStatement, className)
		}
		number, numeric := attributeNumber(attribute.Value)
		if !numeric {
			return "", fmt.Errorf("%w: %s.VB_UserMemId must have an integer literal value", ErrUnsupportedStatement, memberName)
		}
		if number != 0 {
			continue
		}
		if seenDefaultAttribute {
			return "", fmt.Errorf("%w: duplicate or multiple default member attributes in class %s", ErrUnsupportedStatement, className)
		}
		seenDefaultAttribute = true
		declarations := procedures[normalizeIdentifier(memberName)]
		if len(declarations) == 0 {
			return "", fmt.Errorf("%w: default member %s.%s is not declared", ErrUnsupportedStatement, className, memberName)
		}
		publicGetterCount := 0
		publicSetterCount := 0
		declaredGetterCount := 0
		for _, declaration := range declarations {
			if declaration == nil {
				continue
			}
			switch declaration.Kind {
			case ast.FunctionProcedure, ast.PropertyGetProcedure:
				declaredGetterCount++
				if declaration.Access != ast.PrivateAccess {
					publicGetterCount++
				}
			case ast.PropertyLetProcedure, ast.PropertySetProcedure:
				if declaration.Access != ast.PrivateAccess {
					publicSetterCount++
				}
			}
		}
		// A setter-only default member is valid. A private getter, however,
		// cannot be made into a public default getter merely by adding a
		// public setter with the same member name.
		if publicGetterCount == 0 && (publicSetterCount == 0 || declaredGetterCount != 0) {
			return "", fmt.Errorf("%w: default member %s.%s has no publicly callable Property Get, Function, Property Let or Property Set", ErrUnsupportedStatement, className, memberName)
		}
		if publicGetterCount > 1 {
			return "", fmt.Errorf("%w: default member %s.%s resolves to multiple public Property Get or Function procedures", ErrUnsupportedStatement, className, memberName)
		}
		defaultMember = memberName
	}
	return defaultMember, nil
}
func validateInterfaceImplementation(className string, implementation, contract *classDefinition) error {
	for _, declarations := range contract.procedures {
		for _, required := range declarations {
			if required == nil || (required.Access != ast.PublicAccess && required.Access != ast.DefaultAccess && required.Access != ast.GlobalAccess) {
				continue
			}
			memberName := "_" + contract.module.Name + "_" + required.Name
			var actual *ast.ProcedureDeclaration
			for _, candidate := range implementation.procedures[normalizeIdentifier(memberName)] {
				if candidate.Kind == required.Kind {
					actual = candidate
					break
				}
			}
			if actual == nil || actual.Access != ast.PrivateAccess || !sameProcedureSignature(required, actual) {
				return fmt.Errorf("%w: %s must provide %s as a Private member with a compatible signature", ErrInvalidInterfaceImplementation, className, memberName)
			}
		}
	}
	return nil
}

// validatePropertyAccessorContracts verifies that the accessor set for a
// property describes one coherent value type and one shared index signature.
// A setter's final parameter is the assigned value; preceding parameters are
// the same index parameters accepted by Property Get.
func validatePropertyAccessorContracts(context *EvaluationContext, contract *classDefinition) error {
	if contract == nil {
		return nil
	}
	for propertyName, declarations := range contract.procedures {
		var getters []*ast.ProcedureDeclaration
		var setters []*ast.ProcedureDeclaration
		for _, procedure := range declarations {
			if procedure == nil {
				continue
			}
			switch procedure.Kind {
			case ast.PropertyGetProcedure:
				getters = append(getters, procedure)
				if _, _, err := validateProcedureParameters(procedure.Parameters, true); err != nil {
					return fmt.Errorf("property %s getter signature: %w", propertyName, err)
				}
				for index, parameter := range procedure.Parameters {
					if parameter == nil {
						return fmt.Errorf("property %s getter parameter %d is nil", propertyName, index+1)
					}
					// Property Get follows ordinary procedure parameter rules:
					// Optional index parameters are valid, and ParamArray may
					// appear only in the final position.
					if parameter.ParamArray && index != len(procedure.Parameters)-1 {
						return fmt.Errorf("property %s getter ParamArray must be the final parameter", propertyName)
					}
				}
			case ast.PropertyLetProcedure, ast.PropertySetProcedure:
				setters = append(setters, procedure)
			}
		}
		// Validate every setter, including Private implementation members. Invalid
		// declarations must not become latent runtime failures just because the
		// accessor is not part of the class's public interface.
		for _, setter := range setters {
			if len(setter.Parameters) == 0 {
				return fmt.Errorf("property %s setter must declare a value parameter", propertyName)
			}
			if _, _, err := validatePropertySetterSignature(setter); err != nil {
				return fmt.Errorf("property %s setter signature: %w", propertyName, err)
			}
			for index, parameter := range setter.Parameters {
				if parameter == nil {
					return fmt.Errorf("property %s setter parameter %d is nil", propertyName, index+1)
				}
				// Optional index parameters are valid. The final setter
				// parameter is the assigned value and must remain required;
				// ParamArray cannot occupy an index or value slot.
				if parameter.ParamArray {
					return fmt.Errorf("property %s setter parameters cannot be ParamArray", propertyName)
				}
				if index == len(setter.Parameters)-1 && parameter.Optional {
					return fmt.Errorf("property %s setter value parameter cannot be Optional", propertyName)
				}
			}
			// Validate the assigned value type for every accessor, including
			// Private setters. Private members are still executable class code
			// and must not defer an invalid Property Set declaration to runtime.
			valueParameter := setter.Parameters[len(setter.Parameters)-1]
			if setter.Kind == ast.PropertySetProcedure && !isPropertySetReferenceType(valueParameter.Type, context, contract.module) {
				return fmt.Errorf("property %s Property Set value parameter must be Object, Variant, or a class type", propertyName)
			}
		}
		// Property Let and Property Set may coexist for scalar and object values,
		// but they must address the same indexed member.
		if len(setters) > 1 {
			baseline := setters[0]
			for _, setter := range setters[1:] {
				if len(setter.Parameters) != len(baseline.Parameters) {
					return fmt.Errorf("property %s Let/Set index parameter counts differ", propertyName)
				}
				for i := 0; i < len(setter.Parameters)-1; i++ {
					if !samePropertyIndexParameter(baseline.Parameters[i], setter.Parameters[i]) {
						return fmt.Errorf("property %s Let/Set index parameter %d differs", propertyName, i+1)
					}
				}
			}
		}
		// VBA requires the signatures of all declarations sharing a property
		// name to agree, regardless of Public, Private, or Friend visibility.
		// Restricting this check to public accessors lets invalid private
		// implementations escape class-registration validation.
		for _, setter := range setters {
			valueParameter := setter.Parameters[len(setter.Parameters)-1]
			for _, getter := range getters {
				// A getter that declares no index parameters exposes one plain
				// value slot, so there is nothing to align the setter's own
				// index parameters against. The setter may still declare
				// (trailing Optional) index parameters for the write path.
				if len(getter.Parameters) > 0 && len(setter.Parameters) != len(getter.Parameters)+1 {
					return fmt.Errorf("property %s getter/setter index parameter counts differ", propertyName)
				}
				for i := range getter.Parameters {
					if i >= len(setter.Parameters) {
						break
					}
					if !samePropertyIndexParameter(getter.Parameters[i], setter.Parameters[i]) {
						return fmt.Errorf("property %s getter/setter index parameter %d differs", propertyName, i+1)
					}
				}
				switch setter.Kind {
				case ast.PropertyLetProcedure:
					if !samePropertyValueType(getter.ReturnType, valueParameter.Type) {
						return fmt.Errorf("property %s getter return type differs from Property Let value type", propertyName)
					}
				case ast.PropertySetProcedure:
					getterIsVariant := getter.ReturnType != nil && (getter.ReturnType.IsVariant || strings.EqualFold(getter.ReturnType.Name, "Variant"))
					setterIsVariant := valueParameter.Type != nil && (valueParameter.Type.IsVariant || strings.EqualFold(valueParameter.Type.Name, "Variant"))
					getterIsObjectValue := getterIsVariant || isPropertySetReferenceType(getter.ReturnType, context, contract.module)
					if !getterIsObjectValue {
						return fmt.Errorf("property %s getter return type is not compatible with Property Set", propertyName)
					}
					if !getterIsVariant && !setterIsVariant && !sameTypeReference(getter.ReturnType, valueParameter.Type) {
						return fmt.Errorf("property %s getter return type differs from Property Set value type", propertyName)
					}
				}
			}
		}
	}
	return nil
}

// validateEnumDeclarations enforces the module-level symbol rules for Enum
// types and their members before a module or class is published.
func validateEnumDeclarations(module *ast.Module) error {
	if module == nil {
		return nil
	}
	typeNames := make(map[string]string)
	memberNames := make(map[string]string)
	for _, declaration := range module.Declarations {
		if item, ok := declaration.(*ast.UserTypeDeclaration); ok && item != nil {
			key := normalizeIdentifier(item.Name)
			if key != "" {
				typeNames[key] = item.Name
			}
		}
	}
	for _, declaration := range module.Declarations {
		enum, ok := declaration.(*ast.EnumDeclaration)
		if !ok || enum == nil {
			continue
		}
		key := normalizeIdentifier(enum.Name)
		if key == "" {
			return fmt.Errorf("Enum declaration name cannot be empty")
		}
		if previous, exists := typeNames[key]; exists {
			return fmt.Errorf("Enum %q conflicts with type %q or another Enum declaration", enum.Name, previous)
		}
		typeNames[key] = enum.Name
	}
	for _, declaration := range module.Declarations {
		enum, ok := declaration.(*ast.EnumDeclaration)
		if !ok || enum == nil {
			continue
		}
		localMembers := make(map[string]string, len(enum.Members))
		for index, member := range enum.Members {
			if member == nil || strings.TrimSpace(member.Name) == "" {
				return fmt.Errorf("Enum %s member %d has no name", enum.Name, index+1)
			}
			key := normalizeIdentifier(member.Name)
			if previous, exists := localMembers[key]; exists {
				return fmt.Errorf("Enum %s contains duplicate member %q (already declared as %q)", enum.Name, member.Name, previous)
			}
			localMembers[key] = member.Name
			if previous, exists := memberNames[key]; exists {
				return fmt.Errorf("Enum member %q conflicts with member %q in another Enum", member.Name, previous)
			}
			memberNames[key] = member.Name
		}
	}
	for _, declaration := range module.Declarations {
		switch item := declaration.(type) {
		case *ast.VariableDeclaration:
			if item == nil {
				continue
			}
			for _, variable := range item.Variables {
				if variable == nil {
					continue
				}
				if member, exists := memberNames[normalizeIdentifier(variable.Name)]; exists {
					return fmt.Errorf("module variable %q conflicts with Enum member %q", variable.Name, member)
				}
			}
		case *ast.ConstantDeclaration:
			if item != nil {
				if member, exists := memberNames[normalizeIdentifier(item.Name)]; exists {
					return fmt.Errorf("module constant %q conflicts with Enum member %q", item.Name, member)
				}
			}
		case *ast.ProcedureDeclaration:
			if item != nil {
				if member, exists := memberNames[normalizeIdentifier(item.Name)]; exists {
					return fmt.Errorf("procedure %q conflicts with Enum member %q", item.Name, member)
				}
			}
		case *ast.EventDeclaration:
			if item != nil {
				if member, exists := memberNames[normalizeIdentifier(item.Name)]; exists {
					return fmt.Errorf("event %q conflicts with Enum member %q", item.Name, member)
				}
			}
		case *ast.ExternalDeclaration:
			if item != nil {
				if member, exists := memberNames[normalizeIdentifier(item.Name)]; exists {
					return fmt.Errorf("external procedure %q conflicts with Enum member %q", item.Name, member)
				}
			}
		}
	}
	return nil
}

func validateClassFieldTypes(module *ast.Module, context *EvaluationContext) error {
	if module == nil {
		return nil
	}
	seen := make(map[string]string)
	procedureNames := make(map[string]bool)
	for _, declaration := range module.Declarations {
		procedure, ok := declaration.(*ast.ProcedureDeclaration)
		if ok && procedure != nil {
			procedureNames[normalizeIdentifier(procedure.Name)] = true
		}
	}
	for _, declaration := range module.Declarations {
		variables, ok := declaration.(*ast.VariableDeclaration)
		if !ok || variables == nil {
			continue
		}
		for _, field := range variables.Variables {
			if field == nil {
				continue
			}
			fieldKey := normalizeIdentifier(field.Name)
			if fieldKey == "" {
				return fmt.Errorf("class field name cannot be empty")
			}
			if previous, exists := seen[fieldKey]; exists {
				return fmt.Errorf("duplicate class field %q (already declared as %q)", field.Name, previous)
			}
			seen[fieldKey] = field.Name
			if procedureNames[fieldKey] {
				return fmt.Errorf("class field %s conflicts with a procedure or property member of the same name", field.Name)
			}
			if variables.IsWithEvents && len(field.Dimensions) > 0 {
				return fmt.Errorf("WithEvents field %s cannot be an array", field.Name)
			}
			if field.IsAsNew && len(field.Dimensions) > 0 {
				return fmt.Errorf("As New field %s cannot be an array", field.Name)
			}
			if field.Type == nil {
				if variables.IsWithEvents || field.IsAsNew {
					return fmt.Errorf("field %s requires an explicit class type", field.Name)
				}
				continue // An omitted As clause is Variant.
			}
			kind := resolveVBATypeKind(field.Type, context, module)
			if kind == vbaTypeUnknown {
				return fmt.Errorf("field %s references unknown or unavailable type %q", field.Name, field.Type.Name)
			}
			if variables.IsWithEvents && kind != vbaTypeClass && kind != vbaTypeObject {
				return fmt.Errorf("WithEvents field %s must use Object or a registered class type, not %q", field.Name, field.Type.Name)
			}
			if field.IsAsNew && kind != vbaTypeClass {
				return fmt.Errorf("As New field %s must use a registered class type, not %q", field.Name, field.Type.Name)
			}
		}
	}
	return nil
}

// resolvedVBATypeKind is the interpreter's normalized declaration category.
// Keeping this classification in one place prevents declaration validators
// from treating every unknown identifier as an object type.
type resolvedVBATypeKind uint8

const (
	vbaTypeUnknown resolvedVBATypeKind = iota
	vbaTypeIntrinsic
	vbaTypeObject
	vbaTypeClass
	vbaTypeUDT
	vbaTypeEnum
)

func resolveVBATypeKind(valueType *ast.TypeReference, context *EvaluationContext, module *ast.Module) resolvedVBATypeKind {
	if valueType == nil {
		return vbaTypeUnknown
	}
	if valueType.IsObject || strings.EqualFold(valueType.Name, "Object") {
		return vbaTypeObject
	}
	if valueType.IsVariant || strings.EqualFold(valueType.Name, "Variant") {
		return vbaTypeIntrinsic
	}
	name := normalizeIdentifier(valueType.Name)
	if name == "" {
		return vbaTypeUnknown
	}
	switch strings.ToLower(strings.TrimSpace(valueType.Name)) {
	case "byte", "boolean", "integer", "long", "longlong", "longptr",
		"single", "double", "currency", "decimal", "date", "string",
		"error", "void":
		return vbaTypeIntrinsic
	}
	// A declaration in the current module has lexical precedence over the
	// project-wide Public UDT registry. In particular, a Private UDT or Enum
	// may intentionally shadow an imported Public type of the same name.
	if module != nil {
		for _, declaration := range module.Declarations {
			switch declared := declaration.(type) {
			case *ast.UserTypeDeclaration:
				if declared != nil && normalizeIdentifier(declared.Name) == name {
					return vbaTypeUDT
				}
			case *ast.EnumDeclaration:
				if declared != nil && normalizeIdentifier(declared.Name) == name {
					return vbaTypeEnum
				}
			}
		}
	}
	if context != nil && context.userTypes[name] != nil {
		return vbaTypeUDT
	}
	if hasVisibleEnumType(context, module, name, make(map[*EvaluationContext]bool)) {
		return vbaTypeEnum
	}
	if context != nil {
		if _, exists := context.externalObjectTypes[name]; exists {
			// Imported Automation interfaces and dispatch types are legal
			// declared object-reference types even though they are not VBA
			// class modules and cannot be instantiated with As New.
			return vbaTypeObject
		}
		if context.classes[name] != nil || context.objectFactories[name] != nil {
			return vbaTypeClass
		}
	}
	if module != nil && normalizeIdentifier(module.Name) == name {
		return vbaTypeClass
	}
	return vbaTypeUnknown
}

// isPropertySetReferenceType is intentionally a small policy layer over the
// shared type classifier: Property Set accepts object references, not scalar,
// UDT, Enum, or unresolved names.
func isPropertySetReferenceType(valueType *ast.TypeReference, context *EvaluationContext, module *ast.Module) bool {
	if valueType == nil {
		return false
	}
	// Variant is explicitly allowed: the error message promises it, and a
	// Variant setter can legally accept Nothing or any object reference.
	if valueType.IsVariant || strings.EqualFold(valueType.Name, "Variant") {
		return true
	}
	kind := resolveVBATypeKind(valueType, context, module)
	return kind == vbaTypeObject || kind == vbaTypeClass
}

func hasVisibleEnumType(context *EvaluationContext, currentModule *ast.Module, typeName string, visited map[*EvaluationContext]bool) bool {
	if context == nil || visited[context] {
		return false
	}
	visited[context] = true
	checkModule := func(candidate *ast.Module, local bool) bool {
		if candidate == nil {
			return false
		}
		for _, declaration := range candidate.Declarations {
			enum, ok := declaration.(*ast.EnumDeclaration)
			if !ok || enum == nil || normalizeIdentifier(enum.Name) != typeName {
				continue
			}
			if local {
				return true
			}
			access := semantic.EffectiveAccess(candidate.Kind, enum)
			if access == ast.PublicAccess || access == ast.GlobalAccess {
				return true
			}
		}
		return false
	}
	if checkModule(currentModule, true) {
		return true
	}
	for _, state := range context.modules {
		if state != nil && checkModule(state.module, state.module == currentModule) {
			return true
		}
	}
	for _, class := range context.classes {
		if class != nil && checkModule(class.module, class.module == currentModule) {
			return true
		}
	}
	for _, imported := range context.referencedEnums {
		if imported != nil && checkModule(imported.module, false) {
			return true
		}
	}
	for _, referenced := range context.projectReferences {
		if hasVisibleEnumType(referenced, nil, typeName, visited) {
			return true
		}
	}
	return false
}

func samePropertyIndexParameter(left, right *ast.Parameter) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	// Index parameter names are not part of the contract: VBA binds public
	// indexed property arguments by position, and the LValue preflight
	// (validateIndexedPropertyAccessorSignatures) is what reports a name
	// difference to the caller. Registration only has to prove the accessors
	// describe the same storage slot.
	return left.Passing == right.Passing &&
		left.Optional == right.Optional &&
		left.ParamArray == right.ParamArray &&
		left.IsArray == right.IsArray &&
		len(left.Dimensions) == len(right.Dimensions) &&
		sameArrayBounds(left.Dimensions, right.Dimensions) &&
		sameExpression(left.Default, right.Default) &&
		sameTypeReference(left.Type, right.Type)
}

func sameProcedureSignature(required, actual *ast.ProcedureDeclaration) bool {
	if required == nil || actual == nil || required.Kind != actual.Kind || len(required.Parameters) != len(actual.Parameters) {
		return false
	}
	if !sameTypeReference(required.ReturnType, actual.ReturnType) {
		return false
	}
	for i := range required.Parameters {
		left, right := required.Parameters[i], actual.Parameters[i]
		if left == nil || right == nil ||
			left.Passing != right.Passing ||
			left.Optional != right.Optional ||
			left.ParamArray != right.ParamArray ||
			left.IsArray != right.IsArray ||
			len(left.Dimensions) != len(right.Dimensions) ||
			!sameArrayBounds(left.Dimensions, right.Dimensions) ||
			!sameExpression(left.Default, right.Default) ||
			!sameTypeReference(left.Type, right.Type) {
			return false
		}
	}
	return true
}

// samePropertyValueType compares the declared types of a Property Let value
// parameter and its matching getter return type. A fixed-length String value
// parameter is assignment-compatible with a plain String property: the fixed
// width only constrains how the incoming value is coerced, not the property's
// type identity.
func samePropertyValueType(getter, setter *ast.TypeReference) bool {
	if getter == nil || setter == nil {
		return getter == nil && setter == nil
	}
	if strings.EqualFold(getter.Name, "String") && strings.EqualFold(setter.Name, "String") {
		return true
	}
	return sameTypeReference(getter, setter)
}

func sameTypeReference(left, right *ast.TypeReference) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	if !strings.EqualFold(left.Name, right.Name) ||
		!strings.EqualFold(left.ModuleName, right.ModuleName) ||
		left.IsObject != right.IsObject ||
		left.IsVariant != right.IsVariant ||
		!sameExpression(left.FixedLength, right.FixedLength) ||
		len(left.ProjectAliases) != len(right.ProjectAliases) {
		return false
	}
	for i := range left.ProjectAliases {
		if !strings.EqualFold(left.ProjectAliases[i], right.ProjectAliases[i]) {
			return false
		}
	}
	return true
}

func sameArrayBounds(left, right []*ast.ArrayBound) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] == nil || right[i] == nil {
			if left[i] != right[i] {
				return false
			}
			continue
		}
		if !sameExpression(left[i].Lower, right[i].Lower) || !sameExpression(left[i].Upper, right[i].Upper) {
			return false
		}
	}
	return true
}

// sameExpression compares the declaration-time expression forms used by
// interface signatures. Source spans are intentionally ignored.
func sameExpression(left, right ast.Expression) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	switch l := left.(type) {
	case *ast.LiteralExpression:
		r, ok := right.(*ast.LiteralExpression)
		if !ok || l.Token.Kind != r.Token.Kind {
			return false
		}
		// VBA identifiers and keywords are case-insensitive, but string and
		// date literal contents are values and must retain their exact spelling.
		if l.Token.Kind == token.Keyword {
			return strings.EqualFold(l.Token.Lexeme, r.Token.Lexeme)
		}
		return l.Token.Lexeme == r.Token.Lexeme
	case *ast.IdentifierExpression:
		r, ok := right.(*ast.IdentifierExpression)
		return ok && strings.EqualFold(l.Name, r.Name)
	case *ast.UnaryExpression:
		r, ok := right.(*ast.UnaryExpression)
		return ok && l.Operator.Kind == r.Operator.Kind && strings.EqualFold(l.Operator.Lexeme, r.Operator.Lexeme) && sameExpression(l.Operand, r.Operand)
	case *ast.BinaryExpression:
		r, ok := right.(*ast.BinaryExpression)
		return ok && l.Operator.Kind == r.Operator.Kind && strings.EqualFold(l.Operator.Lexeme, r.Operator.Lexeme) && sameExpression(l.Left, r.Left) && sameExpression(l.Right, r.Right)
	case *ast.ParenthesizedExpression:
		r, ok := right.(*ast.ParenthesizedExpression)
		return ok && sameExpression(l.Inner, r.Inner)
	case *ast.CallExpression:
		r, ok := right.(*ast.CallExpression)
		if !ok || !sameExpression(l.Callee, r.Callee) || len(l.Arguments) != len(r.Arguments) {
			return false
		}
		for i := range l.Arguments {
			leftArg, rightArg := l.Arguments[i], r.Arguments[i]
			if leftArg == nil || rightArg == nil {
				if leftArg != rightArg {
					return false
				}
				continue
			}
			if !strings.EqualFold(leftArg.Name, rightArg.Name) || !sameExpression(leftArg.Value, rightArg.Value) {
				return false
			}
		}
		return true
	case *ast.MemberExpression:
		r, ok := right.(*ast.MemberExpression)
		return ok && strings.EqualFold(l.Name, r.Name) && sameExpression(l.Receiver, r.Receiver)
	case *ast.IndexExpression:
		r, ok := right.(*ast.IndexExpression)
		if !ok || !sameExpression(l.Target, r.Target) || len(l.Indices) != len(r.Indices) {
			return false
		}
		for i := range l.Indices {
			if !sameExpression(l.Indices[i], r.Indices[i]) {
				return false
			}
		}
		return true
	case *ast.NewExpression:
		r, ok := right.(*ast.NewExpression)
		return ok && strings.EqualFold(l.TypeName, r.TypeName)
	case *ast.MissingExpression:
		_, ok := right.(*ast.MissingExpression)
		return ok
	case *ast.CaseTestExpression:
		r, ok := right.(*ast.CaseTestExpression)
		return ok && l.Kind == r.Kind && l.Operator.Kind == r.Operator.Kind &&
			strings.EqualFold(l.Operator.Lexeme, r.Operator.Lexeme) &&
			sameExpression(l.Value, r.Value) && sameExpression(l.Upper, r.Upper)
	default:
		return false
	}
}

// validateClassLifecycleProcedures checks reserved lifecycle members at class
// registration time. A malformed declaration must not silently turn lifecycle
// callbacks into ordinary, never-invoked members.
func validateClassLifecycleProcedures(definition *classDefinition) error {
	if definition == nil {
		return nil
	}
	for _, lifecycleName := range []string{"Class_Initialize", "Class_Terminate"} {
		declarations := definition.procedures[normalizeIdentifier(lifecycleName)]
		if len(declarations) == 0 {
			continue
		}
		if len(declarations) != 1 {
			return fmt.Errorf("%s must be declared exactly once", lifecycleName)
		}
		procedure := declarations[0]
		if procedure == nil || procedure.Kind != ast.SubProcedure {
			return fmt.Errorf("%s must be a Sub procedure", lifecycleName)
		}
		if len(procedure.Parameters) != 0 {
			return fmt.Errorf("%s must not declare parameters", lifecycleName)
		}
		if procedure.ReturnType != nil {
			return fmt.Errorf("%s cannot declare a return type", lifecycleName)
		}
	}
	return nil
}

func (o *classInstance) VBATypeName() string {
	if o == nil || o.class == nil || o.class.module == nil {
		return ""
	}
	return o.class.module.Name
}

// VBATypeIdentity exposes the owning project and class name as a stable
// runtime type identity. It is intentionally separate from VBATypeName,
// which remains the user-visible, project-local VBA class name.
func (o *classInstance) VBATypeIdentity() string {
	if o == nil || o.class == nil || o.class.module == nil {
		return ""
	}
	return classDefinitionIdentityKey(o.class.projectIdentity, o.class.module.Name)
}

func (o *classInstance) VBAProjectIdentity() string {
	if o == nil || o.class == nil {
		return ""
	}
	return o.class.projectIdentity
}

func (o *classInstance) ImplementsVBAType(name string) bool {
	if o == nil || o.class == nil {
		return false
	}
	for _, implemented := range o.class.implements {
		if strings.EqualFold(implemented, name) {
			return true
		}
	}
	return false
}

// ImplementsVBATypeIdentity checks the declaring project's canonical
// interface identity, not merely its project-local VBA name.
func (o *classInstance) ImplementsVBATypeIdentity(identity string) bool {
	if o == nil || o.class == nil || strings.TrimSpace(identity) == "" {
		return false
	}
	for _, implemented := range o.class.implementsIdentities {
		if implemented == identity {
			return true
		}
	}
	return false
}

// classDefinitionIdentityKey creates a stable, case-insensitive key for a
// Class declaration in its owning VBA project.
func classDefinitionIdentityKey(projectIdentity, className string) string {
	return strings.TrimSpace(projectIdentity) + "::" + normalizeIdentifier(className)
}

// resolveImplementedInterface resolves a local interface name or a
// project-qualified alias path such as BridgeAlias.OwnerAlias.IReader.
func (c *EvaluationContext) resolveImplementedInterface(reference string) (*classDefinition, error) {
	if c == nil {
		return nil, ErrInvalidInterfaceImplementation
	}
	parts := strings.Split(strings.TrimSpace(reference), ".")
	if len(parts) == 0 || parts[len(parts)-1] == "" {
		return nil, ErrInvalidInterfaceImplementation
	}
	name := normalizeIdentifier(parts[len(parts)-1])
	var target *EvaluationContext
	if len(parts) == 1 {
		target = c
	} else {
		var err error
		target, err = c.resolveReferencedProjectPath(parts[:len(parts)-1])
		if err != nil {
			return nil, fmt.Errorf("%w: resolve Implements reference %s: %w", ErrInvalidInterfaceImplementation, reference, err)
		}
	}
	// Registration holds the caller's registry lock while resolving local
	// Implements dependencies. Avoid recursively locking the same mutex, but
	// synchronize cross-project reads with the target registry's publisher.
	var contract *classDefinition
	if target == c {
		contract = target.classes[name]
	} else {
		// The current context's registration lock is already held by the
		// caller. Never block while acquiring a second context's registration
		// lock: two projects registering cross-project Implements dependencies
		// in opposite directions would otherwise deadlock. A busy target is a
		// retryable registration conflict rather than an unsafe map read.
		if !target.classRegistrationMu.TryLock() {
			return nil, fmt.Errorf("%w: %w; retry registration", ErrInvalidInterfaceImplementation, ErrClassRegistryBusy)
		}
		contract = target.classes[name]
		target.classRegistrationMu.Unlock()
	}
	if contract == nil || contract.module == nil || contract.module.Kind != ast.ClassModule {
		return nil, fmt.Errorf("%w: interface Class %s is not registered in the referenced project", ErrInvalidInterfaceImplementation, reference)
	}
	return contract, nil
}

// RegisterClassModuleWithIdentity registers a Class Module under an explicit
// owning project identity. The identity index permits equal VBA class names in
// distinct projects, while the legacy name index remains first-registration
// stable for callers that do not carry semantic project identity.
func (c *EvaluationContext) RegisterClassModuleWithIdentity(projectIdentity string, module *ast.Module) error {
	if c == nil || strings.TrimSpace(projectIdentity) == "" {
		return fmt.Errorf("%w: Class registration requires a project identity", ErrUnsupportedStatement)
	}
	release, err := c.beginOperation()
	if err != nil {
		return err
	}
	defer release()
	c.classRegistrationMu.Lock()
	defer c.classRegistrationMu.Unlock()
	return c.registerClassModuleWithIdentity(module, projectIdentity)
}

// ClassDefinitionByIdentity returns the registered Class definition for an
// exact project identity and class name. It never falls back to a name-only
// match, which is important when resolving referenced projects.
func (c *EvaluationContext) ClassDefinitionByIdentity(projectIdentity, className string) (*ast.Module, bool) {
	if c == nil || strings.TrimSpace(projectIdentity) == "" || strings.TrimSpace(className) == "" {
		return nil, false
	}
	c.classRegistrationMu.Lock()
	definition := c.classesByIdentity[classDefinitionIdentityKey(projectIdentity, className)]
	c.classRegistrationMu.Unlock()
	if definition == nil || definition.module == nil {
		return nil, false
	}
	return definition.module, true
}

// NewClassInstanceByIdentity constructs a Class only when the exact owning
// project identity is registered. This explicit entry point is the safe
// foundation for semantic-bound New expressions and Host Adapters.
func (c *EvaluationContext) NewClassInstanceByIdentity(projectIdentity, className string) (runtime.Variant, error) {
	if c == nil || strings.TrimSpace(projectIdentity) == "" || strings.TrimSpace(className) == "" {
		return runtime.Variant{}, fmt.Errorf("%w: Class construction requires project identity and class name", ErrUnsupportedStatement)
	}
	c.classRegistrationMu.Lock()
	definition := c.classesByIdentity[classDefinitionIdentityKey(projectIdentity, className)]
	c.classRegistrationMu.Unlock()
	if definition == nil {
		return runtime.Variant{}, fmt.Errorf("%w: class %s in project %s", ErrUnknownProcedure, className, projectIdentity)
	}
	return c.newClassInstanceDefinition(definition)
}

func (c *EvaluationContext) newClassInstance(name string) (runtime.Variant, error) {
	if c == nil {
		return runtime.Variant{}, fmt.Errorf("%w: nil evaluation context", ErrUnsupportedStatement)
	}
	c.classRegistrationMu.Lock()
	definition, ok := c.classes[normalizeIdentifier(name)]
	c.classRegistrationMu.Unlock()
	if !ok {
		return runtime.Variant{}, fmt.Errorf("%w: class %s", ErrUnknownProcedure, name)
	}
	return c.newClassInstanceDefinition(definition)
}

// newClassInstanceDefinition constructs directly from a resolved Class
// definition. Identity-qualified construction must not fall back through the
// legacy name index after resolving the exact project-owned declaration.
func (c *EvaluationContext) newClassInstanceDefinition(definition *classDefinition) (result runtime.Variant, resultErr error) {
	if c == nil || definition == nil || definition.module == nil {
		return runtime.Variant{}, fmt.Errorf("%w: invalid Class definition", ErrUnsupportedStatement)
	}
	release, err := c.beginOperation()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer release()
	if c.closingState.Load() || c.closedState.Load() {
		return runtime.Variant{}, ErrEvaluationContextClosed
	}
	if err := c.ensureOpen(); err != nil {
		return runtime.Variant{}, err
	}
	name := definition.module.Name
	instance := &classInstance{
		context:              c,
		class:                definition,
		fields:               NewChildEnvironment(c.projectEnvironment()),
		staticLocals:         make(map[string]*Environment),
		listeners:            make(map[string]map[uint64]EventHandler),
		withEventsUnsubs:     make(map[string][]func()),
		withEventsGeneration: make(map[string]uint64),
	}
	instance.fields.cleanupTokenMu.Lock()
	instance.fields.ownerContext = c
	instance.fields.cleanupTokenMu.Unlock()
	if err := c.registerClassInstanceCleanup(instance); err != nil {
		return runtime.Variant{}, fmt.Errorf("register Class instance cleanup dependency: %w", err)
	}
	c.registerClassInstance(instance)
	previousVariables, previousOptions := c.Variables, c.Options
	c.Variables, c.Options = instance.fields, definition.options
	constructed := false
	defer func() {
		c.Variables, c.Options = previousVariables, previousOptions
		if !constructed {
			// Constructor rollback has a distinct cleanup policy: attempt
			// independent field owners even when a procedure Static scope fails.
			instance.constructorRollback = true
			// Field declaration and Class_Initialize can fail after the
			// instance has acquired owned references or event subscriptions.
			// Preserve cleanup failures alongside the construction failure so
			// callers can diagnose and retry the retained Context obligation.
			if cleanupErr := invokeContextCleanup(instance, func(instance *classInstance) error {
				return instance.finishDispose()
			}); cleanupErr != nil {
				// Constructor rollback is a host-callback boundary just like
				// context teardown. A panic while detaching events or releasing
				// an owned object must become a retained cleanup error rather
				// than escaping this defer and masking the construction failure.
				// The instance stays registered until a later Close can retry it.
				resultErr = errors.Join(resultErr,
					fmt.Errorf("cleanup failed construction of %s: %w", name, cleanupErr))
			}
		}
	}()
	for _, field := range definition.fields {
		if field == nil {
			continue
		}
		if field.IsAsNew {
			if field.IsArray || len(field.Dimensions) > 0 {
				return runtime.Variant{}, fmt.Errorf("%w: As New class field %s cannot be an array", ErrUnsupportedStatement, field.Name)
			}
			if err := c.declareAsNew(instance.fields, field); err != nil {
				return runtime.Variant{}, err
			}
			continue
		}
		initial, kind, typed, err := c.variableDefaultForType(field.Type, make(map[string]bool))
		if err != nil {
			return runtime.Variant{}, err
		}
		isArray := field.IsArray || len(field.Dimensions) > 0
		if isArray {
			arrayElementInitial := initial.Clone()
			if enumType, enumIdentity := c.declaredEnumType(field.Type); enumType != "" && arrayElementInitial.Kind() == runtime.LongKind {
				arrayElementInitial, err = arrayElementInitial.WithEnumType(enumType, enumIdentity)
				if err != nil {
					return runtime.Variant{}, fmt.Errorf("declare class Enum array %s: %w", field.Name, err)
				}
			}
			arrayValue := runtime.UnallocatedArrayWithDefault(arrayElementInitial)
			fixed := hasDeclaredArrayBounds(field.Dimensions)
			if fixed {
				bounds, boundsErr := c.evaluateArrayBounds(field.Dimensions)
				if boundsErr != nil {
					return runtime.Variant{}, fmt.Errorf("declare class array %s: %w", field.Name, boundsErr)
				}
				arrayValue, err = runtime.ArrayWithBounds(bounds, arrayElementInitial)
				if err != nil {
					return runtime.Variant{}, err
				}
			}
			err = instance.fields.Declare(field.Name, arrayValue, false)
			if err == nil {
				var cell *variable
				cell, err = instance.fields.findVariable(field.Name)
				if err == nil {
					cell.arrayFixed = fixed
					cell.arrayDeclared = true
					cell.arrayElementDefault = arrayElementInitial.Clone()
					cell.arrayElementObjectType = c.declaredObjectType(field.Type)
					cell.arrayElementObjectIdentity = c.declaredObjectIdentity(field.Type)
					if enumType, enumIdentity := c.declaredEnumType(field.Type); enumType != "" {
						cell.declaredEnumType = enumType
						cell.declaredEnumIdentity = enumIdentity
					}
					if length, fixedLength, lengthErr := fixedStringLength(field.Type); lengthErr != nil {
						return runtime.Variant{}, fmt.Errorf("declare class array %s: %w", field.Name, lengthErr)
					} else if fixedLength {
						cell.arrayElementFixedStringLength = length
					}
				}
			}
		} else if typed {
			err = instance.fields.DeclareTyped(field.Name, initial, kind, false)
		} else {
			err = instance.fields.Declare(field.Name, initial, false)
		}
		if err != nil {
			return runtime.Variant{}, err
		}
		if objectType := c.declaredObjectType(field.Type); objectType != "" && !isArray {
			storage, storageErr := instance.fields.findVariable(field.Name)
			if storageErr != nil {
				return runtime.Variant{}, storageErr
			}
			storage.declaredObjectType = objectType
			storage.declaredObjectIdentity = c.declaredObjectIdentity(field.Type)
		}
		if udtType := c.declaredUDTType(field.Type); udtType != "" && !isArray {
			storage, storageErr := instance.fields.findVariable(field.Name)
			if storageErr != nil {
				return runtime.Variant{}, storageErr
			}
			storage.declaredUDTType = udtType
			storage.declaredUDTIdentity = c.userTypeIdentity(udtType)
			storage.allowIdentitylessUDT = c.acceptsIdentitylessHostUDT(udtType, storage.declaredUDTIdentity)
		}
		if definition.withEventsFields[normalizeIdentifier(field.Name)] {
			storage, storageErr := instance.fields.findVariable(field.Name)
			if storageErr != nil {
				return runtime.Variant{}, storageErr
			}
			fieldName := field.Name
			instance.fields.values[normalizeIdentifier(field.Name)] = c.attachProxyRevision(&variable{
				name:             fieldName,
				withEventsTarget: storage,
				readValue: func() (runtime.Variant, error) {
					return storage.currentValue()
				},
				writeValue: func(value runtime.Variant, kind ast.AssignmentKind) error {
					return instance.bindWithEvents(fieldName, storage, value, kind)
				},
			})
		}
	}
	if initializer := instance.findProcedure("Class_Initialize", ast.SubProcedure); initializer != nil {
		if len(initializer.Parameters) != 0 {
			return runtime.Variant{}, fmt.Errorf("%w: Class_Initialize must not declare parameters", ErrUnsupportedArgument)
		}
		instance.initializationCleanupMu.Lock()
		instance.initializing = true
		instance.initializationCleanupMu.Unlock()
		restoreInitializingClass := c.pushInitializingClassInstance(instance)
		initializeErr := invokeClassInitialize(func() error {
			defer restoreInitializingClass()
			_, invokeErr := instance.invoke(initializer, nil)
			return invokeErr
		})
		instance.initializationCleanupMu.Lock()
		instance.initializing = false
		instance.initializationCleanupMu.Unlock()
		if initializeErr == nil {
			// Successful construction still closes deferred activations before
			// publishing the instance. Failed initialization leaves them attached
			// for constructor rollback, which drains them before fields.
			initializeErr = instance.cleanupInitializationFrames()
		}
		instance.initializationCleanupMu.Lock()
		initializeErr = errors.Join(initializeErr, instance.initializationCleanupErr)
		instance.initializationCleanupErr = nil
		instance.initializationCleanupMu.Unlock()
		if initializeErr != nil {
			return runtime.Variant{}, fmt.Errorf("%w: Class_Initialize %s: %w", ErrClassInitializeFailed, name, initializeErr)
		}
	}
	instance.initialized = true
	constructed = true
	return runtime.ObjectValue(instance), nil
}

// ErrClassRegistryBusy reports a transient cross-project registration
// conflict. Callers may retry once the referenced project's registration
// transaction has completed.
var ErrClassRegistryBusy = errors.New("VBA class registry is busy")

var ErrClassInstanceReleaseInProgress = errors.New("VBA class instance reference release is already in progress")
var ErrClassInstanceDisposalInProgress = errors.New("VBA class instance disposal is already in progress")
var ErrClassInstanceCallbacksInProgress = errors.New("VBA class instance has active event callbacks")
var ErrClassInstanceInvocationsInProgress = errors.New("VBA class instance has active procedure invocations")
var ErrClassInstanceCleanupPending = errors.New("VBA class instance cleanup remains pending")

type classInstanceReferenceLease struct {
	instance    *classInstance
	mu          sync.Mutex
	decremented bool
	closing     bool
	closed      bool
}

// RetainObjectReference creates one independently releasable reference to
// this VBA object. The object identity itself remains unchanged.
func (o *classInstance) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	if o == nil {
		return nil, ErrEvaluationContextClosed
	}
	o.referenceMu.Lock()
	defer o.referenceMu.Unlock()
	teardownExecution := o.context != nil && o.context.closingState.Load() && o.context.teardownDepth.Load() > 0
	if o.disposed || o.disposing || o.referenceDisposing || o.context == nil || o.context.closedState.Load() ||
		((o.terminating || o.context.closingState.Load()) && !teardownExecution) {
		return nil, ErrEvaluationContextClosed
	}
	o.references++
	return &classInstanceReferenceLease{instance: o}, nil
}

// RetainObjectReferenceFor participates in the receiving Environment's
// owner-token accounting. The token wrapper is installed by the runtime clone
// transaction after this instance has atomically admitted its reference.
func (o *classInstance) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if owner == nil {
		return nil, runtime.ErrObjectReferenceOwnerClosed
	}
	if o == nil || o.context == nil {
		return nil, ErrEvaluationContextClosed
	}
	// Retain and publish the foreign-owner barrier under the same admission
	// lock used by Close. If this retain wins the lock, Close must observe its
	// owner lease and return ErrForeignClassOwnerReferences; if Close wins,
	// the retain is rejected. Counting this short, callback-free operation in
	// activeOperations made a concurrent Close report the generic reentrant
	// error even when the retain had already linearized successfully.
	o.context.operationMu.Lock()
	defer o.context.operationMu.Unlock()
	if o.context.closedState.Load() || o.context.closingState.Load() {
		return nil, ErrEvaluationContextClosed
	}
	lease, err := o.RetainObjectReference()
	if err != nil {
		return nil, err
	}
	// Environments managed by this Context do not pin their own declaring
	// Context: Context.Close disposes those instances before closing its
	// Environments. Every other receiving identity is a foreign owner.
	ownerContext, sameContext := owner.OwnerIdentity().(*EvaluationContext)
	if sameContext && ownerContext == o.context {
		return lease, nil
	}
	o.context.addForeignClassOwner(owner)
	return &foreignClassOwnerLease{context: o.context, owner: owner, lease: lease}, nil
}

func (lease *classInstanceReferenceLease) Close() error {
	if lease == nil || lease.instance == nil {
		return nil
	}
	lease.mu.Lock()
	if lease.closed {
		lease.mu.Unlock()
		return nil
	}
	if lease.closing {
		lease.mu.Unlock()
		return ErrClassInstanceReleaseInProgress
	}
	// Serialize the entire release attempt without holding this mutex while
	// running Class_Terminate or closing fields. Those callbacks may release
	// this same lease; reentrant/concurrent callers receive a stable sentinel
	// instead of entering classInstance.dispose concurrently.
	lease.closing = true
	instance := lease.instance
	shouldDispose := false
	if !lease.decremented {
		instance.referenceMu.Lock()
		if instance.references <= 0 {
			instance.referenceMu.Unlock()
			lease.closing = false
			lease.mu.Unlock()
			return fmt.Errorf("class instance %s reference count underflow", instance.className())
		}
		instance.references--
		lease.decremented = true
		if instance.references == 0 {
			instance.referenceDisposing = true
		}
		// A disposal already in progress owns the teardown. In particular,
		// this is what lets mutually-owned class instances unwind a reference
		// cycle: a nested lease release commits its decrement without trying
		// to recursively enter dispose on the object whose fields are already
		// being closed by the outer disposal.
		shouldDispose = instance.referenceDisposing && !instance.disposing
		instance.referenceMu.Unlock()
	} else {
		instance.referenceMu.Lock()
		shouldDispose = instance.referenceDisposing && instance.references == 0 && !instance.disposing
		instance.referenceMu.Unlock()
	}
	lease.mu.Unlock()

	if shouldDispose {
		if err := instance.dispose(); err != nil {
			lease.mu.Lock()
			lease.closing = false
			lease.mu.Unlock()
			// The reference decrement is committed. Keep the lease retryable so
			// failed Environment cleanup can retry disposal without decrementing
			// the count a second time.
			return err
		}
	}
	lease.mu.Lock()
	lease.closed = true
	lease.closing = false
	lease.mu.Unlock()
	return nil
}

func (o *classInstance) findProcedure(name string, kinds ...ast.ProcedureKind) *ast.ProcedureDeclaration {
	for _, procedure := range o.class.procedures[normalizeIdentifier(name)] {
		for _, kind := range kinds {
			if procedure.Kind == kind {
				return procedure
			}
		}
	}
	return nil
}

// ownsProcedure reports whether the exact declaration belongs to this class.
// Name lookup alone is insufficient because Property Get/Let/Set overloads
// intentionally share one member name.
func (o *classInstance) ownsProcedure(procedure *ast.ProcedureDeclaration) bool {
	if o == nil || o.class == nil || procedure == nil {
		return false
	}
	for _, candidate := range o.class.procedures[normalizeIdentifier(procedure.Name)] {
		if candidate == procedure {
			return true
		}
	}
	return false
}

func (o *classInstance) isDisposed() bool {
	if o == nil {
		return true
	}
	o.referenceMu.Lock()
	defer o.referenceMu.Unlock()
	return o.disposed
}

func (o *classInstance) ensureAlive() error {
	if o == nil {
		return ErrObjectDisposed
	}
	o.referenceMu.Lock()
	disposed := o.disposed
	disposing := o.disposing
	referenceDisposing := o.referenceDisposing
	terminating := o.terminating
	o.referenceMu.Unlock()
	// Once the final reference has been released, or explicit disposal has
	// started, external member calls must not race field/Static teardown.
	// Class_Terminate remains able to access its own instance through the
	// existing internal-caller exception.
	if (disposed || disposing || referenceDisposing) && !(terminating && o.isInternalCaller()) {
		return ErrObjectDisposed
	}
	return nil
}

// ReadMemberWithNamedArguments invokes a Property Get with host-supplied
// positional/named indexes and preserves caller references for ByRef parameters.
func (o *classInstance) ReadMemberWithNamedArguments(name string, supplied []runtime.NamedArgument) (runtime.Variant, []runtime.NamedArgument, error) {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return runtime.Variant{}, nil, err
	}
	defer releaseInvocation()
	updated := make([]runtime.NamedArgument, len(supplied))
	arguments := make([]HostCallArgument, len(supplied))
	for i, argument := range supplied {
		updated[i] = runtime.NamedArgument{Name: argument.Name, Value: argument.Value.Clone(), Reference: argument.Reference}
		arguments[i] = HostCallArgument{Name: argument.Name, Value: argument.Value.Clone(), Reference: argument.Reference}
	}
	if err := o.ensureAlive(); err != nil {
		return runtime.Variant{}, updated, err
	}
	getter := o.findProcedure(name, ast.PropertyGetProcedure)
	if getter == nil {
		return runtime.Variant{}, updated, fmt.Errorf("%w: Property Get %s not found", ErrUnknownProcedure, name)
	}
	if err := o.checkProcedureAccess(getter); err != nil {
		return runtime.Variant{}, updated, err
	}
	value, returned, err := o.invokeNamedProcedure(getter, arguments)
	for i := range updated {
		if i < len(returned) {
			updated[i].Value = returned[i].Value.Clone()
		}
	}
	return value, updated, err
}

func (o *classInstance) ReadMember(name string) (runtime.Variant, error) {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseInvocation()
	return o.readMemberWithTerminationPermit(name, false)
}

// readSourceMember resolves a member read issued by VBA source code. Only the
// terminating instance's own frame can extend the one-shot Class_Terminate
// permit, so `Me.State` inside Class_Terminate works while host readers stay
// gated by beginInvocation.
func (o *classInstance) readSourceMember(name string) (runtime.Variant, error) {
	return o.readMemberWithTerminationPermit(name, o.internalTerminationPermit())
}

func (o *classInstance) readMemberWithTerminationPermit(name string, terminationPermit bool) (runtime.Variant, error) {
	if err := o.beginInvocationWithTerminationPermit(terminationPermit); err != nil {
		return runtime.Variant{}, err
	}
	defer o.endInvocation()
	if err := o.ensureAlive(); err != nil {
		return runtime.Variant{}, err
	}
	if getter := o.findProcedure(name, ast.PropertyGetProcedure); getter != nil {
		if err := o.checkProcedureAccess(getter); err != nil {
			return runtime.Variant{}, err
		}
		// A bare Property Get is a zero-argument source-language call.
		// Route it through the same planner/executor as an explicit call so
		// omitted Optional indexes use class-scope defaults consistently.
		return o.invokeCallWithTerminationPermit(name, &ast.CallExpression{}, o.context, terminationPermit)
	}
	if err := o.checkFieldAccess(name); err != nil {
		return runtime.Variant{}, err
	}
	if err := o.beginInvocationWithTerminationPermit(terminationPermit); err != nil {
		return runtime.Variant{}, err
	}
	defer o.endInvocation()
	fields, err := o.fieldsEnvironment()
	if err != nil {
		return runtime.Variant{}, err
	}
	return fields.Get(name)
}

func (o *classInstance) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseInvocation()
	if err := o.ensureAlive(); err != nil {
		return runtime.Variant{}, err
	}
	procedure := o.findProcedure(name, ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure)
	if procedure != nil {
		if err := o.checkProcedureAccess(procedure); err != nil {
			return runtime.Variant{}, err
		}
		return o.invoke(procedure, arguments)
	}
	indices, err := arrayArgumentIndices(arguments)
	if err != nil {
		return runtime.Variant{}, err
	}
	return o.readArrayField(name, indices)
}

func (o *classInstance) LetMember(name string, value runtime.Variant) error {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return err
	}
	defer releaseInvocation()
	if err := o.ensureAlive(); err != nil {
		return err
	}
	if setter := o.findProcedure(name, ast.PropertyLetProcedure); setter != nil {
		if err := o.checkProcedureAccess(setter); err != nil {
			return err
		}
		_, err := o.invokePropertySetter(setter, nil, value)
		return err
	}
	if o.hasReadOnlyProperty(name) && !o.hasDeclaredField(name) {
		return fmt.Errorf("%w: %s", runtime.ErrPropertyLetNotDefined, name)
	}
	if err := o.checkFieldAccess(name); err != nil {
		return err
	}
	if err := o.beginInvocation(); err != nil {
		return err
	}
	defer o.endInvocation()
	fields, err := o.fieldsEnvironment()
	if err != nil {
		return err
	}
	return fields.Assign(name, value, ast.LetAssignment)
}

func (o *classInstance) hasReadOnlyProperty(name string) bool {
	// A Property Get without the matching assignment-kind setter is read-only
	// regardless of whether its value is scalar, Variant, or an object reference.
	// Restricting this check to scalar return types lets indexed object properties
	// fall through to array-field assignment and produces the wrong VBA error.
	return o.findProcedure(name, ast.PropertyGetProcedure) != nil
}

func (o *classInstance) hasDeclaredField(name string) bool {
	key := normalizeIdentifier(name)
	for _, field := range o.class.fields {
		if field != nil && normalizeIdentifier(field.Name) == key {
			return true
		}
	}
	return false
}

func (o *classInstance) SetMember(name string, value runtime.Variant) error {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return err
	}
	defer releaseInvocation()
	if err := o.ensureAlive(); err != nil {
		return err
	}
	if setter := o.findProcedure(name, ast.PropertySetProcedure); setter != nil {
		if err := o.checkProcedureAccess(setter); err != nil {
			return err
		}
		_, err := o.invokePropertySetter(setter, nil, value)
		return err
	}
	if o.hasReadOnlyProperty(name) && !o.hasDeclaredField(name) {
		return fmt.Errorf("%w: %s", runtime.ErrPropertyLetNotDefined, name)
	}
	if err := o.checkFieldAccess(name); err != nil {
		return err
	}
	if err := o.beginInvocation(); err != nil {
		return err
	}
	defer o.endInvocation()
	fields, err := o.fieldsEnvironment()
	if err != nil {
		return err
	}
	return fields.Assign(name, value, ast.SetAssignment)
}

func (o *classInstance) LetMemberWithArguments(name string, arguments []runtime.Variant, value runtime.Variant) error {
	named := make([]runtime.NamedArgument, len(arguments))
	for i, argument := range arguments {
		named[i] = runtime.NamedArgument{Value: argument}
	}
	return o.LetMemberWithNamedArguments(name, named, value)
}

// LetMemberWithNamedArguments assigns a class Property Let using ordered
// positional and/or named index arguments. The final scalar value is separate
// from the index arguments.
func (o *classInstance) LetMemberWithNamedArguments(name string, arguments []runtime.NamedArgument, value runtime.Variant) error {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return err
	}
	defer releaseInvocation()
	if err := o.ensureAlive(); err != nil {
		return err
	}
	setter := o.findProcedure(name, ast.PropertyLetProcedure)
	if setter != nil {
		if err := o.checkProcedureAccess(setter); err != nil {
			return err
		}
		_, err := o.invokePropertySetter(setter, arguments, value)
		return err
	}
	if o.hasReadOnlyProperty(name) && !o.hasDeclaredField(name) {
		return fmt.Errorf("%w: %s", runtime.ErrPropertyLetNotDefined, name)
	}
	for _, argument := range arguments {
		if strings.TrimSpace(argument.Name) != "" {
			return fmt.Errorf("%w: named arguments require a Property Let procedure", ErrUnsupportedArgument)
		}
	}
	values := make([]runtime.Variant, len(arguments))
	for i, argument := range arguments {
		values[i] = argument.Value
	}
	indices, err := arrayArgumentIndices(values)
	if err != nil {
		return err
	}
	return o.writeArrayField(name, indices, value, ast.LetAssignment)
}

func (o *classInstance) SetMemberWithArguments(name string, arguments []runtime.Variant, value runtime.Variant) error {
	named := make([]runtime.NamedArgument, len(arguments))
	for i, argument := range arguments {
		named[i] = runtime.NamedArgument{Value: argument}
	}
	return o.SetMemberWithNamedArguments(name, named, value)
}

// SetMemberWithNamedArguments assigns a class Property Set using ordered
// positional and/or named index arguments. The final assigned value is kept
// separate from the index list, matching VBA Property Set call semantics.
func (o *classInstance) SetMemberWithNamedArguments(name string, arguments []runtime.NamedArgument, value runtime.Variant) error {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return err
	}
	defer releaseInvocation()
	if err := o.ensureAlive(); err != nil {
		return err
	}
	setter := o.findProcedure(name, ast.PropertySetProcedure)
	if setter != nil {
		if err := o.checkProcedureAccess(setter); err != nil {
			return err
		}
		_, err := o.invokePropertySetter(setter, arguments, value)
		return err
	}
	if o.hasReadOnlyProperty(name) && !o.hasDeclaredField(name) {
		return fmt.Errorf("%w: %s", runtime.ErrPropertyLetNotDefined, name)
	}
	if len(arguments) > 0 {
		for _, argument := range arguments {
			if strings.TrimSpace(argument.Name) != "" {
				return fmt.Errorf("%w: named arguments require a Property Set procedure", ErrUnsupportedArgument)
			}
		}
	}
	values := make([]runtime.Variant, len(arguments))
	for i, argument := range arguments {
		values[i] = argument.Value
	}
	indices, err := arrayArgumentIndices(values)
	if err != nil {
		return err
	}
	return o.writeArrayField(name, indices, value, ast.SetAssignment)
}

// assignPropertyWithArguments binds indexed Property Let/Set arguments from
// their AST nodes, preserving names and caller storage for ByRef parameters.
func (o *classInstance) assignPropertyWithArguments(name string, supplied []*ast.Argument, value runtime.Variant, valueExpression ast.Expression, kind ast.AssignmentKind, caller *EvaluationContext) error {
	// Keep the receiver alive while AST arguments are evaluated and ByRef
	// cells are bound. The eventual setter execution takes a nested lease.
	// This is a source-language assignment, so `Me.Member = value` inside
	// Class_Terminate may extend the one-shot termination permit while host
	// LetMember/SetMember calls remain gated.
	if err := o.beginSourceInvocation(); err != nil {
		return err
	}
	defer o.endInvocation()
	if err := o.ensureAlive(); err != nil {
		return err
	}
	procedureKind := ast.PropertyLetProcedure
	if kind == ast.SetAssignment {
		procedureKind = ast.PropertySetProcedure
	}
	procedure := o.findProcedure(name, procedureKind)
	if caller == nil {
		return ErrUnsupportedArgument
	}
	if procedure == nil {
		if o.hasReadOnlyProperty(name) && !o.hasDeclaredField(name) {
			return fmt.Errorf("%w: %s", runtime.ErrPropertyLetNotDefined, name)
		}
		values, err := caller.evaluateIndexedArguments(supplied)
		if err != nil {
			return err
		}
		indices, err := arrayArgumentIndices(values)
		if err != nil {
			return err
		}
		return o.writeArrayFieldWithTerminationPermit(name, indices, value, kind, o.internalTerminationPermit())
	}
	if err := o.checkProcedureAccess(procedure); err != nil {
		return err
	}
	indexParameters, valueParameter, signatureErr := validatePropertySetterSignature(procedure)
	if signatureErr != nil {
		return signatureErr
	}
	parameters := procedure.Parameters
	indexCount := len(indexParameters)
	if valueParameter.Passing == ast.ByRef && valueExpression == nil {
		return fmt.Errorf("%w: ByRef property value %s requires caller storage", ErrUnsupportedArgument, valueParameter.Name)
	}
	// A Property Set assignment obeys object-assignment semantics regardless of
	// how the value parameter is passed: only an object reference or Nothing is
	// a legal stored value.
	if kind == ast.SetAssignment && isPropertySetReferenceType(valueParameter.Type, caller, o.class.module) && value.Kind() != runtime.ObjectKind && value.Kind() != runtime.NothingKind {
		return fmt.Errorf("%w: Set requires an object reference or Nothing", ErrInvalidAssignment)
	}
	arguments := make([]procedureArgument, len(parameters))
	assigned := make([]bool, indexCount)
	// The shared planner also verifies that every non-Optional index
	// parameter is assigned; do not maintain a second required-argument pass.
	positions, planErr := planProcedureArgumentPositions(parameters[:indexCount], supplied, -1, name)
	if planErr != nil {
		return planErr
	}
	for i, arg := range supplied {
		position := positions[i]
		parameter := parameters[position]
		if _, omitted := arg.Value.(*ast.MissingExpression); omitted {
			// A syntactic omission occupies the index slot but is not a
			// supplied value; the optional-binding phase below applies the
			// declaration default (or Missing for an Optional Variant).
			continue
		}
		bound, bindErr := bindProcedureArgumentValue(caller, parameter, arg.Value, position+1)
		if bindErr != nil {
			return bindErr
		}
		arguments[position] = bound
		assigned[position] = true
	}
	for i := 0; i < indexCount; i++ {
		if assigned[i] {
			continue
		}
		parameter := parameters[i]
		if parameter == nil {
			return fmt.Errorf("%w: nil property index parameter", ErrUnsupportedArgument)
		}
		if !parameter.Optional {
			return fmt.Errorf("%w: %w: missing property index argument %s", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
		}
		bound, bindErr := bindOptionalClassProcedureArgument(caller, o, parameter)
		if bindErr != nil {
			return bindErr
		}
		arguments[i] = bound
	}
	var valueArgument procedureArgument
	isArrayValue := valueParameter.IsArray || len(valueParameter.Dimensions) > 0
	if valueParameter.Passing == ast.ByRef && isArrayValue {
		// Array-valued setter parameters retain their dedicated array-storage
		// path pending a separate audit of the VBA array calling convention.
		bound, bindErr := bindProcedureArgumentValue(caller, valueParameter, valueExpression, len(parameters))
		if bindErr == nil && bound.cell != nil && bound.cell.readValue != nil {
			// A proxy-backed Property Get is still an r-value in the assigned
			// Property Set value position, even when the getter has a matching
			// Let/Set accessor and can otherwise serve as a ByRef location.
			// bindProcedureArgumentValue has already read the getter to validate
			// the argument; release that independently owned result before using
			// the assignment evaluator's original snapshot as a temporary.
			if closeErr := caller.closeTemporaryVariants([]runtime.Variant{bound.value}); closeErr != nil {
				return fmt.Errorf("release Property Set getter argument %s: %w", valueParameter.Name, closeErr)
			}
			bound = procedureArgument{value: value.Clone(), forcedByVal: true}
		}
		if bindErr != nil {
			if !errors.Is(bindErr, ErrInvalidAssignment) {
				return fmt.Errorf("property value argument %s: %w", valueParameter.Name, bindErr)
			}
			bound = procedureArgument{value: value.Clone(), forcedByVal: true}
		}
		valueArgument = bound
	} else if kind == ast.SetAssignment && valueParameter.Passing == ast.ByRef {
		// Use the ordinary source argument binder for assignable actuals so
		// identifiers and writable storage locations preserve their aliases.
		// A Property Get/function result is an r-value, however: it has no
		// caller storage to alias and must be passed through a temporary cell.
		// The shared binder reports that case as ErrInvalidAssignment; constant
		// l-values use ErrUnsupportedArgument and must still be rejected.
		bound, bindErr := bindPropertySetValueArgument(caller, valueParameter, valueExpression, value, len(parameters))
		if bindErr != nil {
			if !errors.Is(bindErr, ErrInvalidAssignment) {
				return fmt.Errorf("property value argument %s: %w", valueParameter.Name, bindErr)
			}
			bound = procedureArgument{value: value.Clone(), forcedByVal: true}
		}
		valueArgument = bound
	} else {
		// Property Let values and ByVal Property Set values are detached
		// assignment values. The assignment evaluator has already evaluated
		// the RHS, so capture it exactly once.
		valueArgument = procedureArgument{
			value:       value.Clone(),
			forcedByVal: valueParameter.Passing == ast.ByRef,
		}
	}
	arguments[len(parameters)-1] = valueArgument
	_, err := o.invokeBound(procedure, arguments)
	return err
}

// validatePropertySetterSignature is the single declaration validator for
// both source-level assignments and host-facing indexed-property writes. The
// final parameter is the assigned value; every preceding parameter is an
// ordinary non-variadic index parameter.
func validatePropertySetterSignature(procedure *ast.ProcedureDeclaration) (indexParameters []*ast.Parameter, valueParameter *ast.Parameter, err error) {
	if procedure == nil || (procedure.Kind != ast.PropertyLetProcedure && procedure.Kind != ast.PropertySetProcedure) {
		return nil, nil, fmt.Errorf("%w: invalid property setter", ErrUnsupportedArgument)
	}
	parameters := procedure.Parameters
	if len(parameters) == 0 {
		return nil, nil, fmt.Errorf("%w: property setter %s has no value parameter", ErrUnsupportedArgument, procedure.Name)
	}
	indexParameters = parameters[:len(parameters)-1]
	if _, _, err = validateProcedureParameters(indexParameters, false); err != nil {
		return nil, nil, err
	}
	valueParameter = parameters[len(parameters)-1]
	if valueParameter == nil || valueParameter.Optional || valueParameter.Default != nil || valueParameter.ParamArray {
		return nil, nil, fmt.Errorf("%w: property setter %s must end with a required value parameter", ErrUnsupportedArgument, procedure.Name)
	}
	// An array-valued assignment target must remain a writable reference, so
	// the final setter parameter may not be declared ByVal. This mirrors the
	// SEM029 semantic rule for property signatures.
	if valueParameter.Passing == ast.ByVal && (valueParameter.IsArray || len(valueParameter.Dimensions) > 0) {
		return nil, nil, fmt.Errorf("%w: property setter %s array value parameter must be ByRef", ErrUnsupportedArgument, procedure.Name)
	}
	// The assigned value is not an index parameter, but it is still a real
	// procedure parameter: apply the same name, passing-mode, and array rules.
	// Keeping it out of the index validator preserves the setter-specific
	// Optional-index ordering semantics.
	if _, _, err = validateProcedureParameters([]*ast.Parameter{valueParameter}, false); err != nil {
		return nil, nil, fmt.Errorf("property setter %s value parameter: %w", procedure.Name, err)
	}
	if findNamedParameterIndex(indexParameters, valueParameter.Name, len(indexParameters)) >= 0 {
		return nil, nil, fmt.Errorf("%w: duplicate property setter parameter name %q", ErrUnsupportedArgument, valueParameter.Name)
	}
	return indexParameters, valueParameter, nil
}

// invokePropertySetter binds indexed-property arguments while reserving the
// final supplied value for the final Property Let/Set parameter. This matters
// when one or more leading index parameters are Optional and omitted.
func (o *classInstance) invokePropertySetter(procedure *ast.ProcedureDeclaration, supplied []runtime.NamedArgument, value runtime.Variant) (runtime.Variant, error) {
	// Parameter preparation may read caller-owned ByRef references and evaluate
	// Optional defaults before invokeBound acquires its execution lease. Keep
	// the instance alive across binding, execution, and temporary-cell cleanup.
	if err := o.beginSourceInvocation(); err != nil {
		return runtime.Variant{}, err
	}
	defer o.endInvocation()
	indexParameters, valueParameter, signatureErr := validatePropertySetterSignature(procedure)
	if signatureErr != nil {
		return runtime.Variant{}, signatureErr
	}
	indexCount := len(indexParameters)
	inputs := make([]argumentPositionInput, len(supplied))
	for i, argument := range supplied {
		inputs[i] = argumentPositionInput{
			Name: strings.TrimSpace(argument.Name),
			// Property setters accept Missing for any Optional index with a
			// declared default; unlike an omitted source Optional Variant,
			// this host-facing placeholder requests default initialization.
			Missing:      false,
			HasReference: argument.Reference != nil,
			HasValue:     true,
		}
	}
	positions, planErr := planArgumentPositions(indexParameters, inputs, -1, procedure.Name)
	if planErr != nil {
		return runtime.Variant{}, planErr
	}
	assigned := make([]bool, indexCount)
	for i, position := range positions {
		if supplied[i].Value.Kind() == runtime.MissingKind && !indexParameters[position].Optional {
			return runtime.Variant{}, fmt.Errorf("%w: %w: required property setter index argument %s cannot be Missing", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, indexParameters[position].Name)
		}
		assigned[position] = true
	}

	arguments := make([]procedureArgument, len(procedure.Parameters))
	for i, suppliedArgument := range supplied {
		position := positions[i]
		parameter := indexParameters[position]
		if suppliedArgument.Value.Kind() == runtime.MissingKind {
			bound, bindErr := bindOptionalClassProcedureArgument(o.context, o, parameter)
			if bindErr != nil {
				return runtime.Variant{}, fmt.Errorf("optional property index %s: %w", parameter.Name, bindErr)
			}
			arguments[position] = bound
			continue
		}
		bound, bindErr := o.hostMemberArgumentWithReference(parameter, suppliedArgument.Value, suppliedArgument.Reference)
		if bindErr != nil {
			return runtime.Variant{}, bindErr
		}
		arguments[position] = bound
	}
	for i, parameter := range indexParameters {
		if assigned[i] {
			continue
		}
		bound, bindErr := bindOptionalClassProcedureArgument(o.context, o, parameter)
		if bindErr != nil {
			return runtime.Variant{}, fmt.Errorf("optional property index %s: %w", parameter.Name, bindErr)
		}
		arguments[i] = bound
	}
	var valueArgument procedureArgument
	isArrayValue := valueParameter.IsArray || len(valueParameter.Dimensions) > 0
	if valueParameter.Passing == ast.ByRef && !isArrayValue {
		// A Property setter's scalar value parameter is runtime ByVal even
		// when declared ByRef. Host assignment has no source l-value to alias.
		valueArgument = procedureArgument{value: value.Clone(), forcedByVal: true}
	} else {
		bound, bindErr := o.hostMemberArgument(valueParameter, value)
		if bindErr != nil {
			return runtime.Variant{}, bindErr
		}
		valueArgument = bound
	}
	arguments[len(procedure.Parameters)-1] = valueArgument
	return o.invokeBound(procedure, arguments)
}

// hostMemberArgument builds a class-member argument when a host-facing
// API supplies values rather than caller storage. A ByRef argument therefore
// receives a private cell carrying the parameter's declared type metadata,
// including fixed-width String, object, and UDT data.
func (o *classInstance) hostMemberArgument(parameter *ast.Parameter, value runtime.Variant) (procedureArgument, error) {
	return o.hostMemberArgumentWithReference(parameter, value, nil)
}

// hostMemberArgumentWithReference binds a host argument. When a reference is
// supplied to a ByRef parameter, the procedure's variable cell reads and writes
// the caller's storage directly instead of using a detached temporary.
func (o *classInstance) hostMemberArgumentWithReference(parameter *ast.Parameter, value runtime.Variant, reference runtime.ArgumentReference) (procedureArgument, error) {
	return o.hostMemberArgumentWithReferenceSnapshot(parameter, value, reference, nil)
}

// hostMemberArgumentWithReferenceSnapshot binds a Host reference using a value
// already captured by the invocation transaction. A non-nil snapshot prevents
// a second adapter read between alias grouping and staged-cell construction.
func (o *classInstance) hostMemberArgumentWithReferenceSnapshot(parameter *ast.Parameter, value runtime.Variant, reference runtime.ArgumentReference, snapshot *runtime.Variant) (procedureArgument, error) {
	return o.hostMemberArgumentWithArrayMetadata(parameter, value, reference, snapshot, nil)
}

// hostMemberParameterDefault resolves custom parameter declarations in the
// owning class module. Host calls are prepared before invokeBound installs the
// class frame, so the class-private UDT/Enum scope must be made explicit here.
func (o *classInstance) hostMemberParameterDefault(reference *ast.TypeReference) (runtime.Variant, runtime.Kind, bool, error) {
	if o == nil || o.context == nil || o.class == nil {
		return variableDefault(reference)
	}
	previousModule, previousScope := o.context.currentModule, o.context.declarationScope
	o.context.currentModule = nil
	o.context.declarationScope = classDeclarationScope(o.class)
	defer func() {
		o.context.currentModule = previousModule
		o.context.declarationScope = previousScope
	}()
	return o.context.variableDefaultForType(reference, make(map[string]bool))
}

// hostMemberArgumentWithArrayMetadata binds a ByRef cell while preserving the
// Host array's declaration metadata. Metadata is supplied from invocation
// preflight so this helper never performs an additional adapter callback.
func (o *classInstance) hostMemberArgumentWithArrayMetadata(parameter *ast.Parameter, value runtime.Variant, reference runtime.ArgumentReference, snapshot *runtime.Variant, arrayMetadata *runtime.ArrayArgumentMetadata) (procedureArgument, error) {
	if parameter == nil {
		return procedureArgument{}, fmt.Errorf("%w: nil property setter value parameter", ErrUnsupportedArgument)
	}
	switch parameter.Passing {
	case ast.ByVal:
		return procedureArgument{value: value.Clone()}, nil
	case ast.ByRef:
		// Host ByRef cells are invocation-scoped staging cells even when they
		// forward writes to an external reference. Their owned snapshots must
		// be released when this invocation unwinds; the reference itself is
		// retained separately by the Host transaction lease.
		cell := &variable{name: parameter.Name, temporary: true}
		if reference == nil {
			cell.value = value.Clone()
			cell.ownsObjectReferences = runtime.HasOwnedObjectReferences(cell.value)
		}
		if arrayMetadata == nil && parameter.Type != nil {
			_, declaredKind, typed, typeErr := o.hostMemberParameterDefault(parameter.Type)
			if typeErr != nil {
				return procedureArgument{}, fmt.Errorf("parameter %s type: %w", parameter.Name, typeErr)
			}
			if typed && isVBANumericKind(declaredKind) {
				cell.declaredKind = declaredKind
				cell.hasDeclaredKind = true
			}
		}
		if reference != nil {
			// The reference callback may reach caller-owned Host storage. Bind
			// this ByRef cell to the class instance's Context so it cannot outlive
			// the interpreter session that issued the call.
			cell.proxyContext = o.context
			// The invocation transaction was admitted before it captured the
			// Host storage, so its later snapshot publication must survive the
			// Context sealing admission for Close.
			cell.admittedTransaction = true
			current := runtime.Variant{}
			if snapshot != nil {
				// referenceSnapshots has its own deferred cleanup owner. Create
				// an independent retained graph for this invocation-scoped cell;
				// Variant.Clone would preserve only the raw object pointer.
				var cloneErr error
				current, cloneErr = runtime.CloneOwnedObjectReferences(*snapshot)
				if cloneErr != nil {
					return procedureArgument{}, fmt.Errorf("retain ByRef argument %s snapshot: %w", parameter.Name, cloneErr)
				}
			} else {
				var readErr error
				current, readErr = reference.Read()
				if readErr != nil {
					return procedureArgument{}, fmt.Errorf("read ByRef argument %s: %w", parameter.Name, readErr)
				}
			}
			// The retained graph becomes the cell's owned storage. It is
			// released by cleanupTemporaryArgumentCells when this invocation ends.
			cell.value = current
			cell.ownsObjectReferences = runtime.HasOwnedObjectReferences(cell.value)
			value = cell.value
			cell.readValue = reference.Read
			cell.writeValue = func(updated runtime.Variant, _ ast.AssignmentKind) error {
				return reference.Write(updated.Clone())
			}
		}
		if arrayMetadata == nil {
			if length, fixed, err := fixedStringLength(parameter.Type); err != nil {
				return procedureArgument{}, err
			} else if fixed {
				normalized, normalizeErr := normalizeFixedLengthString(value, length)
				if normalizeErr != nil {
					return procedureArgument{}, normalizeErr
				}
				cell.value = normalized
				cell.fixedStringLength = length
			}
		}
		if arrayMetadata != nil {
			if value.Kind() != runtime.ArrayKind {
				return procedureArgument{}, fmt.Errorf("%w: Host array parameter %s requires an array value", ErrUnsupportedArgument, parameter.Name)
			}
			if err := validateHostArrayReadSnapshot(parameter, value, *arrayMetadata); err != nil {
				return procedureArgument{}, err
			}
			cell.arrayDeclared = true
			cell.arrayFixed = arrayMetadata.Fixed
			cell.arrayRank = len(parameter.Dimensions)
			cell.arrayElementDefault = arrayMetadata.ElementDefault.Clone()
		}
		if arrayMetadata != nil {
			if objectType := o.context.declaredObjectType(parameter.Type); objectType != "" {
				cell.arrayElementObjectType = objectType
				cell.arrayElementObjectIdentity = o.context.declaredObjectIdentity(parameter.Type)
			}
			if length, fixed, lengthErr := fixedStringLength(parameter.Type); lengthErr != nil {
				return procedureArgument{}, lengthErr
			} else if fixed {
				cell.arrayElementFixedStringLength = length
			}
		} else {
			if objectType := o.context.declaredObjectType(parameter.Type); objectType != "" {
				cell.declaredObjectType = objectType
				cell.declaredObjectIdentity = o.context.declaredObjectIdentity(parameter.Type)
			}
			if enumType, enumIdentity := o.context.declaredEnumType(parameter.Type); enumType != "" {
				cell.declaredEnumType = enumType
				cell.declaredEnumIdentity = enumIdentity
			}
			if udtType := o.context.declaredUDTType(parameter.Type); udtType != "" {
				cell.declaredUDTType = udtType
				cell.declaredUDTIdentity = o.context.userTypeIdentity(udtType)
				if identity, err := value.UserDefinedTypeIdentity(); err == nil && identity == "" {
					cell.allowIdentitylessUDT = o.context.acceptsIdentitylessHostUDT(udtType, cell.declaredUDTIdentity)
				}
			}
		}
		return procedureArgument{value: cell.value.Clone(), cell: cell}, nil
	default:
		return procedureArgument{}, fmt.Errorf("%w: invalid property setter value parameter mode", ErrUnsupportedArgument)
	}
}

func (o *classInstance) bindHostMemberArguments(procedure *ast.ProcedureDeclaration, values []runtime.Variant) ([]procedureArgument, []int, error) {
	return o.bindHostMemberArgumentsWithReferenceSlots(procedure, values, nil)
}

// bindHostMemberArgumentsWithReferenceSlots performs the ordinary arity and
// Optional binding while leaving caller-owned ByRef slots as value snapshots.
// invokeNamedProcedure replaces those placeholders with typed reference-backed
// cells after it has validated and snapshotted the actual references.
func (o *classInstance) bindHostMemberArgumentsWithReferenceSlots(procedure *ast.ProcedureDeclaration, values []runtime.Variant, referenceSlots map[int]bool) ([]procedureArgument, []int, error) {
	if procedure == nil {
		return nil, nil, fmt.Errorf("%w: invalid class member procedure", ErrUnsupportedArgument)
	}
	parameters := procedure.Parameters
	arguments := make([]procedureArgument, len(parameters))
	inputPositions := make([]int, len(parameters))
	for i := range inputPositions {
		inputPositions[i] = -1
	}
	paramArrayIndex := -1
	isPropertySetter := procedure.Kind == ast.PropertyLetProcedure || procedure.Kind == ast.PropertySetProcedure
	if isPropertySetter {
		// Property Let/Set index parameters may be Optional even though the
		// final assigned-value parameter remains required. Validate those two
		// parts independently instead of applying ordinary procedure ordering
		// rules to the combined declaration.
		if _, _, err := validatePropertySetterSignature(procedure); err != nil {
			return nil, nil, err
		}
	} else {
		_, validatedParamArrayIndex, err := validateProcedureParameters(parameters, true)
		if err != nil {
			return nil, nil, err
		}
		paramArrayIndex = validatedParamArrayIndex
	}
	required := 0
	for i, parameter := range parameters {
		if parameter == nil {
			return nil, nil, fmt.Errorf("%w: nil class member parameter", ErrUnsupportedArgument)
		}
		if parameter.ParamArray {
			// Ordinary procedure signatures were already validated above and
			// supplied paramArrayIndex. Do not reject the valid declaration merely
			// because that index is populated; only property setters cannot use
			// ParamArray (their final value parameter has separate semantics).
			if isPropertySetter || paramArrayIndex != i || i != len(parameters)-1 ||
				parameter.Optional || parameter.Passing != ast.ByVal || !isVariantParameter(parameter) {
				return nil, nil, fmt.Errorf("%w: ParamArray must be the final ByVal Variant parameter", ErrUnsupportedArgument)
			}
			continue
		}
		if parameter.Optional {
			if parameter.Default == nil && !isVariantParameter(parameter) {
				return nil, nil, fmt.Errorf("%w: Optional parameter %s without a default must be Variant", ErrUnsupportedArgument, parameter.Name)
			}
			continue
		}
		required++
	}
	if len(values) < required {
		return nil, nil, fmt.Errorf("%w: %w: class member %s requires at least %d arguments, got %d", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, procedure.Name, required, len(values))
	}
	if paramArrayIndex < 0 && len(values) > len(parameters) {
		return nil, nil, fmt.Errorf("%w: %w: class member %s accepts at most %d arguments, got %d", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, procedure.Name, len(parameters), len(values))
	}
	fixedCount := len(parameters)
	if paramArrayIndex >= 0 {
		fixedCount = paramArrayIndex
	}
	providedFixed := len(values)
	if providedFixed > fixedCount {
		providedFixed = fixedCount
	}
	for i := 0; i < fixedCount; i++ {
		parameter := parameters[i]
		if i < providedFixed && values[i].Kind() != runtime.MissingKind {
			if referenceSlots[i] {
				// The caller reference is validated and converted by the
				// reference-aware staging path in invokeNamedProcedure. This
				// slot is replaced with its staged cell before invocation, so do
				// not clone the snapshot into an otherwise ownerless placeholder.
				arguments[i] = procedureArgument{}
			} else {
				argument, err := o.hostMemberArgument(parameter, values[i])
				if err != nil {
					return nil, nil, err
				}
				arguments[i] = argument
			}
			inputPositions[i] = i
			continue
		}
		if !parameter.Optional {
			return nil, nil, fmt.Errorf("%w: %w: missing class member argument %s", ErrUnsupportedArgument, runtime.ErrArgumentNotOptional, parameter.Name)
		}
		if parameter.Default != nil {
			bound, bindErr := bindOptionalClassProcedureArgument(o.context, o, parameter)
			if bindErr != nil {
				return nil, nil, fmt.Errorf("optional class member argument %s: %w", parameter.Name, bindErr)
			}
			arguments[i] = bound
		} else {
			arguments[i] = procedureArgument{value: runtime.Missing(), missing: true}
		}
	}
	if paramArrayIndex >= 0 {
		extra := values[providedFixed:]
		items := make([]runtime.Variant, len(extra))
		for i := range extra {
			items[i] = extra[i].Clone()
		}
		arguments[paramArrayIndex] = procedureArgument{value: runtime.Array(items)}
	}
	return arguments, inputPositions, nil
}

func (o *classInstance) invoke(procedure *ast.ProcedureDeclaration, values []runtime.Variant) (runtime.Variant, error) {
	// Host positional calls bind values and evaluate Optional defaults before
	// invokeBound obtains its procedure-body lease. Cover preparation and
	// temporary argument cleanup with an outer transaction lease.
	if err := o.beginInvocation(); err != nil {
		return runtime.Variant{}, err
	}
	defer o.endInvocation()
	arguments, _, err := o.bindHostMemberArguments(procedure, values)
	if err != nil {
		return runtime.Variant{}, err
	}
	return o.invokeBound(procedure, arguments)
}

// HostCallArgument represents one host-supplied argument. An empty Name is
// positional; a non-empty Name is matched case-insensitively to a VBA parameter.
type HostCallArgument struct {
	Name      string
	Value     runtime.Variant
	Reference runtime.ArgumentReference
}

// InvokeMemberWithNamedArguments invokes a public class procedure with positional
// and/or named host arguments. Positional arguments must precede named arguments.
// Optional parameters may be omitted by name; ByRef updates are returned in the
// corresponding original argument entries.
func (o *classInstance) InvokeMemberWithNamedArguments(name string, supplied []HostCallArgument) (runtime.Variant, []HostCallArgument, error) {
	updated := cloneHostCallArguments(supplied)
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return runtime.Variant{}, updated, err
	}
	defer releaseInvocation()
	if err := o.ensureAlive(); err != nil {
		return runtime.Variant{}, updated, err
	}
	procedure := o.findProcedure(name, ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure)
	if procedure == nil {
		return runtime.Variant{}, updated, fmt.Errorf("%w: class member %s not found", ErrUnknownProcedure, name)
	}
	if err := o.checkProcedureAccess(procedure); err != nil {
		return runtime.Variant{}, updated, err
	}
	return o.invokeNamedProcedure(procedure, supplied)
}

// hostByRefParameterTypeKey describes the declaration-level storage contract
// used when several ByRef parameters alias one Host location. It deliberately
// does not inspect the current Variant value: runtime values cannot establish
// the caller's declared VBA storage type.
func hostByRefParameterTypeKey(context *EvaluationContext, parameter *ast.Parameter) string {
	if parameter == nil {
		return "<nil>"
	}
	name := "Variant"
	isObject, isVariant := false, true
	declarationIdentity := "builtin"
	if parameter.Type != nil {
		name = parameter.Type.Name
		isObject = parameter.Type.IsObject
		isVariant = parameter.Type.IsVariant
		if context != nil && !isVariant {
			if enumName, enumIdentity := context.declaredEnumType(parameter.Type); enumName != "" {
				declarationIdentity = "enum:" + enumIdentity
			} else if udtName := context.declaredUDTType(parameter.Type); udtName != "" {
				identity := context.userTypeIdentity(udtName)
				if identity != "" {
					declarationIdentity = "udt:" + identity
				} else {
					// A name-only UDT match is unsafe across VBA projects.
					declarationIdentity = fmt.Sprintf("unresolved-udt-node:%p", parameter.Type)
				}
			} else if objectIdentity := context.declaredObjectIdentity(parameter.Type); objectIdentity != "" {
				declarationIdentity = "class:" + objectIdentity
			} else if context.declaredObjectType(parameter.Type) != "" {
				// External object names are not project-qualified by the current
				// registry, so do not assume that equal names imply equal types.
				declarationIdentity = fmt.Sprintf("unresolved-object-node:%p", parameter.Type)
			} else if !isIntrinsicVBAType(name) {
				// Unknown custom type names must not be treated as identical
				// without a semantic declaration identity.
				declarationIdentity = fmt.Sprintf("unresolved-custom-node:%p", parameter.Type)
			}
		}
	}
	arrayShape := "scalar"
	if parameter.IsArray || len(parameter.Dimensions) > 0 {
		// The declaration's rank is part of its shape. Concrete bounds are
		// checked against Host array metadata separately; AST node addresses
		// are not semantic identity and differ for equivalent declarations.
		arrayShape = fmt.Sprintf("array:%d", len(parameter.Dimensions))
	}
	fixedLength := "variable-length"
	if parameter.Type != nil && parameter.Type.FixedLength != nil {
		// Compare the evaluated fixed width, not the address of the syntax
		// node. Independently parsed String * 5 declarations have distinct
		// AST nodes but the same VBA storage contract.
		if length, fixed, lengthErr := fixedStringLength(parameter.Type); lengthErr != nil {
			fixedLength = fmt.Sprintf("invalid-fixed-length-expression:%p", parameter.Type.FixedLength)
		} else if fixed {
			fixedLength = fmt.Sprintf("fixed-length:%d", length)
		}
	}
	return fmt.Sprintf("%s|object=%t|variant=%t|declaration=%s|%s|%s",
		strings.ToLower(strings.TrimSpace(name)), isObject, isVariant, declarationIdentity, arrayShape, fixedLength)
}

func hostByRefParameterTypeKeyForClass(context *EvaluationContext, class *classDefinition, parameter *ast.Parameter) string {
	if context == nil || class == nil || class.module == nil {
		return hostByRefParameterTypeKey(context, parameter)
	}
	// Class procedures execute with currentModule cleared because their storage
	// frame is the class instance. Install the class declaration scope for the
	// duration of the static type identity query, then restore the caller's.
	previousModule, previousDeclarationScope := context.currentModule, context.declarationScope
	context.currentModule = nil
	context.declarationScope = classDeclarationScope(class)
	defer func() {
		context.currentModule, context.declarationScope = previousModule, previousDeclarationScope
	}()
	return hostByRefParameterTypeKey(context, parameter)
}

// classDeclarationScope publishes a class module's own Type and Enum
// declarations for static type identity queries. Class procedures run with an
// instance storage frame, so their declarations are not reachable through
// currentModule.
func classDeclarationScope(class *classDefinition) *moduleRuntime {
	if class == nil || class.module == nil {
		return nil
	}
	scope := &moduleRuntime{
		module:        class.module,
		projectIdentity: class.projectIdentity,
		userTypes:     make(map[string]*ast.UserTypeDeclaration),
		udtIdentities: make(map[string]string),
	}
	moduleName := normalizeIdentifier(class.module.Name)
	identityPrefix := moduleName
	if strings.TrimSpace(class.projectIdentity) != "" {
		identityPrefix = strings.TrimSpace(class.projectIdentity) + "." + moduleName
	}
	for _, declaration := range class.module.Declarations {
		userType, ok := declaration.(*ast.UserTypeDeclaration)
		if !ok || userType == nil {
			continue
		}
		key := normalizeIdentifier(userType.Name)
		scope.userTypes[key] = userType
		scope.udtIdentities[key] = identityPrefix + "." + key
	}
	return scope
}

func isIntrinsicVBAType(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "variant", "object", "boolean", "byte", "integer", "long", "longlong", "longptr", "single", "double", "currency", "date", "string", "decimal", "error":
		return true
	default:
		return false
	}
}

// hostArgumentStorageIdentity is the comparable, invocation-local key used
// to group Host ByRef arguments. Adapter identities are deliberately separate
// from positional fallbacks so arbitrary strings cannot collide with them.
type hostArgumentStorageIdentityKind uint8

const (
	hostArgumentStorageByPosition hostArgumentStorageIdentityKind = iota + 1
	hostArgumentStorageByAdapter
)

type hostArgumentStorageIdentity struct {
	kind     hostArgumentStorageIdentityKind
	position int
	identity string
}

// leaseKey renders this identity using the same canonical text the Host
// procedure path uses for its location registry, so lease diagnostics and
// retry bookkeeping stay consistent across both invocation paths.
func (k hostArgumentStorageIdentity) leaseKey() string {
	if k.kind == hostArgumentStorageByAdapter && k.identity != "" {
		return "identity:" + k.identity
	}
	return fmt.Sprintf("argument:%020d", k.position)
}

// isAssignmentCommittedError traverses interpreter and VBA RuntimeError
// wrappers. MapExecutionError stores the original error in RuntimeError.Cause;
// callers deciding whether a staged Host write must be published need to see
// the commit marker even after that mapping boundary.
func isAssignmentCommittedError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errAssignmentCommitted) {
		return true
	}
	var runtimeErr *runtime.RuntimeError
	if errors.As(err, &runtimeErr) && runtimeErr != nil && runtimeErr.Cause != nil && runtimeErr.Cause != err {
		if isAssignmentCommittedError(runtimeErr.Cause) {
			return true
		}
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, cause := range joined.Unwrap() {
			if isAssignmentCommittedError(cause) {
				return true
			}
		}
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		cause := wrapped.Unwrap()
		if cause != err {
			return isAssignmentCommittedError(cause)
		}
	}
	return false
}

func (o *classInstance) invokeNamedProcedure(procedure *ast.ProcedureDeclaration, supplied []HostCallArgument) (result runtime.Variant, updated []HostCallArgument, err error) {
	updated = cloneHostCallArguments(supplied)
	// Keep the instance alive across the entire Host call transaction, not
	// merely the VBA procedure body. The admitted lease covers binding, VBA
	// execution, ByRef publication, rollback, and recovery-queue registration.
	if err := o.beginInvocation(); err != nil {
		return runtime.Variant{}, updated, err
	}
	defer o.endInvocation()
	if procedure == nil {
		return runtime.Variant{}, updated, ErrUnknownProcedure
	}
	// Host member binding and the VBA body both resolve parameter declarations,
	// and a class procedure runs with currentModule cleared. Publishing the
	// class's own Type and Enum declarations for the whole transaction keeps
	// class-private storage contracts resolvable in both phases.
	previousDeclarationScope := o.context.declarationScope
	o.context.declarationScope = classDeclarationScope(o.class)
	defer func() { o.context.declarationScope = previousDeclarationScope }()
	parameters := procedure.Parameters
	isScalarSetterValueParameter := func(parameterIndex int, parameter *ast.Parameter) bool {
		if procedure.Kind != ast.PropertyLetProcedure && procedure.Kind != ast.PropertySetProcedure {
			return false
		}
		if parameterIndex != len(parameters)-1 || parameter == nil {
			return false
		}
		return !parameter.IsArray && len(parameter.Dimensions) == 0
	}
	paramArrayIndex := -1
	if procedure.Kind == ast.PropertyLetProcedure || procedure.Kind == ast.PropertySetProcedure {
		// A Property Let/Set's final required value parameter is not an
		// ordinary positional parameter: it may legally follow Optional
		// index parameters. Validate the setter as a whole using the shared
		// setter-signature validator, then bind all named Host arguments
		// against that validated signature.
		if _, _, signatureErr := validatePropertySetterSignature(procedure); signatureErr != nil {
			return runtime.Variant{}, updated, signatureErr
		}
	} else {
		_, validatedParamArrayIndex, signatureErr := validateProcedureParameters(parameters, true)
		if signatureErr != nil {
			return runtime.Variant{}, updated, signatureErr
		}
		paramArrayIndex = validatedParamArrayIndex
	}
	fixedCount := len(parameters)
	if paramArrayIndex >= 0 {
		fixedCount = paramArrayIndex
	}
	// Keep the ParamArray-specific diagnostic independent of the generic
	// name-to-parameter lookup. The ParamArray slot is positional-only, and
	// this preflight must run before any caller-owned ByRef reference is read.
	if paramArrayIndex >= 0 {
		for i, argument := range supplied {
			if name := strings.TrimSpace(argument.Name); name != "" {
				return runtime.Variant{}, updated, fmt.Errorf("%w: named arguments are not valid for ParamArray procedure %s (argument %d)", ErrUnsupportedArgument, procedure.Name, i+1)
			}
		}
	}
	inputs := make([]hostArgumentBindingInput, len(supplied))
	for i, argument := range supplied {
		inputs[i] = hostArgumentBindingInput{
			Name: argument.Name,
			// Host Missing placeholders may request a declared Optional
			// default even when the parameter has a concrete VBA type.
			// The binder below retains that Host-specific behavior.
			Missing:      false,
			HasReference: argument.Reference != nil,
		}
	}
	inputPositions, planErr := planHostProcedureArgumentPositions(parameters, inputs, paramArrayIndex, procedure.Name)
	if planErr != nil {
		return runtime.Variant{}, updated, planErr
	}
	values := make([]runtime.Variant, fixedCount)
	for i := range values {
		values[i] = runtime.Missing()
	}
	positions := make([]int, len(parameters))
	for i := range positions {
		positions[i] = -1
	}
	extras := make([]runtime.Variant, 0)
	// Values and ParamArray extras are owned snapshots created by this
	// binding transaction. Bound arguments take independent copies, so keep
	// these alive through binding and retire them on every return path.
	defer func() {
		for _, snapshots := range [][]runtime.Variant{values, extras} {
			for _, snapshot := range snapshots {
				if !runtime.HasOwnedObjectReferences(snapshot) {
					continue
				}
				if cleanupErr := closeOwnedObjectReferencesSafely(snapshot); cleanupErr != nil {
					if o.context != nil {
						o.context.pendingVariantCleanup = append(o.context.pendingVariantCleanup, o.context.trackVariantCleanup(snapshot))
					}
					err = errors.Join(err, fmt.Errorf("release Host argument value snapshot: %w", cleanupErr))
				}
			}
		}
	}()
	for inputIndex, parameterIndex := range inputPositions {
		if parameterIndex < 0 {
			extras = append(extras, supplied[inputIndex].Value.Clone())
			continue
		}
		positions[parameterIndex] = inputIndex
		values[parameterIndex] = supplied[inputIndex].Value.Clone()
	}
	// Build one typed identity descriptor per caller-owned ByRef argument.
	// Adapter identities and positional fallbacks occupy distinct namespaces.
	referenceKeyByParameter := make([]hostArgumentStorageIdentity, len(parameters))
	for parameterIndex, inputIndex := range positions {
		if inputIndex < 0 || parameterIndex >= len(parameters) {
			continue
		}
		parameter := parameters[parameterIndex]
		reference := supplied[inputIndex].Reference
		if parameter == nil || isScalarSetterValueParameter(parameterIndex, parameter) || parameter.Passing != ast.ByRef || reference == nil || supplied[inputIndex].Value.Kind() == runtime.MissingKind {
			continue
		}
		identity, identityErr := sampleHostArgumentIdentity(reference)
		if identityErr != nil {
			return runtime.Variant{}, updated, fmt.Errorf("sample Host ByRef identity for argument %d: %w", inputIndex+1, identityErr)
		}
		key := hostArgumentStorageIdentity{kind: hostArgumentStorageByPosition, position: inputIndex}
		if identity != "" {
			key = hostArgumentStorageIdentity{kind: hostArgumentStorageByAdapter, identity: identity}
		}
		referenceKeyByParameter[parameterIndex] = key
	}

	// Validate alias declaration contracts before reading any Host reference.
	// Without static storage-type metadata from the adapter, one physical Host
	// location may only be aliased by parameters with identical declarations.
	aliasTypeByIdentity := make(map[hostArgumentStorageIdentity]string)
	aliasNameByIdentity := make(map[hostArgumentStorageIdentity]string)
	for parameterIndex, inputIndex := range positions {
		if inputIndex < 0 || parameterIndex >= len(parameters) {
			continue
		}
		parameter := parameters[parameterIndex]
		reference := supplied[inputIndex].Reference
		if parameter == nil || isScalarSetterValueParameter(parameterIndex, parameter) || parameter.Passing != ast.ByRef || reference == nil || supplied[inputIndex].Value.Kind() == runtime.MissingKind {
			continue
		}
		identity := referenceKeyByParameter[parameterIndex]
		if identity.kind != hostArgumentStorageByAdapter {
			continue
		}
		typeKey := hostByRefParameterTypeKeyForClass(o.context, o.class, parameter)
		if previous, exists := aliasTypeByIdentity[identity]; exists && previous != typeKey {
			return runtime.Variant{}, updated, fmt.Errorf(
				"%w: aliased ByRef arguments %s and %s have incompatible declarations (%s versus %s); Host storage type is not declared",
				ErrUnsupportedArgument, aliasNameByIdentity[identity], parameter.Name, previous, typeKey)
		}
		aliasTypeByIdentity[identity] = typeKey
		if _, exists := aliasNameByIdentity[identity]; !exists {
			aliasNameByIdentity[identity] = parameter.Name
		}
	}

	// Array declaration metadata is preflighted before reading caller storage.
	// It supplies element typing and allocation constraints to the ByRef cells.
	arrayRequests := make([]hostArrayMetadataRequest, 0)
	for parameterIndex, inputIndex := range positions {
		if inputIndex < 0 || parameterIndex >= len(parameters) {
			continue
		}
		parameter := parameters[parameterIndex]
		if parameter == nil || parameter.Passing != ast.ByRef || supplied[inputIndex].Reference == nil || supplied[inputIndex].Value.Kind() == runtime.MissingKind || (!parameter.IsArray && len(parameter.Dimensions) == 0) {
			continue
		}
		arrayReference, ok := supplied[inputIndex].Reference.(runtime.ArrayArgumentReference)
		if !ok || arrayReference == nil {
			return runtime.Variant{}, updated, fmt.Errorf("%w: Host ByRef array parameter %s requires ArrayArgumentReference metadata", ErrUnsupportedArgument, parameter.Name)
		}
		arrayRequests = append(arrayRequests, hostArrayMetadataRequest{inputIndex: inputIndex, parameter: parameter, reference: arrayReference})
	}
	// Sample array storage identities and reject split-capability wrappers
	// before acquiring any Host lease. Identity methods are adapter callbacks;
	// invoke each exactly once and reuse the result during metadata capture.
	arrayStorageIdentities := make(map[int]string, len(arrayRequests))
	arrayIdentities := make(map[int]string, len(arrayRequests))
	for _, request := range arrayRequests {
		for parameterIndex, inputIndex := range positions {
			if inputIndex != request.inputIndex || parameterIndex >= len(referenceKeyByParameter) {
				continue
			}
			key := referenceKeyByParameter[parameterIndex]
			arrayIdentities[inputIndex] = ""
			if key.kind == hostArgumentStorageByAdapter {
				arrayIdentities[inputIndex] = key.identity
			}
			break
		}
		identified, ok := request.reference.(runtime.ArrayArgumentReferenceIdentity)
		if !ok {
			continue
		}
		arrayIdentity, identityErr := sampleHostArrayStorageIdentity(identified)
		if identityErr != nil {
			return runtime.Variant{}, updated, fmt.Errorf("sample Host array storage identity for %s: %w", request.parameter.Name, identityErr)
		}
		byRefIdentity := arrayIdentities[request.inputIndex]
		if arrayIdentity == "" || byRefIdentity == "" || arrayIdentity != byRefIdentity {
			return runtime.Variant{}, updated, fmt.Errorf("%w: Host array storage identity for %s must be non-empty and match its ByRef storage identity", ErrUnsupportedArgument, request.parameter.Name)
		}
		arrayStorageIdentities[request.inputIndex] = arrayIdentity
	}

	// Class-member Host calls use the same per-location lease boundary as
	// ordinary Host procedures. Negotiate the lease and versioned-array
	// capabilities independently across aliases, but require both wrappers
	// to identify the same concrete transaction domain before combining them.
	leaseRequests := make([]hostArgumentLeaseRequest, 0, len(supplied))
	leaseProviderByIdentity := make(map[hostArgumentStorageIdentity]runtime.ArgumentReference)
	versionedProviderByIdentity := make(map[hostArgumentStorageIdentity]runtime.VersionedArrayArgumentReference)
	for parameterIndex, inputIndex := range positions {
		if inputIndex < 0 || parameterIndex >= len(parameters) || inputIndex >= len(supplied) {
			continue
		}
		parameter := parameters[parameterIndex]
		reference := supplied[inputIndex].Reference
		if parameter == nil || isScalarSetterValueParameter(parameterIndex, parameter) || parameter.Passing != ast.ByRef || isNilHostArgumentReference(reference) ||
			supplied[inputIndex].Value.Kind() == runtime.MissingKind {
			continue
		}
		key := referenceKeyByParameter[parameterIndex]
		leaseRequests = append(leaseRequests, hostArgumentLeaseRequest{key: key.leaseKey(), reference: reference})
		if _, exists := leaseProviderByIdentity[key]; !exists {
			if _, ok := reference.(runtime.ArgumentReferenceLease); ok {
				leaseProviderByIdentity[key] = reference
			}
		}
		if _, exists := versionedProviderByIdentity[key]; !exists {
			if versioned, ok := reference.(runtime.VersionedArrayArgumentReference); ok && versioned != nil {
				versionedProviderByIdentity[key] = versioned
			}
		}
	}
	for key, leaseProvider := range leaseProviderByIdentity {
		versionedProvider := versionedProviderByIdentity[key]
		if versionedProvider == nil {
			continue
		}
		matches, matchErr := hostArgumentTransactionIdentitiesMatch(leaseProvider, versionedProvider)
		if matchErr != nil {
			return runtime.Variant{}, updated, fmt.Errorf("validate Host array transaction domain: %w", matchErr)
		}
		if !matches {
			return runtime.Variant{}, updated, fmt.Errorf("%w: Host ByRef lease and versioned array wrappers do not share a declared transaction identity", ErrUnsupportedArgument)
		}
	}
	releaseLeases, leaseErr := acquireHostArgumentLeasesForContext(o.context, leaseRequests)
	if leaseErr != nil {
		return runtime.Variant{}, updated, leaseErr
	}
	hostWritesCommitted := false
	var invocationPanicValue any
	var invocationPanicked bool
	defer func() {
		releaseErr := releaseLeases()
		if releaseErr != nil {
			o.context.retainPendingHostLeaseCleanup(releaseLeases)
		}
		if invocationPanicked {
			if releaseErr != nil {
				panic(&HostArgumentInvocationPanicError{
					Value: invocationPanicValue,
					CleanupError: &HostArgumentLeaseReleaseError{
						Cause:           releaseErr,
						WritesCommitted: hostWritesCommitted,
					},
				})
			}
			panic(invocationPanicValue)
		}
		if releaseErr != nil {
			err = errors.Join(err, &HostArgumentLeaseReleaseError{
				Cause:           releaseErr,
				WritesCommitted: hostWritesCommitted,
			})
		}
	}()

	result, updated, err, invocationPanicValue, invocationPanicked = invokeHostMemberBodySafely(func() (memberResult runtime.Variant, memberUpdated []HostCallArgument, memberErr error) {
		var stagedArgumentCells []procedureArgument
		defer func() {
			memberErr = errors.Join(memberErr, o.cleanupTemporaryArgumentCells(stagedArgumentCells))
		}()
		arrayMetadataByInput, _, metadataErr := o.context.snapshotHostArrayArgumentMetadata(arrayRequests, arrayIdentities, arrayStorageIdentities)
		if metadataErr != nil {
			return runtime.Variant{}, updated, metadataErr
		}
		arrayMetadataByParameter := make(map[int]runtime.ArrayArgumentMetadata, len(arrayMetadataByInput))
		for parameterIndex, inputIndex := range positions {
			if metadata, ok := arrayMetadataByInput[inputIndex]; ok {
				arrayMetadataByParameter[parameterIndex] = metadata.Clone()
			}
		}

		// Snapshot each distinct caller-owned ByRef location once before normal
		// parameter binding. Legacy references remain independent by argument slot.
		referenceSnapshots := make([]runtime.Variant, len(parameters))
		hasReferenceSnapshot := make([]bool, len(parameters))
		// Even aliases sharing one identity cache entry own separate
		// per-parameter snapshots. Retire these after staging/commit completes.
		defer func() {
			for i, snapshot := range referenceSnapshots {
				if !hasReferenceSnapshot[i] || !runtime.HasOwnedObjectReferences(snapshot) {
					continue
				}
				if cleanupErr := closeOwnedObjectReferencesSafely(snapshot); cleanupErr != nil {
					if o.context != nil {
						o.context.pendingVariantCleanup = append(o.context.pendingVariantCleanup, o.context.trackVariantCleanup(snapshot))
					}
					memberErr = errors.Join(memberErr, fmt.Errorf("release per-parameter Host ByRef snapshot: %w", cleanupErr))
				}
			}
		}()
		referenceSnapshotByIdentity := make(map[hostArgumentStorageIdentity]runtime.Variant)
		// A successful Host Read/ReadArrayWithMetadataAndVersion returns an
		// owned snapshot. Keep that exact snapshot as the identity cache entry
		// while aliases are staged, then release it independently of the
		// per-parameter and staged-cell clones below.
		defer func() {
			for _, snapshot := range referenceSnapshotByIdentity {
				if !runtime.HasOwnedObjectReferences(snapshot) {
					continue
				}
				if cleanupErr := closeOwnedObjectReferencesSafely(snapshot); cleanupErr != nil {
					if o.context != nil {
						o.context.pendingVariantCleanup = append(o.context.pendingVariantCleanup, o.context.trackVariantCleanup(snapshot))
					}
					memberErr = errors.Join(memberErr, fmt.Errorf("release Host ByRef identity snapshot: %w", cleanupErr))
				}
			}
		}()
		type classArrayVersionSnapshot struct {
			reference runtime.VersionedArrayArgumentReference
			version   string
			metadata  runtime.ArrayArgumentMetadata
		}
		arrayVersionSnapshots := make(map[hostArgumentStorageIdentity]classArrayVersionSnapshot)
		for parameterIndex, inputIndex := range positions {
			if inputIndex < 0 || parameterIndex >= len(parameters) {
				continue
			}
			parameter := parameters[parameterIndex]
			reference := supplied[inputIndex].Reference
			// An explicit Missing sentinel on an Optional argument represents an
			// omitted argument, not a caller-owned storage location.
			if parameter == nil || isScalarSetterValueParameter(parameterIndex, parameter) || parameter.Passing != ast.ByRef || reference == nil || supplied[inputIndex].Value.Kind() == runtime.MissingKind {
				continue
			}
			key := referenceKeyByParameter[parameterIndex]
			current, exists := referenceSnapshotByIdentity[key]
			if !exists {
				var readErr error
				if metadata, isArray := arrayMetadataByParameter[parameterIndex]; isArray {
					var candidate runtime.VersionedArrayArgumentReference
					for aliasParameterIndex, aliasInputIndex := range positions {
						if aliasParameterIndex >= len(referenceKeyByParameter) || referenceKeyByParameter[aliasParameterIndex] != key || aliasInputIndex < 0 || aliasInputIndex >= len(supplied) {
							continue
						}
						if versioned, ok := supplied[aliasInputIndex].Reference.(runtime.VersionedArrayArgumentReference); ok && versioned != nil {
							candidate = versioned
							break
						}
					}
					if candidate != nil {
						var version string
						var snapshotMetadata runtime.ArrayArgumentMetadata
						current, snapshotMetadata, version, readErr = candidate.ReadArrayWithMetadataAndVersion()
						if readErr == nil && version == "" {
							readErr = runtime.ErrHostArrayVersionTokenInvalid
						}
						if readErr == nil {
							snapshotMetadata = snapshotMetadata.Clone()
							if !equalHostArrayMetadata(metadata, snapshotMetadata) {
								readErr = fmt.Errorf("%w: versioned Host array metadata changed after preflight", ErrUnsupportedArgument)
							} else if metadataErr := o.context.validateHostArrayArgumentMetadata(parameter, snapshotMetadata); metadataErr != nil {
								readErr = metadataErr
							} else if snapshotErr := validateHostArrayReadSnapshot(parameter, current, snapshotMetadata); snapshotErr != nil {
								readErr = snapshotErr
							}
						}
						if readErr == nil {
							arrayVersionSnapshots[key] = classArrayVersionSnapshot{reference: candidate, version: version, metadata: snapshotMetadata.Clone()}
						}
					} else {
						current, readErr = reference.Read()
					}
				} else {
					current, readErr = reference.Read()
				}
				if readErr != nil {
					if runtime.HasOwnedObjectReferences(current) {
						readErr = errors.Join(readErr, closeOwnedObjectReferencesSafely(current))
					}
					return runtime.Variant{}, updated, fmt.Errorf("snapshot ByRef argument %s: %w", parameter.Name, readErr)
				}
				// Transfer the successful Read snapshot into the identity cache. Cloning
				// here without closing current leaves one owned array graph behind.
				referenceSnapshotByIdentity[key] = current
			}
			if metadata, isArray := arrayMetadataByParameter[parameterIndex]; isArray {
				if snapshotErr := validateHostArrayReadSnapshot(parameter, current, metadata); snapshotErr != nil {
					return runtime.Variant{}, updated, snapshotErr
				}
				if arraySnapshot, versioned := arrayVersionSnapshots[key]; versioned && arraySnapshot.reference != nil {
					// The versioned read is the authoritative value/metadata pair;
					// ensure this parameter declaration also accepts that snapshot.
					if metadataErr := o.context.validateHostArrayArgumentMetadata(parameter, arraySnapshot.metadata); metadataErr != nil {
						return runtime.Variant{}, updated, metadataErr
					}
				}
			}
			referenceSnapshots[parameterIndex] = current.Clone()
			hasReferenceSnapshot[parameterIndex] = true
			// The initial HostCallArgument value was cloned into values before
			// the authoritative caller-owned ByRef snapshot was read. Retire
			// that placeholder before replacing it; otherwise object graphs in
			// the placeholder have no remaining cleanup owner.
			if runtime.HasOwnedObjectReferences(values[parameterIndex]) {
				if cleanupErr := closeOwnedObjectReferencesSafely(values[parameterIndex]); cleanupErr != nil {
					if o.context != nil {
						o.context.pendingVariantCleanup = append(o.context.pendingVariantCleanup, o.context.trackVariantCleanup(values[parameterIndex]))
					}
					return runtime.Variant{}, updated, fmt.Errorf("release superseded Host ByRef value for %s: %w", parameter.Name, cleanupErr)
				}
			}
			values[parameterIndex] = current.Clone()
		}
		values = append(values, extras...)
		// Ownership of the extra snapshots has moved into values.
		extras = nil
		referenceSlots := make(map[int]bool)
		for parameterIndex, inputIndex := range positions {
			if inputIndex < 0 || parameterIndex >= len(parameters) {
				continue
			}
			parameter := parameters[parameterIndex]
			if parameter != nil && parameter.Passing == ast.ByRef &&
				!isScalarSetterValueParameter(parameterIndex, parameter) &&
				supplied[inputIndex].Reference != nil && hasReferenceSnapshot[parameterIndex] {
				referenceSlots[parameterIndex] = true
			}
		}
		bound, _, err := o.bindHostMemberArgumentsWithReferenceSlots(procedure, values, referenceSlots)
		if err != nil {
			return runtime.Variant{}, updated, err
		}
		// MS-VBAL 3.0 §5.3.1.7: the final scalar value parameter of a
		// Property Let/Set is runtime ByVal even if declared ByRef. Do not
		// bind its Host reference, and keep its local value eligible for the
		// ordinary typed ByVal Let-coercion performed at frame entry.
		if last := len(parameters)-1; last >= 0 && last < len(bound) &&
			isScalarSetterValueParameter(last, parameters[last]) && last < len(values) &&
			values[last].Kind() != runtime.MissingKind && parameters[last].Passing == ast.ByRef {
			bound[last] = procedureArgument{value: values[last].Clone(), forcedByVal: true}
		}
		// Stage each distinct caller-owned location once. Parameters carrying the
		// same explicit identity receive separate typed cells backed by one shared
		// staged value, so writes through one alias are immediately visible to the
		// others while each parameter retains its own declaration constraints.
		type stagedReferenceGroup struct {
			inputIndex            int
			reference             runtime.ArgumentReference
			original              runtime.Variant
			value                 runtime.Variant
			cells                 []*variable
			recoveryLease         runtime.ArgumentReferenceRecoveryLease
			arrayVersioned        runtime.VersionedArrayArgumentReference
			arrayVersion          string
			arrayMetadata         runtime.ArrayArgumentMetadata
			originalArrayMetadata runtime.ArrayArgumentMetadata
		}
		stagedByIdentity := make(map[hostArgumentStorageIdentity]*stagedReferenceGroup)
		stagedWrites := make([]*stagedReferenceGroup, 0)
		// The group retains independent clones for rollback and the current
		// staged value. Neither clone is owned by an argument cell, so retire
		// both after the invocation/commit transaction, including early exits.
		stagedArgumentCells = bound
		defer func() {
			for _, group := range stagedWrites {
				if group == nil {
					continue
				}
				for _, owned := range []runtime.Variant{group.original, group.value} {
					if !runtime.HasOwnedObjectReferences(owned) {
						continue
					}
					if cleanupErr, released := closeOwnedObjectReferencesRetryOnceSafely(owned); cleanupErr != nil {
						if !released && o.context != nil {
							o.context.pendingVariantCleanup = append(o.context.pendingVariantCleanup, o.context.trackVariantCleanup(owned))
						}
						memberErr = errors.Join(memberErr, fmt.Errorf("release staged Host ByRef group snapshot: %w", cleanupErr))
					}
				}
			}
		}()
		// Each write replaces the group's owned array snapshot. Retire the
		// superseded graph immediately so successive alias writes do not strand
		// one owned reference graph per intermediate value.
		var stagedGroupValueCleanupErr error
		for parameterIndex, inputIndex := range positions {
			if inputIndex < 0 || parameterIndex >= len(bound) || parameterIndex >= len(parameters) {
				continue
			}
			parameter := parameters[parameterIndex]
			reference := supplied[inputIndex].Reference
			if parameter == nil || isScalarSetterValueParameter(parameterIndex, parameter) || parameter.Passing != ast.ByRef || reference == nil || !hasReferenceSnapshot[parameterIndex] {
				continue
			}
			key := referenceKeyByParameter[parameterIndex]
			group := stagedByIdentity[key]
			if group == nil {
				original, cloneErr := runtime.CloneOwnedObjectReferences(referenceSnapshots[parameterIndex])
				if cloneErr != nil {
					return runtime.Variant{}, updated, fmt.Errorf("retain original Host ByRef group snapshot: %w", cloneErr)
				}
				stagedValue, cloneErr := runtime.CloneOwnedObjectReferences(referenceSnapshots[parameterIndex])
				if cloneErr != nil {
					cleanupErr := closeOwnedObjectReferencesSafely(original)
					if cleanupErr != nil && o.context != nil {
						o.context.pendingVariantCleanup = append(o.context.pendingVariantCleanup, o.context.trackVariantCleanup(original))
					}
					return runtime.Variant{}, updated, errors.Join(
						fmt.Errorf("retain staged Host ByRef group snapshot: %w", cloneErr),
						cleanupErr,
					)
				}
				group = &stagedReferenceGroup{
					inputIndex: inputIndex,
					reference:  reference,
					original:   original,
					value:      stagedValue,
				}
				if arraySnapshot, ok := arrayVersionSnapshots[key]; ok {
					group.arrayVersioned = arraySnapshot.reference
					group.arrayVersion = arraySnapshot.version
					group.arrayMetadata = arraySnapshot.metadata.Clone()
					group.originalArrayMetadata = arraySnapshot.metadata.Clone()
					group.reference = arraySnapshot.reference
				} else if metadata, ok := arrayMetadataByParameter[parameterIndex]; ok {
					group.arrayMetadata = metadata.Clone()
					group.originalArrayMetadata = metadata.Clone()
				}
				stagedByIdentity[key] = group
				stagedWrites = append(stagedWrites, group)
			}
			snapshot := referenceSnapshots[parameterIndex].Clone()
			if metadata, isArray := arrayMetadataByParameter[parameterIndex]; isArray {
				boundArgument, bindErr := o.hostMemberArgumentWithArrayMetadata(parameter, snapshot, reference, &snapshot, &metadata)
				// hostMemberArgumentWithArrayMetadata clones the supplied snapshot
				// into its staged cell. The local snapshot is a separate owned
				// Variant and must be retired even when binding fails.
				if snapshotCleanupErr := closeOwnedObjectReferencesSafely(snapshot); snapshotCleanupErr != nil {
					if o.context != nil {
						o.context.pendingVariantCleanup = append(o.context.pendingVariantCleanup, o.context.trackVariantCleanup(snapshot))
					}
					bindErr = errors.Join(bindErr, fmt.Errorf("release temporary Host array snapshot for %s: %w", parameter.Name, snapshotCleanupErr))
				}
				if bindErr != nil {
					return runtime.Variant{}, updated, bindErr
				}
				cell := boundArgument.cell
				// Preserve the logical caller identity so a later ByRef forwarding
				// frame can still recognize aliases to this same Host location.
				cell.referenceIdentity = key
				group.cells = append(group.cells, cell)
				// Publish the cell into the invocation cleanup set before the
				// first retained snapshot is installed. Publication itself may
				// fail while releasing the cell's initial snapshot.
				bound[parameterIndex] = boundArgument
				if group.recoveryLease == nil {
					if lease, ok := reference.(runtime.ArgumentReferenceRecoveryLease); ok && lease != nil {
						group.recoveryLease = lease
					}
				}
				if publishErr := cell.publishStagedAliasSnapshot(group.value, false); publishErr != nil {
					return runtime.Variant{}, updated, fmt.Errorf("publish initial Host array ByRef snapshot for %s: %w", parameter.Name, publishErr)
				}
				cell.readValue = func() (runtime.Variant, error) { return group.value.Clone(), nil }
				cell.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
					// group.value is committed before sibling alias snapshots are
					// refreshed; a Release failure here must not suppress Host CAS.
					next, cloneErr := runtime.CloneOwnedObjectReferences(value)
					if cloneErr != nil {
						return fmt.Errorf("retain updated Host ByRef staged value: %w", cloneErr)
					}
					previous := group.value
					group.value = next
					if runtime.HasOwnedObjectReferences(previous) {
						if cleanupErr, released := closeOwnedObjectReferencesRetryOnceSafely(previous); cleanupErr != nil {
							if !released && o.context != nil {
								o.context.pendingVariantCleanup = append(o.context.pendingVariantCleanup, o.context.trackVariantCleanup(previous))
							}
							stagedGroupValueCleanupErr = errors.Join(stagedGroupValueCleanupErr, cleanupErr)
						}
					}
					for _, aliasCell := range group.cells {
						if aliasCell == cell {
							continue // assignValue already owns this cell's access lock.
						}
						if err := aliasCell.publishStagedAliasSnapshot(group.value, true); err != nil {
							return markAssignmentCommitted(err)
						}
					}
					return nil
				}
				continue
			}
			boundArgument, bindErr := o.hostMemberArgumentWithReferenceSnapshot(parameter, snapshot, reference, &snapshot)
			if snapshotCleanupErr := closeOwnedObjectReferencesSafely(snapshot); snapshotCleanupErr != nil {
				if o.context != nil {
					o.context.pendingVariantCleanup = append(o.context.pendingVariantCleanup, o.context.trackVariantCleanup(snapshot))
				}
				bindErr = errors.Join(bindErr, fmt.Errorf("release temporary Host ByRef snapshot for %s: %w", parameter.Name, snapshotCleanupErr))
			}
			if bindErr != nil {
				return runtime.Variant{}, updated, bindErr
			}
			cell := boundArgument.cell
			// Preserve the logical caller identity so a later ByRef forwarding
			// frame can still recognize aliases to this same Host location.
			cell.referenceIdentity = key
			group.cells = append(group.cells, cell)
			// As with array arguments, the temporary cell must be visible to
			// cleanup before publication can release its initial owned value.
			bound[parameterIndex] = boundArgument
			// Lease capability may be exposed by any wrapper for this shared identity.
			if group.recoveryLease == nil {
				if lease, ok := reference.(runtime.ArgumentReferenceRecoveryLease); ok && lease != nil {
					group.recoveryLease = lease
				}
			}
			if publishErr := cell.publishStagedAliasSnapshot(group.value, false); publishErr != nil {
				return runtime.Variant{}, updated, fmt.Errorf("publish initial Host ByRef snapshot for %s: %w", parameter.Name, publishErr)
			}
			cell.readValue = func() (runtime.Variant, error) { return group.value.Clone(), nil }
			cell.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
				// Keep the staged group's object-reference leases independent
				// from the variable cell that supplied this replacement. The group
				// value is committed before sibling snapshots are refreshed, and a
				// Release failure must not suppress the authoritative Host CAS.
				next, cloneErr := runtime.CloneOwnedObjectReferences(value)
				if cloneErr != nil {
					return fmt.Errorf("retain updated Host ByRef snapshot: %w", cloneErr)
				}
				previous := group.value
				group.value = next
				if runtime.HasOwnedObjectReferences(previous) {
					if cleanupErr, released := closeOwnedObjectReferencesRetryOnceSafely(previous); cleanupErr != nil {
						if !released && o.context != nil {
							o.context.pendingVariantCleanup = append(o.context.pendingVariantCleanup, o.context.trackVariantCleanup(previous))
						}
						stagedGroupValueCleanupErr = errors.Join(stagedGroupValueCleanupErr, cleanupErr)
					}
				}
				for _, aliasCell := range group.cells {
					if aliasCell == cell {
						continue // assignValue already owns this cell's access lock.
					}
					if err := aliasCell.publishStagedAliasSnapshot(group.value, true); err != nil {
						return markAssignmentCommitted(err)
					}
				}
				return nil
			}
		}
		result, err = o.invokeBoundWithTerminationPermitCleanupLease(procedure, bound, o.internalTerminationPermit(), false, true)
		if stagedGroupValueCleanupErr != nil {
			cleanupErr := fmt.Errorf("release superseded staged Host ByRef value: %w", stagedGroupValueCleanupErr)
			if err == nil || isAssignmentCommittedError(err) {
				err = errors.Join(err, markAssignmentCommitted(cleanupErr))
			} else {
				err = errors.Join(err, cleanupErr)
			}
		}
		var invocationCleanup *procedureInvocationCleanupError
		// A committed staged array write can surface as the execution error
		// itself (rather than inside procedureInvocationCleanupError), with
		// additional ByVal cleanup failures joined by the outer Host boundary.
		// Inspect the complete chain before deciding whether Host CAS is safe.
		if err != nil && !isAssignmentCommittedError(err) &&
			(!errors.As(err, &invocationCleanup) || invocationCleanup.executionErr != nil) {
			return result, updated, err
		}
		// A completed VBA body must still publish its staged ByRef values even
		// when releasing the activation's temporary ByVal snapshots failed.
		// Keep that cleanup failure in the returned error chain, but do not let
		// it hide a more authoritative Host array version conflict.
		// Commit once per distinct host location. If a write fails, restore
		// previously committed locations on a best-effort basis.
		for i, group := range stagedWrites {
			var writeErr error
			if group.arrayVersioned != nil {
				metadata := group.arrayMetadata.Clone()
				bounds, boundsErr := group.value.ArrayBounds()
				if boundsErr != nil {
					writeErr = boundsErr
				} else {
					metadata.Bounds = append([]runtime.ArrayBound(nil), bounds...)
					if metadataErr := metadata.Validate(); metadataErr != nil {
						writeErr = metadataErr
					} else {
						var nextVersion string
						writeErr = callHostAdapterWrite("CompareAndWriteArray", func() error {
							var err error
							nextVersion, err = group.arrayVersioned.CompareAndWriteArray(group.arrayVersion, group.value.Clone(), metadata.Clone())
							return err
						})
						if writeErr == nil && nextVersion == "" {
							writeErr = runtime.ErrHostArrayVersionTokenInvalid
						}
						if writeErr == nil {
							group.arrayVersion = nextVersion
							group.arrayMetadata = metadata.Clone()
						}
					}
				}
			} else {
				writeErr = group.reference.Write(group.value.Clone())
			}
			if writeErr != nil {
				rollbackErrors := make([]error, 0)
				pending := make([]*hostByRefRecovery, 0)
				lastRollback := i
				if group.arrayVersioned != nil {
					// CompareAndWriteArray is failure-atomic. A failed CAS must
					// never be followed by a blind Write or a CAS using a stale
					// token against the conflicting location.
					lastRollback--
					var adapterPanic *HostArgumentAdapterPanicError
					if errors.Is(writeErr, runtime.ErrHostArrayVersionTokenInvalid) || errors.As(writeErr, &adapterPanic) {
						rollbackErrors = append(rollbackErrors, fmt.Errorf("cannot safely compensate versioned array argument %d after an unknown commit outcome: %w", group.inputIndex+1, writeErr))
					}
				}
				for j := lastRollback; j >= 0; j-- {
					target := stagedWrites[j]
					var restoreErr error
					if target.arrayVersioned != nil {
						var nextVersion string
						restoreErr = callHostAdapterWrite("CompareAndWriteArray rollback", func() error {
							var err error
							nextVersion, err = target.arrayVersioned.CompareAndWriteArray(target.arrayVersion, target.original.Clone(), target.originalArrayMetadata.Clone())
							return err
						})
						if restoreErr == nil && nextVersion == "" {
							restoreErr = runtime.ErrHostArrayVersionTokenInvalid
						}
						if restoreErr == nil {
							target.arrayVersion = nextVersion
						}
					} else {
						restoreErr = target.reference.Write(target.original.Clone())
					}
					if restoreErr != nil {
						rollbackErrors = append(rollbackErrors, HostArgumentRollbackError{InputIndex: target.inputIndex + 1, Err: restoreErr})
						if target.arrayVersioned != nil {
							// The generic recovery queue only stores scalar values
							// and cannot safely restore array declaration metadata.
							continue
						}
						item := &hostByRefRecovery{
							argumentIndex: target.inputIndex + 1,
							reference:     target.reference,
							original:      target.original.Clone(),
							lastError:     restoreErr.Error(),
							attempts:      1,
							failureKind:   HostByRefCompensationFailureWriteError,
						}
						if target.recoveryLease != nil {
							item.recoveryLease = target.recoveryLease
							release, leaseErr := acquireHostByRefRecoveryLease(target.recoveryLease)
							if leaseErr == nil && release == nil {
								leaseErr = errors.New("adapter returned nil recovery lease release function")
							}
							// An adapter may return both a cleanup callback and an error
							// when acquisition partially succeeds. Retain the callback so
							// the recovery task can finish under that lease and release it.
							if release != nil {
								item.recoveryLeaseRelease = release
								item.recoveryLeaseAcquired = leaseErr == nil
							}
							if leaseErr != nil {
								item.failureKind = HostByRefCompensationFailureAcquireError
								item.lastError = leaseErr.Error()
								rollbackErrors = append(rollbackErrors, fmt.Errorf("acquire ByRef recovery lease for argument %d: %w", target.inputIndex+1, leaseErr))
							}
						}
						pending = append(pending, item)
					}
				}
				if len(pending) > 0 {
					o.byRefRecoveryMu.Lock()
					for _, item := range pending {
						if item == nil {
							continue
						}
						item.id = o.nextHostByRefRecoveryIDLocked()
						item.status = HostByRefCompensationPending
						if item.id == 0 {
							// Preserve the recovery callback even when diagnostic task IDs
							// are exhausted. Bulk retry remains available; ID zero is not
							// accepted by RetryHostByRefCompensationTask.
							rollbackErrors = append(rollbackErrors, ErrHostByRefCompensationIDExhausted)
						}
					}
					o.pendingByRefRecovery = append(o.pendingByRefRecovery, pending...)
					pendingCount := len(o.pendingByRefRecovery)
					o.byRefRecoveryMu.Unlock()
					return result, updated, errors.Join(err, &HostByRefWritebackError{
						ArgumentIndex:        group.inputIndex + 1,
						CommitError:          writeErr,
						CompensationErrors:   rollbackErrors,
						PendingCompensations: pendingCount,
					})
				}
				// Rollback may have succeeded without leaving recovery tasks. The
				// typed error still reports the failed publication, and its message
				// retains any rollback failures for the caller.
				return result, updated, errors.Join(err, &HostByRefWritebackError{
					ArgumentIndex:      group.inputIndex + 1,
					CommitError:        writeErr,
					CompensationErrors: rollbackErrors,
				})
			}
		}
		hostWritesCommitted = true
		// Publish the final parameter snapshots to the adapter in the original
		// argument order. Aliased parameters intentionally expose the same value.
		// A staged cell keeps its authoritative value in the group callback
		// rather than in the raw field, so read through the cell accessor.
		for parameterIndex, inputIndex := range positions {
			if inputIndex < 0 || parameterIndex >= len(bound) {
				continue
			}
			if bound[parameterIndex].cell != nil {
				final, valueErr := bound[parameterIndex].cell.currentValue()
				if valueErr != nil {
					return runtime.Variant{}, updated, valueErr
				}
				updated[inputIndex].Value = final
			} else {
				updated[inputIndex].Value = bound[parameterIndex].value.Clone()
			}
		}
		return result, updated, err
	})
	return result, updated, err
}

func invokeHostMemberBodySafely(invoke func() (runtime.Variant, []HostCallArgument, error)) (result runtime.Variant, updated []HostCallArgument, err error, panicValue any, panicked bool) {
	completed := false
	defer func() {
		if !completed {
			panicValue = recover()
			panicked = true
		}
	}()
	result, updated, err = invoke()
	completed = true
	return result, updated, err, nil, false
}

func cloneHostCallArguments(values []HostCallArgument) []HostCallArgument {
	cloned := make([]HostCallArgument, len(values))
	for i, value := range values {
		cloned[i] = HostCallArgument{Name: value.Name, Value: value.Value.Clone(), Reference: value.Reference}
	}
	return cloned
}

// AssignPropertyWithNamedArguments invokes a public Property Let/Set using
// host-supplied positional and named arguments. The final argument is the
// property's assigned value and participates in the same name binding.
func (o *classInstance) AssignPropertyWithNamedArguments(name string, supplied []HostCallArgument, kind ast.AssignmentKind) ([]HostCallArgument, error) {
	updated := cloneHostCallArguments(supplied)
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return updated, err
	}
	defer releaseInvocation()
	if err := o.ensureAlive(); err != nil {
		return updated, err
	}
	procedureKind := ast.PropertyLetProcedure
	if kind == ast.SetAssignment {
		procedureKind = ast.PropertySetProcedure
	} else if kind != ast.LetAssignment {
		return updated, fmt.Errorf("%w: invalid property assignment kind", ErrUnsupportedArgument)
	}
	procedure := o.findProcedure(name, procedureKind)
	if procedure == nil {
		return updated, fmt.Errorf("%w: property setter %s not found", ErrUnknownProcedure, name)
	}
	if err := o.checkProcedureAccess(procedure); err != nil {
		return updated, err
	}
	_, updated, err = o.invokeNamedProcedure(procedure, supplied)
	return updated, err
}

// DefaultMemberName returns the registered VBA default member for host
// adapters without exposing the class definition.
func (o *classInstance) DefaultMemberName() (string, error) {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return "", err
	}
	defer releaseInvocation()
	if err := o.ensureAlive(); err != nil {
		return "", err
	}
	if o.class == nil || o.class.defaultMember == "" {
		return "", fmt.Errorf("%w: class %s has no default member", ErrUnknownProcedure, o.VBATypeName())
	}
	return o.class.defaultMember, nil
}

// InvokeDefaultMemberWithNamedArguments invokes the class default member using
// the same Optional, ParamArray, named-argument, and ByRef write-back rules.
func (o *classInstance) InvokeDefaultMemberWithNamedArguments(arguments []HostCallArgument) (runtime.Variant, []HostCallArgument, error) {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return runtime.Variant{}, cloneHostCallArguments(arguments), err
	}
	defer releaseInvocation()
	name, err := o.DefaultMemberName()
	if err != nil {
		return runtime.Variant{}, cloneHostCallArguments(arguments), err
	}
	return o.InvokeMemberWithNamedArguments(name, arguments)
}

// AssignDefaultPropertyWithNamedArguments assigns through a default Property
// Let/Set while preserving the unified named-argument and ByRef contract.
func (o *classInstance) AssignDefaultPropertyWithNamedArguments(arguments []HostCallArgument, kind ast.AssignmentKind) ([]HostCallArgument, error) {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return cloneHostCallArguments(arguments), err
	}
	defer releaseInvocation()
	name, err := o.DefaultMemberName()
	if err != nil {
		return cloneHostCallArguments(arguments), err
	}
	return o.AssignPropertyWithNamedArguments(name, arguments, kind)
}

// InvokeMemberWithWriteBack invokes a class member using host-supplied positional
// values and returns updated copies of arguments whose declared parameters are
// ByRef. The caller can explicitly apply those values to its own storage.
// InvokeMember remains the simpler value-only API.
func (o *classInstance) InvokeMemberWithWriteBack(name string, values []runtime.Variant) (runtime.Variant, []runtime.Variant, error) {
	releaseInvocation, err := o.beginHostInvocation()
	if err != nil {
		return runtime.Variant{}, cloneVariants(values), err
	}
	defer releaseInvocation()
	if err := o.ensureAlive(); err != nil {
		return runtime.Variant{}, cloneVariants(values), err
	}
	procedure := o.findProcedure(name, ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure)
	if procedure == nil {
		return runtime.Variant{}, cloneVariants(values), fmt.Errorf("%w: class member %s not found", ErrUnknownProcedure, name)
	}
	if err := o.checkProcedureAccess(procedure); err != nil {
		return runtime.Variant{}, cloneVariants(values), err
	}
	arguments, inputPositions, err := o.bindHostMemberArguments(procedure, values)
	if err != nil {
		return runtime.Variant{}, cloneVariants(values), err
	}
	result, err := o.invokeBound(procedure, arguments)
	updated := cloneVariants(values)
	if err != nil {
		return result, updated, err
	}
	for parameterIndex, inputIndex := range inputPositions {
		if inputIndex < 0 || parameterIndex >= len(arguments) || arguments[parameterIndex].cell == nil {
			continue
		}
		updated[inputIndex] = arguments[parameterIndex].cell.value.Clone()
	}
	return result, updated, nil
}

func cloneVariants(values []runtime.Variant) []runtime.Variant {
	cloned := make([]runtime.Variant, len(values))
	for i := range values {
		cloned[i] = values[i].Clone()
	}
	return cloned
}
func arrayArgumentIndices(arguments []runtime.Variant) ([]int64, error) {
	if len(arguments) == 0 {
		return nil, fmt.Errorf("%w: array field access requires at least one subscript", ErrUnsupportedArgument)
	}
	indices := make([]int64, len(arguments))
	for i, argument := range arguments {
		converted, err := runtime.Convert(argument, runtime.LongKind)
		if err != nil {
			return nil, fmt.Errorf("array subscript %d: %w", i+1, err)
		}
		indices[i], err = converted.Int64()
		if err != nil {
			return nil, fmt.Errorf("array subscript %d: %w", i+1, err)
		}
	}
	return indices, nil
}

// arrayFieldCell resolves a field cell for callers that already hold an
// invocation lease. Keeping lifecycle admission at readArrayField/writeArrayField
// avoids a second ensureAlive check observing a transient disposal attempt after
// the outer operation has successfully acquired its lease.
func (o *classInstance) arrayFieldCell(name string) (*variable, error) {
	if err := o.checkFieldAccess(name); err != nil {
		return nil, err
	}
	fields, err := o.fieldsEnvironment()
	if err != nil {
		return nil, err
	}
	cell, err := fields.localCell(name)
	if err != nil {
		if errors.Is(err, ErrUnknownVariable) {
			return nil, fmt.Errorf("%w: class field %s", ErrUnknownVariable, name)
		}
		return nil, err
	}
	value, err := cell.currentValue()
	if err != nil {
		return nil, err
	}
	if value.Kind() != runtime.ArrayKind {
		return nil, fmt.Errorf("%w: class member %s is not an array field", ErrUnsupportedMember, name)
	}
	return cell, nil
}

func (o *classInstance) readArrayField(name string, indices []int64) (runtime.Variant, error) {
	return o.readArrayFieldWithTerminationPermit(name, indices, false)
}

// readArrayFieldWithTerminationPermit keeps the plain entry point host-gated
// while letting the instance's own Class_Terminate frame read its array fields.
func (o *classInstance) readArrayFieldWithTerminationPermit(name string, indices []int64, terminationPermit bool) (runtime.Variant, error) {
	if err := o.beginInvocationWithTerminationPermit(terminationPermit); err != nil {
		return runtime.Variant{}, err
	}
	defer o.endInvocation()
	cell, err := o.arrayFieldCell(name)
	if err != nil {
		return runtime.Variant{}, err
	}
	value, err := cell.currentValue()
	if err != nil {
		return runtime.Variant{}, err
	}
	return value.ArrayAt(indices)
}

func (o *classInstance) writeArrayField(name string, indices []int64, value runtime.Variant, kind ast.AssignmentKind) error {
	return o.writeArrayFieldWithTerminationPermit(name, indices, value, kind, false)
}

// writeArrayFieldWithTerminationPermit mirrors readArrayFieldWithTerminationPermit
// for source-level writes issued from Class_Terminate.
func (o *classInstance) writeArrayFieldWithTerminationPermit(name string, indices []int64, value runtime.Variant, kind ast.AssignmentKind, terminationPermit bool) error {
	if err := o.beginInvocationWithTerminationPermit(terminationPermit); err != nil {
		return err
	}
	defer o.endInvocation()
	cell, err := o.arrayFieldCell(name)
	if err != nil {
		return err
	}
	arrayValue, err := cell.currentValue()
	if err != nil {
		return err
	}
	if err := validateArrayAssignment(kind, value); err != nil {
		return err
	}
	if err := arrayValue.SetArrayAt(indices, value); err != nil {
		return err
	}
	return cell.assignValue(arrayValue, ast.LetAssignment)
}

// invokePropertyGetDefault handles VBA's indexed default-member syntax on an
// object-valued Property Get. For example, parent.Child(1) first evaluates a
// zero-argument Property Get Child, then dispatches the original arguments to
// the returned class instance's default member. A Property Get with declared
// index parameters remains an ordinary indexed property and is not rewritten.
func (o *classInstance) invokePropertyGetDefault(name string, call *ast.CallExpression, caller *EvaluationContext) (runtime.Variant, bool, error) {
	if o == nil || call == nil || caller == nil || len(call.Arguments) == 0 {
		return runtime.Variant{}, false, nil
	}
	getter := o.findProcedure(name, ast.PropertyGetProcedure)
	if getter == nil || len(getter.Parameters) != 0 {
		return runtime.Variant{}, false, nil
	}
	// The getter and delegated default-member call form one dispatch
	// transaction: disposal of the owner must not split the two operations.
	if err := o.beginInvocation(); err != nil {
		return runtime.Variant{}, true, err
	}
	defer o.endInvocation()
	value, err := o.ReadMember(name)
	if err != nil {
		return runtime.Variant{}, true, err
	}
	object, err := value.Object()
	if err != nil {
		return runtime.Variant{}, false, nil
	}
	instance, ok := object.(*classInstance)
	if !ok {
		return runtime.Variant{}, false, nil
	}
	delegated, err := instance.invokeDefault(call, caller)
	return delegated, true, err
}

// assignThroughPropertyGetDefault handles indexed assignment through a
// zero-argument object-valued Property Get when the property itself has no
// matching Let/Set accessor. The original AST arguments are forwarded so
// named arguments and ByRef l-values retain their binding semantics.
func (o *classInstance) assignThroughPropertyGetDefault(name string, supplied []*ast.Argument, value runtime.Variant, valueExpression ast.Expression, kind ast.AssignmentKind, caller *EvaluationContext) (bool, error) {
	if o == nil || caller == nil || len(supplied) == 0 {
		return false, nil
	}
	procedureKind := ast.PropertyLetProcedure
	if kind == ast.SetAssignment {
		procedureKind = ast.PropertySetProcedure
	}
	if o.findProcedure(name, procedureKind) != nil {
		return false, nil
	}
	getter := o.findProcedure(name, ast.PropertyGetProcedure)
	if getter == nil || len(getter.Parameters) != 0 {
		return false, nil
	}
	propertyValue, err := o.ReadMember(name)
	if err != nil {
		return true, err
	}
	object, err := propertyValue.Object()
	if err != nil {
		return false, nil
	}
	instance, ok := object.(*classInstance)
	if !ok || instance.class == nil || instance.class.defaultMember == "" {
		return false, nil
	}
	if err := instance.assignPropertyWithArguments(instance.class.defaultMember, supplied, value, valueExpression, kind, caller); err != nil {
		return true, err
	}
	return true, nil
}

func (o *classInstance) invokeCall(name string, call *ast.CallExpression, caller *EvaluationContext) (runtime.Variant, error) {
	// Source-level argument evaluation and binding precede invokeBound's
	// execution lease. Reserve the receiver for this complete call transaction.
	// The terminating instance's own Class_Terminate frame may call sibling
	// members of the same instance; host-facing accessors still gate with
	// beginInvocation so they never borrow that one-shot permit.
	return o.invokeCallWithTerminationPermit(name, call, caller, o.internalTerminationPermit())
}

func (o *classInstance) invokeCallWithTerminationPermit(name string, call *ast.CallExpression, caller *EvaluationContext, terminationPermit bool) (runtime.Variant, error) {
	if err := o.beginInvocationWithTerminationPermit(terminationPermit); err != nil {
		return runtime.Variant{}, err
	}
	defer o.endInvocation()
	if call == nil || caller == nil {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	procedure := o.findProcedure(name, ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure)
	if procedure == nil {
		indices, err := caller.evaluateArrayArguments(call.Arguments)
		if err != nil {
			return runtime.Variant{}, err
		}
		return o.readArrayField(name, indices)
	}
	if err := o.checkProcedureAccess(procedure); err != nil {
		return runtime.Variant{}, err
	}

	parameters := procedure.Parameters
	_, paramArrayIndex, signatureErr := validateProcedureParameters(parameters, true)
	if signatureErr != nil {
		return runtime.Variant{}, signatureErr
	}
	// Class methods and standard-module procedures share the same structural
	// plan. This rejects malformed calls before any argument expression runs.
	positions, err := planProcedureArgumentPositions(parameters, call.Arguments, paramArrayIndex, procedure.Name)
	if err != nil {
		return runtime.Variant{}, err
	}

	arguments, bindErr := bindPlannedProcedureArguments(
		caller, parameters, call.Arguments, positions, paramArrayIndex,
		procedure.Name, nil, nil, nil,
		func(parameter *ast.Parameter) (procedureArgument, error) {
			return bindOptionalClassProcedureArgument(caller, o, parameter)
		},
	)
	if bindErr != nil {
		return runtime.Variant{}, bindErr
	}
	return o.invokeBound(procedure, arguments)
}

func bindOptionalClassProcedureArgument(caller *EvaluationContext, instance *classInstance, parameter *ast.Parameter) (procedureArgument, error) {
	if caller == nil || instance == nil || instance.class == nil {
		return bindOptionalProcedureArgument(caller, parameter)
	}
	// Optional default expressions execute in the class scope before invokeBound
	// acquires its procedure lease. Protect this preparation phase independently:
	// disposal must not close Fields while the default expression is being bound.
	if err := instance.beginInvocation(); err != nil {
		return procedureArgument{}, err
	}
	defer instance.endInvocation()
	fields, err := instance.fieldsEnvironment()
	if err != nil {
		return procedureArgument{}, err
	}
	previousVariables, previousProcedures := caller.Variables, caller.procedures
	previousOptions, previousModule, previousObject := caller.Options, caller.currentModule, caller.currentObject
	merged := make(map[string]*ast.ProcedureDeclaration, len(previousProcedures)+len(instance.class.procedures))
	for key, procedure := range previousProcedures {
		merged[key] = procedure
	}
	for key, declarations := range instance.class.procedures {
		for _, procedure := range declarations {
			if procedure != nil && (procedure.Kind == ast.SubProcedure || procedure.Kind == ast.FunctionProcedure || procedure.Kind == ast.PropertyGetProcedure) {
				merged[key] = procedure
				break
			}
		}
	}
	caller.Variables = fields
	caller.procedures = merged
	caller.Options = instance.class.options
	caller.currentModule = nil
	caller.currentObject = runtime.ObjectValue(instance)
	defer func() {
		caller.Variables, caller.procedures = previousVariables, previousProcedures
		caller.Options, caller.currentModule, caller.currentObject = previousOptions, previousModule, previousObject
	}()
	return bindOptionalProcedureArgument(caller, parameter)
}

// beginHostInvocation holds both Context operation admission and instance
// invocation admission for a complete public Host-facing class-member call.
// Context.Close gates on activeOperations, whereas instance disposal gates on
// activeInvocations; neither counter substitutes for the other.
func (o *classInstance) beginHostInvocation() (func(), error) {
	if o == nil || o.context == nil {
		return nil, ErrEvaluationContextClosed
	}
	releaseContextOperation, err := o.context.beginClassHostOperation()
	if err != nil {
		return nil, err
	}
	if err := o.beginInvocation(); err != nil {
		releaseContextOperation()
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			o.endInvocation()
			releaseContextOperation()
		})
	}, nil
}

func (o *classInstance) beginInvocation() error {
	return o.beginInvocationWithTerminationPermit(false)
}

func (o *classInstance) beginTerminationInvocation() error {
	return o.beginInvocationWithTerminationPermit(true)
}

func (o *classInstance) beginInvocationWithTerminationPermit(terminationPermit bool) error {
	if o == nil {
		return ErrObjectDisposed
	}
	o.referenceMu.Lock()
	defer o.referenceMu.Unlock()
	allowTermination := terminationPermit && o.terminating
	// Class_Terminate keeps its own instance reachable for the calls it issues
	// itself. Host/external callers never qualify because their currentObject is
	// not this instance; they still need an explicit termination permit.
	internalTerminationCall := o.terminating && o.isInternalCaller()
	contextClosing := o.context != nil && o.context.closingState.Load() && o.context.teardownDepth.Load() == 0
	if ((o.disposed || o.disposing || o.referenceDisposing) && !allowTermination) ||
		(o.terminating && !allowTermination && !internalTerminationCall) ||
		(contextClosing && !internalTerminationCall) {
		return ErrObjectDisposed
	}
	o.activeInvocations++
	return nil
}

// internalTerminationPermit reports whether the call originates from the
// instance's own Class_Terminate frame. Such calls may take the one-shot
// termination lease; host-facing accessors must not.
func (o *classInstance) internalTerminationPermit() bool {
	if o == nil {
		return false
	}
	o.referenceMu.Lock()
	terminating := o.terminating
	o.referenceMu.Unlock()
	return terminating && o.isInternalCaller()
}

// beginSourceInvocation admits a source-language call issued by VBA code. Only
// the terminating instance's own frame can extend the one-shot Class_Terminate
// permit, so host member accessors keep their stricter admission gate.
func (o *classInstance) beginSourceInvocation() error {
	return o.beginInvocationWithTerminationPermit(o.internalTerminationPermit())
}

func (o *classInstance) endInvocation() {
	if o == nil {
		return
	}
	o.referenceMu.Lock()
	if o.activeInvocations > 0 {
		o.activeInvocations--
	}
	// An explicit ReleaseObject requested from inside this instance's own
	// procedure cannot tear down the fields while that procedure is running.
	// The final invocation lease becomes the safe point for deferred disposal.
	disposeRequested := o.activeInvocations == 0 && o.referenceDisposing && !o.disposing && !o.disposed
	o.referenceMu.Unlock()
	if disposeRequested {
		// The original ReleaseObject call has already returned successfully.
		// Keep failed cleanup state attached to the instance so Context.Close
		// or a later explicit release can retry it.
		_ = o.dispose()
	}
}

func (o *classInstance) invokeBound(procedure *ast.ProcedureDeclaration, arguments []procedureArgument) (result runtime.Variant, resultErr error) {
	// Nested source-language calls issued by the terminating instance itself
	// inherit the one-shot Class_Terminate permit. Host entry points gate with
	// beginInvocation before reaching this helper, so they cannot borrow it.
	return o.invokeBoundWithTerminationPermit(procedure, arguments, o.internalTerminationPermit())
}

func (o *classInstance) invokeBoundWithTerminationPermit(procedure *ast.ProcedureDeclaration, arguments []procedureArgument, terminationPermit bool) (result runtime.Variant, resultErr error) {
	return o.invokeBoundWithTerminationPermitCleanup(procedure, arguments, terminationPermit, true)
}

// invokeBoundWithTerminationPermitCleanup allows a Host member transaction to
// retain its staged argument cells through conditional write-back. The caller
// then performs the same cleanup after commit/rollback so a cleanup failure
// cannot suppress the primary Host version-conflict error.
func (o *classInstance) invokeBoundWithTerminationPermitCleanup(procedure *ast.ProcedureDeclaration, arguments []procedureArgument, terminationPermit, cleanupArguments bool) (runtime.Variant, error) {
	return o.invokeBoundWithTerminationPermitCleanupLease(procedure, arguments, terminationPermit, cleanupArguments, false)
}

// invokeBoundWithTerminationPermitCleanupLease lets an enclosing Host member
// transaction reuse its already-admitted instance lease. Re-entering admission
// after a Host callback requested Context.Close would reject the in-flight call
// and incorrectly skip its ByRef publication.
func (o *classInstance) invokeBoundWithTerminationPermitCleanupLease(procedure *ast.ProcedureDeclaration, arguments []procedureArgument, terminationPermit, cleanupArguments, invocationLeaseHeld bool) (result runtime.Variant, resultErr error) {
	if !invocationLeaseHeld {
		if err := o.beginInvocationWithTerminationPermit(terminationPermit); err != nil {
			return runtime.Variant{}, err
		}
		defer o.endInvocation()
	}
	defer func() {
		if cleanupArguments {
			resultErr = errors.Join(resultErr, o.cleanupTemporaryArgumentCells(arguments))
		}
	}()
	ctx := o.context
	previousVariables, previousProcedures := ctx.Variables, ctx.procedures
	previousOptions := ctx.Options
	previousModule := ctx.currentModule
	previousDeclarationScope := ctx.declarationScope
	previousObject := ctx.currentObject
	merged := make(map[string]*ast.ProcedureDeclaration, len(previousProcedures)+len(o.class.procedures))
	for key, item := range previousProcedures {
		merged[key] = item
	}
	for key, items := range o.class.procedures {
		for _, item := range items {
			if item.Kind == ast.SubProcedure || item.Kind == ast.FunctionProcedure || item.Kind == ast.PropertyGetProcedure {
				merged[key] = item
				break
			}
		}
	}
	merged[normalizeIdentifier(procedure.Name)] = procedure
	// Restore the caller frame even if a nested class procedure exits through
	// an unexpected panic. Ordinary VBA errors still flow through the returned
	// error value; this defer protects the shared EvaluationContext frame.
	defer func() {
		ctx.Variables, ctx.procedures = previousVariables, previousProcedures
		ctx.Options = previousOptions
		ctx.currentModule = previousModule
		ctx.declarationScope = previousDeclarationScope
		ctx.currentObject = previousObject
	}()
	ctx.Variables, ctx.procedures = o.fields, merged
	ctx.Options = o.class.options
	ctx.currentModule = nil
	ctx.declarationScope = classDeclarationScope(o.class)
	ctx.currentObject = runtime.ObjectValue(o)
	return ctx.invokeProcedure(procedure.Name, arguments)
}

func (o *classInstance) isInternalCaller() bool {
	if o == nil || o.context == nil || o.context.currentObject.Kind() != runtime.ObjectKind {
		return false
	}
	object, err := o.context.currentObject.Object()
	if err != nil {
		return false
	}
	caller, ok := object.(*classInstance)
	return ok && caller.class == o.class
}

func (o *classInstance) checkProcedureAccess(procedure *ast.ProcedureDeclaration) error {
	if procedure == nil {
		return ErrUnknownProcedure
	}
	if procedure.Access == ast.PrivateAccess && !o.isInternalCaller() {
		return fmt.Errorf("%w: %s.%s", ErrMemberNotAccessible, o.class.module.Name, procedure.Name)
	}
	return nil
}

// fieldsEnvironment snapshots the instance scope while the caller holds an
// invocation lease. The lease prevents disposal from closing the scope until
// the complete member operation returns; staticLocalsMu serializes the pointer
// snapshot with disposal's detach operation.
func (o *classInstance) fieldsEnvironment() (*Environment, error) {
	if o == nil {
		return nil, ErrObjectDisposed
	}
	o.staticLocalsMu.Lock()
	fields := o.fields
	o.staticLocalsMu.Unlock()
	if fields == nil {
		return nil, ErrObjectDisposed
	}
	return fields, nil
}

func (o *classInstance) checkFieldAccess(name string) error {
	access, exists := o.class.fieldAccess[normalizeIdentifier(name)]
	if !exists {
		return fmt.Errorf("%w: class field %s", ErrUnknownProcedure, name)
	}
	if (access == ast.DefaultAccess || access == ast.PrivateAccess) && !o.isInternalCaller() {
		return fmt.Errorf("%w: %s.%s", ErrMemberNotAccessible, o.class.module.Name, name)
	}
	return nil
}

func (o *classInstance) invokeDefault(call *ast.CallExpression, caller *EvaluationContext) (runtime.Variant, error) {
	if o.class.defaultMember == "" {
		return runtime.Variant{}, fmt.Errorf("%w: class %s has no default member", ErrUnknownProcedure, o.class.module.Name)
	}
	return o.invokeCall(o.class.defaultMember, call, caller)
}

func (o *classInstance) memberCell(name string) *variable {
	// The proxy must carry the field declaration contract as well as its
	// getter/setter callbacks. In particular, ByRef object parameters validate
	// the declared class/interface type on the resolved cell before binding.
	var storage *variable
	if fields, fieldsErr := o.fieldsEnvironment(); fieldsErr == nil {
		storage, _ = fields.findVariable(name)
	}
	// A class field's declaration is the authoritative type contract even if
	// its Environment cell is temporarily unavailable (for example while a
	// lazy As New field is being materialized). Resolve the declaration as a
	// fallback rather than returning a proxy with an empty object type.
	var declaredObjectType, declaredObjectIdentity string
	if o != nil && o.context != nil && o.class != nil && o.class.module != nil {
		for _, declaration := range o.class.module.Declarations {
			var fields []*ast.VariableDeclarator
			switch current := declaration.(type) {
			case *ast.VariableDeclaration:
				fields = current.Variables
			}
			for _, field := range fields {
				if field == nil || !strings.EqualFold(field.Name, name) {
					continue
				}
				declaredObjectType = o.context.declaredObjectType(field.Type)
				declaredObjectIdentity = o.context.declaredObjectIdentity(field.Type)
				break
			}
			if declaredObjectType != "" {
				break
			}
		}
	}
	cell := &variable{
		name: name,
		readValue: func() (runtime.Variant, error) {
			return o.ReadMember(name)
		},
		writeValue: func(value runtime.Variant, kind ast.AssignmentKind) error {
			if kind == ast.SetAssignment {
				return o.SetMember(name, value)
			}
			return o.LetMember(name, value)
		},
	}
	if declaredObjectType != "" {
		cell.declaredObjectType = declaredObjectType
		cell.declaredObjectIdentity = declaredObjectIdentity
	}
	if storage != nil {
		cell.declaredKind = storage.declaredKind
		cell.hasDeclaredKind = storage.hasDeclaredKind
		cell.declaredVariant = storage.declaredVariant
		cell.declaredObjectType = storage.declaredObjectType
		cell.declaredObjectIdentity = storage.declaredObjectIdentity
		cell.declaredUDTType = storage.declaredUDTType
		cell.declaredUDTIdentity = storage.declaredUDTIdentity
		cell.allowIdentitylessUDT = storage.allowIdentitylessUDT
		cell.declaredEnumType = storage.declaredEnumType
		cell.declaredEnumIdentity = storage.declaredEnumIdentity
		cell.fixedStringLength = storage.fixedStringLength
		cell.arrayDeclared = storage.arrayDeclared
		cell.arrayFixed = storage.arrayFixed
		cell.arrayElementDefault = storage.arrayElementDefault
		cell.arrayElementObjectType = storage.arrayElementObjectType
		cell.arrayElementObjectIdentity = storage.arrayElementObjectIdentity
		cell.arrayElementFixedStringLength = storage.arrayElementFixedStringLength
	}
	return o.context.attachProxyRevision(cell)
}

func (o *classInstance) className() string {
	if o == nil || o.class == nil || o.class.module == nil {
		return "<unknown>"
	}
	return o.class.module.Name
}

// cleanupTemporaryArgumentCells releases storage created solely to bind
// host-supplied ByRef arguments. If a VBA setter assigned an object to such a
// cell, the cell became an owner even though it is not part of an Environment.
// Failed releases remain attached to the instance for a later cleanup retry.
func (o *classInstance) retainPendingArgumentCell(cell *variable) {
	if o == nil || cell == nil {
		return
	}
	o.pendingArgumentMu.Lock()
	defer o.pendingArgumentMu.Unlock()
	for _, existing := range o.pendingArgumentCells {
		if existing == cell {
			return
		}
	}
	o.pendingArgumentCells = append(o.pendingArgumentCells, cell)
}

// closeOwnedObjectReferencesRetryOnceSafely retries a transient Release
// failure immediately while the exact Variant graph is still in scope. The
// original error remains observable even when the retry succeeds; callers only
// transfer the graph to the context queue when both attempts fail.
func closeOwnedObjectReferencesRetryOnceSafely(value runtime.Variant) (error, bool) {
	firstErr := closeOwnedObjectReferencesSafely(value)
	if firstErr == nil {
		return nil, true
	}
	retryErr := closeOwnedObjectReferencesSafely(value)
	return errors.Join(firstErr, retryErr), retryErr == nil
}

// retryTemporaryArgumentCellSafely isolates each temporary argument's
// release callbacks. A panic must not escape after its queue batch has been
// detached, otherwise the current cell and every later sibling would be lost.
func retryTemporaryArgumentCellSafely(cell *variable) (err error) {
	if cell == nil {
		return nil
	}
	completed := false
	defer func() {
		if !completed {
			err = errors.Join(err, interpreterCallbackPanic("temporary argument cleanup panicked", recover()))
		}
	}()
	if cell.ownsObjectReferences {
		if closeErr := runtime.CloseOwnedObjectReferences(cell.value); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("release temporary argument %s: %w", cell.name, closeErr))
		} else {
			cell.value = runtime.Empty()
			cell.ownsObjectReferences = false
		}
	}
	if cleanupErr := cell.retryObjectCleanup(); cleanupErr != nil {
		err = errors.Join(err, fmt.Errorf("retry temporary argument %s cleanup: %w", cell.name, cleanupErr))
	}
	completed = true
	return err
}

func (o *classInstance) cleanupTemporaryArgumentCells(arguments []procedureArgument) error {
	if o == nil {
		return nil
	}
	var result error
	seen := make(map[*variable]struct{})
	for _, argument := range arguments {
		cell := argument.cell
		if cell == nil || !cell.temporary {
			continue
		}
		if _, exists := seen[cell]; exists {
			continue
		}
		seen[cell] = struct{}{}
		cellErr := retryTemporaryArgumentCellSafely(cell)
		if cellErr != nil {
			result = errors.Join(result, cellErr)
			// Different class procedures may finish concurrently. The queue is
			// shared instance state, so deduplication and publication need a lock.
			o.retainPendingArgumentCell(cell)
		}
	}
	return result
}

func (o *classInstance) retryTemporaryArgumentCleanup() error {
	if o == nil {
		return nil
	}
	// Detach the current batch before callbacks. If a reentrant cleanup
	// registers another obligation, it remains in the live queue and is not
	// overwritten when this batch is committed.
	o.pendingArgumentMu.Lock()
	batch := o.pendingArgumentCells
	o.pendingArgumentCells = nil
	o.pendingArgumentMu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	remaining := make([]*variable, 0, len(batch))
	var result error
	for _, cell := range batch {
		if cell == nil {
			continue
		}
		cellErr := retryTemporaryArgumentCellSafely(cell)
		if cellErr != nil {
			remaining = append(remaining, cell)
			result = errors.Join(result, cellErr)
		}
	}
	o.pendingArgumentMu.Lock()
	// Older failed entries retain priority over entries enqueued while the
	// detached batch was being processed. Merge by identity so a reentrant
	// enqueue of the same cell cannot create duplicate cleanup obligations.
	if len(remaining) != 0 {
		merged := make([]*variable, 0, len(remaining)+len(o.pendingArgumentCells))
		seen := make(map[*variable]struct{}, len(merged))
		for _, cell := range remaining {
			if cell == nil {
				continue
			}
			if _, exists := seen[cell]; exists {
				continue
			}
			seen[cell] = struct{}{}
			merged = append(merged, cell)
		}
		for _, cell := range o.pendingArgumentCells {
			if cell == nil {
				continue
			}
			if _, exists := seen[cell]; exists {
				continue
			}
			seen[cell] = struct{}{}
			merged = append(merged, cell)
		}
		o.pendingArgumentCells = merged
	}
	o.pendingArgumentMu.Unlock()
	return result
}

// finishDispose detaches event relationships and releases every environment
// owned by the instance. Failed COM releases remain attached to their
// Environment, so a later ReleaseObject call can retry cleanup without running
// Class_Terminate a second time.
func (o *classInstance) beginWithEventsCallback(key string, generation uint64) bool {
	if o == nil {
		return false
	}
	o.eventMu.Lock()
	defer o.eventMu.Unlock()
	// Context teardown invalidates new event work immediately, even when an
	// unrelated active Class invocation temporarily prevents disposal from
	// reaching detachWithEvents. Existing callback leases may drain normally.
	if o.eventClosed || (o.context != nil && o.context.closingState.Load()) || o.withEventsGeneration[key] != generation {
		return false
	}
	o.activeEventCallbacks++
	return true
}

func (o *classInstance) endWithEventsCallback() {
	if o == nil {
		return
	}
	o.eventMu.Lock()
	if o.activeEventCallbacks > 0 {
		o.activeEventCallbacks--
	}
	o.eventMu.Unlock()
}

// procedureStaticEnvironment returns the persistent local scope for a
// Class procedure. Multiple active calls may first-touch Static procedures
// concurrently, so registry publication must be atomic.
func (o *classInstance) procedureStaticEnvironment(key string) (*Environment, error) {
	if o == nil {
		return nil, ErrEnvironmentParentClosed
	}
	// Admission and registry publication share one lock-order boundary.
	// Keep referenceMu held until staticLocalsMu is acquired: otherwise a
	// caller can pass the lifecycle check, pause before taking the registry
	// lock, and publish a new Static scope after disposal has already taken
	// its teardown snapshot. Disposal takes referenceMu before it snapshots
	// staticLocals, so this establishes a linearization point:
	// either publication wins and teardown observes the scope, or disposal
	// wins and the caller is rejected.
	o.referenceMu.Lock()
	unavailable := o.disposed || (o.disposing && !o.terminating)
	if unavailable {
		o.referenceMu.Unlock()
		return nil, ErrObjectDisposed
	}
	o.staticLocalsMu.Lock()
	o.referenceMu.Unlock()
	defer o.staticLocalsMu.Unlock()
	if environment := o.staticLocals[key]; environment != nil {
		return environment, nil
	}
	// fields is protected by staticLocalsMu together with the registry. Disposal
	// snapshots it under the same lock before closing it outside the lock, so
	// callbacks can re-enter Static registration without a lock cycle.
	fields := o.fields
	if fields == nil {
		return nil, ErrEnvironmentParentClosed
	}
	environment, err := NewChildEnvironmentChecked(fields)
	if err != nil {
		return nil, err
	}
	if err := bindEnvironmentOwnerContext(o.context, environment); err != nil {
		_ = environment.Close()
		return nil, err
	}
	if o.staticLocals == nil {
		o.staticLocals = make(map[string]*Environment)
	}
	o.staticLocals[key] = environment
	return environment, nil
}

func (o *classInstance) finishDispose() error {
	if o == nil {
		return nil
	}
	o.referenceMu.Lock()
	if o.disposing {
		o.referenceMu.Unlock()
		return ErrClassInstanceDisposalInProgress
	}
	o.disposing = true
	if o.activeInvocations != 0 {
		active := o.activeInvocations
		o.disposing = false
		o.referenceMu.Unlock()
		return fmt.Errorf("%w: %d invocation(s) still executing", ErrClassInstanceInvocationsInProgress, active)
	}
	o.referenceMu.Unlock()
	// Check the commit pin before invoking Class_Terminate. A WithEvents
	// assignment can be releasing the old source and executing its lifecycle
	// callback at this point; running this instance's own Class_Terminate in
	// parallel would race its field environment. The commit will observe
	// disposing=true and finish; disposal can then be retried by its owner.
	o.withEventsMu.Lock()
	commitsInFlight := o.withEventsCommits
	o.withEventsMu.Unlock()
	if commitsInFlight != 0 {
		o.referenceMu.Lock()
		o.disposing = false
		o.referenceMu.Unlock()
		return fmt.Errorf("%w: %d WithEvents commit(s) still executing", ErrClassInstanceDisposalInProgress, commitsInFlight)
	}
	defer func() {
		// Reset lifecycle admission even if ending the Host recovery shutdown
		// unexpectedly panics. A completed one-shot termination callback must
		// never leave the instance permanently marked as terminating.
		defer func() {
			o.referenceMu.Lock()
			o.disposing = false
			o.terminating = false
			o.referenceMu.Unlock()
		}()
		o.endHostByRefRecoveryShutdown()
	}()
	if err := o.beginHostByRefRecoveryShutdown(); err != nil {
		return err
	}
	// Constructor rollback may inherit a failed ByVal activation-frame cleanup
	// from Class_Initialize. Do not retry that newly failed obligation in the
	// same rollback pass: retain the instance so Context.Close can retry it.
	return o.finishDisposeUnderGuard(o.constructorRollback)
}

// closeClassEnvironment contains a panic from one owned Environment so a
// hostile object release cannot prevent sibling environments from being
// visited. The failed Environment remains attached to the instance and can
// be retried by a later disposal attempt.
func closeClassEnvironment(environment *Environment, description string) (err error) {
	if environment == nil {
		return nil
	}
	completed := false
	defer func() {
		if !completed {
			err = errors.Join(err, interpreterCallbackPanic(description, recover()))
		}
	}()
	err = environment.CloseOwnedSubtree()
	if err != nil {
		err = fmt.Errorf("%s: %w", description, err)
	}
	completed = true
	return err
}

// closeClassEnvironmentLocals releases only the Environment's own variables.
// Class-instance disposal has already visited its registered Static child
// scopes individually; recursively draining them again through the fields
// parent would retry a failed Release in the same disposal pass and could
// hide the original failure (or invoke a callback more than once).
func closeClassEnvironmentLocals(environment *Environment, description string) (err error) {
	if environment == nil {
		return nil
	}
	completed := false
	defer func() {
		if !completed {
			err = errors.Join(err, interpreterCallbackPanic(description, recover()))
		}
	}()
	err = environment.close(true)
	if err != nil {
		err = fmt.Errorf("%s: %w", description, err)
	}
	completed = true
	return err
}

func (o *classInstance) finishDisposeUnderGuard(deferTemporaryArgumentRetryOption ...bool) error {
	if o == nil {
		return nil
	}
	deferTemporaryArgumentRetry := len(deferTemporaryArgumentRetryOption) != 0 && deferTemporaryArgumentRetryOption[0]
	// A WithEvents field assignment may release the previous source and invoke
	// its Class_Terminate callback. Do not tear down fields while that assignment
	// is in flight; the caller retains the instance and can retry disposal.
	o.withEventsMu.Lock()
	commitsInFlight := o.withEventsCommits
	o.withEventsMu.Unlock()
	if commitsInFlight != 0 {
		return fmt.Errorf("%w: %d WithEvents commit(s) still executing", ErrClassInstanceDisposalInProgress, commitsInFlight)
	}
	o.referenceMu.Lock()
	o.terminating = false
	o.referenceMu.Unlock()
	detachErr := o.detachWithEvents()
	// withEventsUnsubs is transferred and published under withEventsMu.
	// Read its pending state under that same lock; eventMu protects callback
	// admission and listeners, not ownership of the unsubscribe registry.
	o.withEventsMu.Lock()
	// detachWithEvents may have moved the registry into a local snapshot and
	// be executing adapter unsubscribe callbacks outside the lock. In that
	// window the registry is empty even though teardown is not complete.
	// Keep the instance and its field environment alive until that pass exits.
	detachActive := o.withEventsDetachActive
	pendingUnsubscribers := len(o.withEventsUnsubs) > 0 || detachActive
	o.withEventsMu.Unlock()
	if detachActive {
		// The active pass owns a local snapshot of unsubscribe callbacks.
		// Do not release fields while those callbacks may still be executing;
		// the caller can retry disposal after the detach pass returns.
		return errors.Join(detachErr, fmt.Errorf("%w: WithEvents detach is still executing", ErrClassInstanceCleanupPending))
	}
	o.eventMu.Lock()
	activeCallbacks := o.activeEventCallbacks
	if activeCallbacks == 0 {
		o.listeners = nil
	}
	o.eventMu.Unlock()
	if activeCallbacks != 0 {
		return errors.Join(detachErr, fmt.Errorf("%w: %d callback(s) still executing", ErrClassInstanceCallbacksInProgress, activeCallbacks))
	}

	var cleanupErr error
	cleanupErr = errors.Join(cleanupErr, detachErr)
	// On failed construction, activation frames remain children of their
	// procedure Static Environments. Let CloseOwnedSubtree unwind each Static
	// subtree once (activation frames first, then Static locals); explicitly
	// closing the frames here would make the Static parent retry them again in
	// the same constructor rollback pass.
	if !deferTemporaryArgumentRetry {
		if err := o.retryTemporaryArgumentCleanup(); err != nil {
			cleanupErr = errors.Join(cleanupErr, err)
		}
	} else {
		// Class_Terminate may have created a Static scope and a temporary
		// ByVal argument whose first Release attempt just failed. Keep both
		// environments intact for the next explicit disposal pass; cleaning
		// Static/field scopes now would consume later leases in the same pass
		// and could mark the instance disposed despite the failed argument.
		o.pendingArgumentMu.Lock()
		pendingArguments := len(o.pendingArgumentCells)
		o.pendingArgumentMu.Unlock()
		if pendingArguments != 0 {
			return errors.Join(cleanupErr, ErrClassInstanceCleanupPending)
		}
	}
	// Procedure Static scopes are children of the instance field scope.
	// Tear them down first so the parent does not report pending children and
	// require an otherwise unnecessary second disposal pass.
	o.staticLocalsMu.Lock()
	staticKeys := make([]string, 0, len(o.staticLocals))
	staticScopesAtStart := make(map[string]*Environment, len(o.staticLocals))
	for key, environment := range o.staticLocals {
		staticKeys = append(staticKeys, key)
		staticScopesAtStart[key] = environment
	}
	o.staticLocalsMu.Unlock()
	sort.Sort(sort.Reverse(sort.StringSlice(staticKeys)))
	for _, key := range staticKeys {
		o.staticLocalsMu.Lock()
		environment := o.staticLocals[key]
		o.staticLocalsMu.Unlock()
		if environment == nil {
			o.staticLocalsMu.Lock()
			delete(o.staticLocals, key)
			o.staticLocalsMu.Unlock()
			continue
		}
		if err := closeClassEnvironment(environment, fmt.Sprintf("release Static locals of %s", o.className())); err != nil {
			cleanupErr = errors.Join(cleanupErr, err)
			continue
		}
		o.staticLocalsMu.Lock()
		if o.staticLocals[key] == environment {
			delete(o.staticLocals, key)
		}
		o.staticLocalsMu.Unlock()
	}
	// Constructor rollback defers nested initializer frames to their Static
	// Environment owners. Once each Static subtree has had its cleanup attempt,
	// release the separate caller-side ByVal argument bindings without closing
	// those frames a second time.
	if err := o.cleanupInitializationArguments(); err != nil {
		cleanupErr = errors.Join(cleanupErr, err)
	}
	o.staticLocalsMu.Lock()
	fields := o.fields
	// A Static Release callback can register another procedure Static scope
	// after staticKeys was snapshotted. The new scope is a child of fields;
	// closing fields now would recursively close work that belongs to the
	// next disposal pass. Existing scopes whose cleanup failed are different:
	// still attempt the independent field Environment so both cleanup errors
	// are observed and both retry obligations remain attached.
	newStaticScopesRemaining := false
	pendingStaticChildOfFields := false
	for key, environment := range o.staticLocals {
		if staticScopesAtStart[key] != environment {
			newStaticScopesRemaining = true
		}
		if environment != nil && environment.parent == fields {
			pendingStaticChildOfFields = true
		}
	}
	o.staticLocalsMu.Unlock()
	// Only a Static scope that is structurally nested under fields creates a
	// child-before-parent dependency. Some lifecycle/internal callers register
	// independent Static Environments; those must not suppress best-effort
	// field cleanup when their own release fails.
	preserveFieldsForStaticRetry := pendingStaticChildOfFields
	if fields != nil && !newStaticScopesRemaining && (!preserveFieldsForStaticRetry || o.constructorRollback) {
		// Static scopes still registered above are closed individually so a
		// failed scope is not retried twice in one disposal pass. If no
		// registered Static child remains but fields still has a child edge,
		// that edge belongs to an independently-created activation scope (for
		// example one left behind by a concurrent root unwind). Give that
		// unregistered subtree its own retry-aware pass instead of calling the
		// locals-only close path, which can only report it pending forever.
		fields.childrenMu.Lock()
		hasPendingChildren := false
		for child := range fields.children {
			if child != nil && !child.closeComplete.Load() {
				hasPendingChildren = true
				break
			}
		}
		fields.childrenMu.Unlock()
		var fieldsErr error
		description := fmt.Sprintf("release fields of %s", o.className())
		if hasPendingChildren && !o.constructorRollback {
			fieldsErr = closeClassEnvironment(fields, description)
		} else {
			// Constructor rollback must attempt independent field owners even
			// when failed Static children remain attached. Close only this
			// Environment's own cells; never recurse into those Static scopes.
			fieldsErr = closeClassEnvironmentLocals(fields, description)
		}
		if fieldsErr != nil {
			cleanupErr = errors.Join(cleanupErr, fieldsErr)
		} else {
			o.staticLocalsMu.Lock()
			if o.fields == fields {
				o.fields = nil
			}
			o.staticLocalsMu.Unlock()
		}
	}
	o.staticLocalsMu.Lock()
	if len(o.staticLocals) == 0 {
		o.staticLocals = nil
	}
	staticLocalsRemaining := len(o.staticLocals)
	fieldsRemaining := o.fields != nil
	o.staticLocalsMu.Unlock()
	pendingRecovery := o.PendingHostByRefCompensations()
	o.pendingArgumentMu.Lock()
	pendingArgumentCells := len(o.pendingArgumentCells)
	o.pendingArgumentMu.Unlock()
	// A cleanup callback can fail even when the registries appear empty
	// (for example, a failed constructor rollback whose last child detached
	// itself while reporting a Release error). Never unregister that instance
	// until the complete disposal pass has returned without an error.
	disposed := cleanupErr == nil && !fieldsRemaining && staticLocalsRemaining == 0 &&
		pendingArgumentCells == 0 && pendingRecovery == 0 && !pendingUnsubscribers
	o.referenceMu.Lock()
	o.disposed = disposed
	o.referenceMu.Unlock()
	if disposed {
		if o.context != nil {
			o.context.unregisterClassInstance(o)
		}
	} else {
		if pendingRecovery != 0 {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("%w: %d task(s) remain", ErrClassInstanceByRefRecoveryPending, pendingRecovery))
		}
		// Cleanup callbacks may enqueue new Static scopes or other owned
		// obligations after the current pass has snapshotted its work. Never
		// report success while the instance still owns those obligations:
		// callers must retain the instance and retry disposal.
		cleanupErr = errors.Join(cleanupErr, ErrClassInstanceCleanupPending)
	}
	return preserveClassLifecycleError(cleanupErr)
}

// invokeDuringContextTeardown brackets a lifecycle callback with the context's
// teardown depth. The defer is intentional: a panic from user VBA or a Host
// callback must not leave the context permanently marked as nested in teardown.
func invokeDuringContextTeardown(context *EvaluationContext, invoke func() error) error {
	if invoke == nil {
		return ErrUnsupportedArgument
	}
	if context == nil || !context.closingState.Load() {
		return invoke()
	}
	context.teardownDepth.Add(1)
	defer func() { context.teardownDepth.Add(-1) }()
	return invoke()
}

// safeLifecyclePanicMessage prevents a hostile panic payload's String method
// from panicking again while the lifecycle boundary is converting it to an error.
type classLifecycleError struct {
	message string
	cause   error
}

func (e *classLifecycleError) Error() string {
	if e == nil {
		return "class lifecycle failed"
	}
	return e.message
}

func (e *classLifecycleError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// classLifecyclePanicError preserves the callback stage and an error-valued
// panic payload while keeping formatting safe for hostile payloads.
type classLifecyclePanicError struct {
	lifecycle string
	value     any
}

func (e *classLifecyclePanicError) Error() string {
	if e == nil {
		return "class lifecycle callback panicked"
	}
	return fmt.Sprintf("%s panicked: %s", e.lifecycle, safeLifecyclePanicMessage(e.value))
}

func (e *classLifecyclePanicError) Unwrap() error {
	if e == nil {
		return nil
	}
	cause, _ := e.value.(error)
	return cause
}

// preserveClassLifecycleError freezes diagnostics from user/Host cleanup
// errors before they enter a lifecycle aggregate. The original cause remains
// available to errors.Is and errors.As, but its Error method is never invoked
// again by callers formatting the returned lifecycle error.
func preserveClassLifecycleError(err error) error {
	if err == nil {
		return nil
	}
	return &classLifecycleError{message: safeHostByRefErrorMessage(err), cause: err}
}

func safeLifecyclePanicMessage(value any) (message string) {
	completed := false
	defer func() {
		if !completed {
			_ = recover()
			message = "panic value formatting panicked"
		}
	}()
	message = fmt.Sprint(value)
	completed = true
	if isPanicFormattingPlaceholder(message) {
		return "panic value formatting panicked"
	}
	return message
}

// invokeClassInitialize contains panics from user VBA and Host callbacks at
// the construction boundary. The caller's deferred rollback remains responsible
// for releasing any resources acquired before the callback failed.
func invokeClassInitialize(invoke func() error) (err error) {
	if invoke == nil {
		return ErrUnsupportedArgument
	}
	completed := false
	defer func() {
		if !completed {
			err = &classLifecyclePanicError{lifecycle: "Class_Initialize", value: recover()}
		}
	}()
	err = invoke()
	completed = true
	return err
}

// invokeClassTerminate contains panics from user VBA and Host callbacks at the
// lifecycle boundary. Explicit ReleaseObject and context-driven disposal must
// expose the same error contract; relying on Close's outer cleanup guard would
// otherwise let a direct release unwind through the adapter.
func invokeClassTerminate(context *EvaluationContext, invoke func() error) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &classLifecyclePanicError{lifecycle: "Class_Terminate", value: recover()}
		}
	}()
	err = invokeDuringContextTeardown(context, invoke)
	completed = true
	return err
}

// dispose is the shared panic boundary for every disposal entry point,
// including explicit ReleaseObject and reference-lease callbacks. Cleanup
// callbacks may panic after partial progress; the instance remains registered
// and its retryable ownership state is retained by the underlying disposal.
func (o *classInstance) dispose() (err error) {
	return o.disposeWithTeardownPolicy(false)
}

// disposeForContextTeardown disposes an instance as part of Context.Close.
// Unlike explicit release, Close is a snapshot-driven pass: a Class_Terminate
// panic leaves the instance's owned resources in an unknown state, so the
// instance must stay registered for a later Close pass instead of being
// retired optimistically on the strength of the current snapshot.
func (o *classInstance) disposeForContextTeardown() (err error) {
	return o.disposeWithTeardownPolicy(true)
}

func (o *classInstance) disposeWithTeardownPolicy(retainOnPanic bool) (err error) {
	if o == nil {
		return nil
	}
	if o.context != nil {
		if o.context.classDisposalsInFlight.Add(1) > 1 {
			o.context.concurrentClassDisposalObserved.Store(true)
		}
		defer o.context.classDisposalsInFlight.Add(-1)
	}
	completed := false
	defer func() {
		if !completed {
			err = errors.Join(err, interpreterCallbackPanic("class instance disposal panicked", recover()))
		}
	}()
	err = o.disposeUnderPanicBoundary(retainOnPanic)
	completed = true
	return err
}

// disposeUnderPanicBoundary runs Class_Terminate at most once. Explicit
// release is deterministic; automatic reference-counted destruction is
// intentionally not implied.
func (o *classInstance) disposeUnderPanicBoundary(retainOnPanic bool) error {
	// The disposal guard is shared by every reference lease and by explicit
	// ReleaseObject calls. A second entry must not report success while the
	// first teardown is still running: callers such as a lease would then
	// permanently close their retry handle before cleanup had completed.
	// Returning a sentinel also makes callback reentrancy deterministic
	// without waiting on the outer call (which would deadlock same-goroutine
	// Class_Terminate/Release callbacks).
	o.referenceMu.Lock()
	if o.disposing {
		o.referenceMu.Unlock()
		return ErrClassInstanceDisposalInProgress
	}
	o.disposing = true
	if o.activeInvocations != 0 {
		active := o.activeInvocations
		o.disposing = false
		o.referenceMu.Unlock()
		return fmt.Errorf("%w: %d invocation(s) still executing", ErrClassInstanceInvocationsInProgress, active)
	}
	o.referenceMu.Unlock()
	// Do not consume the one-shot Class_Terminate callback while a WithEvents
	// commit is mutating field storage or running adapter-owned cleanup. The
	// commit pin is acquired before assignment and released only after the old
	// generation and previous-source lease have been fully cleaned up.
	o.withEventsMu.Lock()
	commitsInFlight := o.withEventsCommits
	o.withEventsMu.Unlock()
	if commitsInFlight != 0 {
		o.referenceMu.Lock()
		o.disposing = false
		o.referenceMu.Unlock()
		return fmt.Errorf("%w: %d WithEvents commit(s) still executing", ErrClassInstanceDisposalInProgress, commitsInFlight)
	}
	defer func() {
		// Reset lifecycle admission even if ending the Host recovery shutdown
		// unexpectedly panics. A completed one-shot termination callback must
		// never leave the instance permanently marked as terminating.
		defer func() {
			o.referenceMu.Lock()
			o.disposing = false
			o.terminating = false
			o.referenceMu.Unlock()
		}()
		o.endHostByRefRecoveryShutdown()
	}()
	if err := o.beginHostByRefRecoveryShutdown(); err != nil {
		return err
	}
	o.referenceMu.Lock()
	alreadyDisposed := o.disposed
	o.referenceMu.Unlock()
	if alreadyDisposed {
		return o.finishDisposeUnderGuard(false)
	}
	var terminationErr error
	terminationAttempted := false
	if o.initialized && !o.terminationDone {
		terminationAttempted = true
		terminator := o.findProcedure("Class_Terminate", ast.SubProcedure)
		// Class_Terminate is a one-shot lifecycle callback. Even when it
		// reports an error, a later cleanup retry must not invoke it again.
		o.terminationDone = true
		if terminator != nil {
			if len(terminator.Parameters) != 0 {
				terminationErr = fmt.Errorf("%w: Class_Terminate must not declare parameters", ErrUnsupportedArgument)
			} else {
				o.referenceMu.Lock()
				o.terminating = true
				o.referenceMu.Unlock()
				terminationErr = invokeClassTerminate(o.context, func() error {
					arguments, _, bindErr := o.bindHostMemberArguments(terminator, nil)
					if bindErr != nil {
						return bindErr
					}
					_, err := o.invokeBoundWithTerminationPermit(terminator, arguments, true)
					return err
				})
			}
		}
	}
	if terminationErr != nil {
		terminationErr = fmt.Errorf("%w: Class_Terminate %s: %w", ErrClassTerminateFailed, o.className(), preserveClassLifecycleError(terminationErr))
	}
	// During a snapshot-driven Context.Close pass a panicking terminator leaves
	// owned resources in an unknown state. Keep the instance registered (its
	// terminationDone flag already prevents a replay) so the next Close pass
	// finishes the release with fresh information. An explicit release has no
	// later pass, so it retires the instance here.
	// A procedure activation below a Static scope may have failed its
	// first cleanup while Class_Terminate was running. Preserve the instance
	// and its Static/field environments for a later disposal pass instead of
	// recursively retrying that activation in this same pass.
	if errors.Is(terminationErr, ErrEnvironmentCleanupPending) {
		// The one-shot callback has completed, but a nested procedure activation
		// below one of its method-Static scopes still owns retryable cleanup work.
		// The Static parent may not have been visited yet, so record that this
		// earlier callback pass already failed below it. Its next disposal pass
		// must retry the child instead of treating the child's failed direct
		// Close as a same-pass failure and deferring it yet again.
		o.staticLocalsMu.Lock()
		staticScopes := make([]*Environment, 0, len(o.staticLocals))
		for _, environment := range o.staticLocals {
			if environment != nil {
				staticScopes = append(staticScopes, environment)
			}
		}
		o.staticLocalsMu.Unlock()
		for _, environment := range staticScopes {
			environment.notePriorSubtreeAttempt()
		}
		o.referenceMu.Lock()
		o.terminating = false
		o.referenceMu.Unlock()
		return terminationErr
	}
	if retainOnPanic {
		var panicErr *classLifecyclePanicError
		if errors.As(terminationErr, &panicErr) {
			// finishDisposeUnderGuard normally clears this flag. Skipping the
			// pass must not leave the instance permanently "terminating", or
			// later invocations would be refused forever.
			o.referenceMu.Lock()
			o.terminating = false
			o.referenceMu.Unlock()
			return terminationErr
		}
	}
	// Fields, Static scopes and event bindings back the retained compensations,
	// so they must survive until every restore has reached the Host. Report the
	// barrier without consuming the instance: a later disposal pass picks the
	// work up again once the compensation queue drains.
	if err := o.requireHostByRefRecoveryDrained(); err != nil {
		return errors.Join(terminationErr, err)
	}
	// A termination invocation can retain a failed temporary ByVal cleanup
	// even when the VBA callback itself returned nil. Defer retries based on
	// whether this pass ran the one-shot callback, not on its returned error.
	return errors.Join(terminationErr, o.finishDisposeUnderGuard(terminationAttempted))
}

// ReleaseObject deterministically releases a GoVBA class instance and runs its
// Class_Terminate procedure. Non-GoVBA host objects are left untouched.
func (c *EvaluationContext) ReleaseObject(value runtime.Variant) error {
	object, err := value.Object()
	if err != nil {
		if value.Kind() == runtime.NothingKind {
			return nil
		}
		return err
	}
	instance, ok := object.(*classInstance)
	if !ok {
		return nil
	}
	if instance.context != c {
		return fmt.Errorf("%w: class instance %s is owned by a different EvaluationContext", ErrUnsupportedArgument, instance.className())
	}

	// Disposal owns the instance before entering Class_Terminate. Check both
	// lifecycle markers before active-invocation deferral: terminating remains
	// authoritative for the callback window even if a nested lifecycle helper
	// temporarily releases the disposal gate while unwinding an invocation.
	// A nested/concurrent Release must never be mistaken for an unrelated
	// event/member release and silently deferred.
	internalCaller := instance.isInternalCaller() || (c != nil && c.eventDispatchSource == instance)
	instance.referenceMu.Lock()
	if instance.disposing || instance.terminating {
		instance.referenceMu.Unlock()
		return ErrClassInstanceDisposalInProgress
	}
	// Release may be called re-entrantly by an event handler while the source
	// object's Fire (or another member procedure) is still on the stack. Mark
	// the instance unavailable and close event ingress immediately, but defer
	// destructive teardown until the last procedure invocation exits.
	if instance.activeInvocations > 0 {
		active := instance.activeInvocations
		if internalCaller {
			// A source-language callback running on this same instance (notably
			// an event handler releasing its source) owns the deferred release.
			// Mark it unavailable immediately and finish teardown at the last
			// invocation safe point, preserving stop-dispatch semantics.
			instance.referenceDisposing = true
			instance.referenceMu.Unlock()
			instance.eventMu.Lock()
			instance.eventClosed = true
			instance.eventMu.Unlock()
			return nil
		}
		// An external concurrent Release is rejected, not queued. The active
		// invocation may still need to perform nested member access after a
		// blocking Host ByRef read/write returns. Marking referenceDisposing
		// here would make that already-admitted call fail halfway through.
		// Leave the instance fully live; the caller can retry ReleaseObject
		// after the invocation lease drains.
		instance.referenceMu.Unlock()
		return fmt.Errorf("%w: %d invocation(s) still executing", ErrClassInstanceInvocationsInProgress, active)
	}
	instance.referenceMu.Unlock()
	return instance.dispose()
}
