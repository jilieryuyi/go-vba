package interpreter

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)


func hostTransactionPanicError(operation string, recovered any, outcomeUnknown bool) error {
	message := fmt.Sprintf("Host transaction %s panicked", operation)
	if outcomeUnknown {
		message += "; outcome is unknown"
		if cause, ok := recovered.(error); ok {
			return fmt.Errorf("%w: %s: %w", runtime.ErrHostArgumentCommitOutcomeUnknown, message, cause)
		}
		return fmt.Errorf("%w: %s: %v", runtime.ErrHostArgumentCommitOutcomeUnknown, message, recovered)
	}
	if cause, ok := recovered.(error); ok {
		return fmt.Errorf("%s: %w", message, cause)
	}
	return fmt.Errorf("%s: %v", message, recovered)
}

type hostArgumentTransactionState uint8

const (
	hostArgumentTransactionActive hostArgumentTransactionState = iota
	hostArgumentTransactionCommitAttempted
	hostArgumentTransactionCommitted
	hostArgumentTransactionRolledBack
	hostArgumentTransactionBeginFailed
	hostArgumentTransactionRollbackFailed
	hostArgumentTransactionCommitFailed
	hostArgumentTransactionCommitOutcomeUnknown
)

// HostArgumentTransactionState identifies the terminal state of a Host
// ByRef transaction.
type HostArgumentTransactionState string

const (
	HostArgumentTransactionStateActive                HostArgumentTransactionState = "active"
	HostArgumentTransactionStateCommitAttempted        HostArgumentTransactionState = "commit-attempted"
	HostArgumentTransactionStateCommitted              HostArgumentTransactionState = "committed"
	HostArgumentTransactionStateRolledBack             HostArgumentTransactionState = "rolled-back"
	HostArgumentTransactionStateBeginFailed            HostArgumentTransactionState = "begin-failed"
	HostArgumentTransactionStateRollbackFailed         HostArgumentTransactionState = "rollback-failed"
	HostArgumentTransactionStateCommitFailed           HostArgumentTransactionState = "commit-failed"
	HostArgumentTransactionStateCommitOutcomeUnknown   HostArgumentTransactionState = "commit-outcome-unknown"
)

// HostArgumentTransactionOutcome is a snapshot of the terminal lifecycle of
// one Host ByRef transaction. It is attached to HostArgumentTransactionError
// whenever execution or transaction cleanup fails, so callers can distinguish
// a definite commit failure from an unknown publication outcome and cleanup
// failures without parsing error strings.
type HostArgumentTransactionOutcome struct {
	State                 HostArgumentTransactionState
	CommitAttempted       bool
	CommitSucceeded       bool
	CommitOutcomeUnknown  bool
	CommitError           error
	RollbackAttempted     bool
	RollbackSucceeded     bool
	RollbackError         error
	CloseAttempted        bool
	CloseSucceeded        bool
	CloseError            error
	PrimaryError          error
}

// HostArgumentTransactionError preserves the primary invocation error and all
// transaction cleanup errors while exposing the terminal outcome as structured
// data. errors.Is and errors.As traverse every non-nil cause.
type HostArgumentTransactionError struct {
	Outcome HostArgumentTransactionOutcome
}

func (e *HostArgumentTransactionError) Error() string {
	if e == nil {
		return "Host argument transaction failed"
	}
	primary := e.Outcome.PrimaryError
	if primary == nil {
		primary = e.Outcome.CommitError
	}
	commitError := e.Outcome.CommitError
	if commitError != nil && !errors.Is(primary, commitError) {
		primary = errors.Join(primary, commitError)
	}
	joined := errors.Join(primary, e.Outcome.RollbackError, e.Outcome.CloseError)
	if joined == nil {
		return "Host argument transaction failed"
	}
	return joined.Error()
}

func (e *HostArgumentTransactionError) Unwrap() []error {
	if e == nil {
		return nil
	}
	causes := make([]error, 0, 3)
	primary := e.Outcome.PrimaryError
	if primary == nil {
		primary = e.Outcome.CommitError
	}
	if e.Outcome.CommitError != nil && !errors.Is(primary, e.Outcome.CommitError) {
		causes = append(causes, e.Outcome.CommitError)
	}
	for _, cause := range []error{primary, e.Outcome.RollbackError, e.Outcome.CloseError} {
		if cause != nil {
			causes = append(causes, cause)
		}
	}
	return causes
}

type hostArgumentTransactionScope struct {
	closeMu sync.Mutex
	ctx context.Context
	transaction runtime.HostArgumentTransaction
	locations map[int]runtime.HostArgumentTransactionLocation
	stagedLocations map[string]bool
	state hostArgumentTransactionState
	closeAttempted bool
	commitAttempted bool
	commitSucceeded bool
	commitOutcomeUnknown bool
	commitErr error
	rollbackAttempted bool
	rollbackSucceeded bool
	rollbackErr error
	closeSucceeded bool
	closeErr error
}

func snapshotHostArgumentTransactions(parameters []*ast.Parameter, supplied []HostCallArgument, positions []int, argumentIdentity map[int]string) (map[int]runtime.HostArgumentTransactionDescriptor, error) {
	descriptors := make(map[int]runtime.HostArgumentTransactionDescriptor)
	var coordinatorID, domain string
	hasTransaction := false
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 || parameterIndex >= len(parameters) || parameters[parameterIndex] == nil ||
			parameters[parameterIndex].Passing != ast.ByRef || supplied[inputIndex].Value.Kind() == runtime.MissingKind {
			continue
		}
		reference := supplied[inputIndex].Reference
		if isNilHostArgumentReference(reference) {
			return nil, fmt.Errorf("%w: ByRef argument %d has a nil Host reference", ErrUnsupportedArgument, inputIndex+1)
		}
		provider, ok := reference.(runtime.HostArgumentTransactionReference)
		if !ok {
			if hasTransaction {
				return nil, fmt.Errorf("%w: every ByRef location in a Host transaction invocation must provide a transaction descriptor", ErrUnsupportedArgument)
			}
			continue
		}
		descriptor, err := sampleHostArgumentTransactionDescriptor(provider)
		if err != nil {
			return nil, fmt.Errorf("sample Host transaction descriptor for argument %d: %w", inputIndex+1, err)
		}
		if isNilHostTransactionCoordinator(descriptor.Coordinator) || descriptor.CoordinatorID == "" || descriptor.DomainIdentity == "" ||
			descriptor.Location.Identity == "" || isNilHostTransactionHandle(descriptor.Location.Handle) {
			return nil, fmt.Errorf("%w: incomplete Host transaction descriptor for argument %d", ErrUnsupportedArgument, inputIndex+1)
		}
		// Validate every descriptor's coordinator, not only the first one.
		// Matching CoordinatorID strings supplied by wrappers are not proof
		// that each referenced coordinator actually identifies itself that way.
		coordinatorIdentity, identityErr := sampleHostTransactionCoordinatorIdentity(descriptor.Coordinator)
		if identityErr != nil {
			return nil, fmt.Errorf("sample Host transaction coordinator identity for argument %d: %w", inputIndex+1, identityErr)
		}
		if coordinatorIdentity != descriptor.CoordinatorID {
			return nil, fmt.Errorf("%w: Host transaction coordinator identity mismatch for argument %d", ErrUnsupportedArgument, inputIndex+1)
		}
		canonicalIdentity := argumentIdentity[inputIndex]
		if canonicalIdentity == "" || canonicalIdentity != descriptor.Location.Identity {
			return nil, fmt.Errorf("%w: Host transaction location identity for argument %d must match its canonical ByRef identity", ErrUnsupportedArgument, inputIndex+1)
		}
		if !hasTransaction {
			hasTransaction = true
			coordinatorID, domain = descriptor.CoordinatorID, descriptor.DomainIdentity
		} else if descriptor.CoordinatorID != coordinatorID || descriptor.DomainIdentity != domain {
			return nil, fmt.Errorf("%w: one VBA invocation cannot span multiple Host transaction coordinators or domains", ErrUnsupportedArgument)
		}
		descriptors[inputIndex] = descriptor
	}
	if hasTransaction {
		for inputIndex, parameterIndex := range positions {
			if parameterIndex >= 0 && parameterIndex < len(parameters) && parameters[parameterIndex] != nil &&
				parameters[parameterIndex].Passing == ast.ByRef && supplied[inputIndex].Value.Kind() != runtime.MissingKind {
				if _, ok := descriptors[inputIndex]; !ok {
					return nil, fmt.Errorf("%w: ByRef argument %d is outside the declared Host transaction", ErrUnsupportedArgument, inputIndex+1)
				}
			}
		}
	}
	return descriptors, nil
}

func sampleHostArgumentTransactionDescriptor(provider runtime.HostArgumentTransactionReference) (descriptor runtime.HostArgumentTransactionDescriptor, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicErr := error(&HostArgumentCapabilityPanicError{Capability: "transaction descriptor", Value: recovered})
			if cause, ok := recovered.(error); ok {
				err = errors.Join(panicErr, cause)
				return
			}
			err = panicErr
		}
	}()
	return provider.HostArgumentTransactionDescriptor()
}

func beginHostArgumentTransaction(owner *EvaluationContext, ctx context.Context, descriptors map[int]runtime.HostArgumentTransactionDescriptor, operation *runtime.HostArgumentTransactionOperation) (*hostArgumentTransactionScope, error) {
	if ctx == nil { ctx = context.Background() }
	if len(descriptors) == 0 {
		if operation != nil {
			return nil, fmt.Errorf("%w: recoverable invocation requires at least one transactional Host ByRef location", ErrUnsupportedArgument)
		}
		return nil, nil
	}
	byIdentity := make(map[string]runtime.HostArgumentTransactionLocation, len(descriptors))
	var coordinator runtime.HostArgumentTransactionCoordinator
	var coordinatorID string
	var domain string
	inputIndexes := make([]int, 0, len(descriptors))
	for inputIndex := range descriptors { inputIndexes = append(inputIndexes, inputIndex) }
	sort.Ints(inputIndexes)
	for _, inputIndex := range inputIndexes {
		descriptor := descriptors[inputIndex]
		if coordinator == nil {
			coordinator = descriptor.Coordinator
			coordinatorID = descriptor.CoordinatorID
			domain = descriptor.DomainIdentity
		}
		// Multiple ByRef arguments may alias one Host location. Keep the
		// first argument's opaque handle as the canonical transaction handle;
		// map iteration must never make this choice nondeterministic.
		if _, exists := byIdentity[descriptor.Location.Identity]; !exists {
			byIdentity[descriptor.Location.Identity] = descriptor.Location
		}
	}
	identities := make([]string, 0, len(byIdentity))
	for identity := range byIdentity {
		identities = append(identities, identity)
	}
	sort.Strings(identities)
	locations := make([]runtime.HostArgumentTransactionLocation, 0, len(identities))
	for _, identity := range identities {
		locations = append(locations, byIdentity[identity])
	}
	var tx runtime.HostArgumentTransaction
	var err error
	if operation != nil {
		if operationCoordinator, ok := coordinator.(runtime.HostArgumentOperationCoordinator); ok {
			// Identity was validated and sampled during descriptor preflight.
			// Reuse that immutable snapshot rather than invoking adapter code
			// again while preparing the recoverable operation fingerprint.
			// Metadata is caller-owned input. Give the adapter an invocation-local
			// snapshot so a mutating implementation cannot alter caller memory or
			// change the bytes from which this invocation's fingerprint is derived.
			operationSnapshot := *operation
			operationSnapshot.Metadata = append([]byte(nil), operation.Metadata...)
			operationSnapshot.Fingerprint = fingerprintHostArgumentInvocation(coordinatorID, domain, operationSnapshot.OperationKind, operationSnapshot.ModuleName, operationSnapshot.ProcedureName, locations, operationSnapshot.Metadata)
			tx, err = callHostTransactionBeginOperation(ctx, operationCoordinator, domain, operationSnapshot, locations)
		} else {
			return nil, fmt.Errorf("%w: Host transaction coordinator does not support stable operation identities", ErrUnsupportedArgument)
		}
	} else {
		tx, err = callHostTransactionBegin(ctx, coordinator, domain, locations)
	}
	if err != nil {
		// Begin may allocate resources before discovering an initialization
		// failure and return both a transaction handle and an error. The
		// transaction was never successfully opened, so do not Rollback it;
		// Close the partial handle exactly once to release acquired resources.
		if !isNilHostArgumentTransaction(tx) {
			partialScope := &hostArgumentTransactionScope{
				ctx: ctx, transaction: tx, state: hostArgumentTransactionBeginFailed,
			}
			err = partialScope.finish(err)
			if cleanup := partialScope.retryCloseAfterFailure(); cleanup != nil {
				if owner == nil {
					err = errors.Join(err, errors.New("Host transaction Close failed without an EvaluationContext cleanup owner"))
				} else if retainErr := owner.RetainHostArgumentTransactionCleanup(cleanup); retainErr != nil {
					err = errors.Join(err, fmt.Errorf("retain partial Host transaction cleanup: %w", retainErr))
				} else {
				}
			}
		}
		return nil, fmt.Errorf("begin Host ByRef transaction: %w", err)
	}
	if isNilHostArgumentTransaction(tx) {
		return nil, fmt.Errorf("%w: Host transaction coordinator returned nil transaction", ErrUnsupportedArgument)
	}
	scope := &hostArgumentTransactionScope{ctx: ctx, transaction: tx, locations: make(map[int]runtime.HostArgumentTransactionLocation, len(descriptors)), stagedLocations: make(map[string]bool, len(byIdentity))}
	for inputIndex, descriptor := range descriptors {
		// Every alias must use the exact location descriptor declared to Begin,
		// not merely the same identity with a wrapper-specific opaque handle.
		scope.locations[inputIndex] = byIdentity[descriptor.Location.Identity]
	}
	return scope, nil
}

func fingerprintHostArgumentInvocation(coordinatorID, domain, operationKind, moduleName, procedureName string, locations []runtime.HostArgumentTransactionLocation, metadata []byte) string {
	hash := sha256.New()
	writeField := func(value string) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(value)))
		_, _ = hash.Write(size[:])
		_, _ = hash.Write([]byte(value))
	}
	writeField("govba-host-invocation-fingerprint-v1")
	writeField(coordinatorID)
	writeField(domain)
	writeField(operationKind)
	writeField(moduleName)
	writeField(procedureName)
	writeField(fmt.Sprint(len(locations)))
	for _, location := range locations {
		writeField(location.Identity)
	}
	var metadataSize [8]byte
	binary.BigEndian.PutUint64(metadataSize[:], uint64(len(metadata)))
	_, _ = hash.Write(metadataSize[:])
	_, _ = hash.Write(metadata)
	return hex.EncodeToString(hash.Sum(nil))
}

func callHostTransactionBeginOperation(
	ctx context.Context,
	coordinator runtime.HostArgumentOperationCoordinator,
	domain string,
	operation runtime.HostArgumentTransactionOperation,
	locations []runtime.HostArgumentTransactionLocation,
) (tx runtime.HostArgumentTransaction, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if cause, ok := recovered.(error); ok {
				err = fmt.Errorf("Host transaction BeginOperation panicked: %w", cause)
			} else {
				err = fmt.Errorf("Host transaction BeginOperation panicked: %v", recovered)
			}
		}
	}()
	return coordinator.BeginOperation(ctx, domain, operation, locations)
}

func callHostTransactionBegin(ctx context.Context, coordinator runtime.HostArgumentTransactionCoordinator, domain string, locations []runtime.HostArgumentTransactionLocation) (tx runtime.HostArgumentTransaction, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if cause, ok := recovered.(error); ok {
				err = fmt.Errorf("Host transaction Begin panicked: %w", cause)
				return
			}
			err = fmt.Errorf("Host transaction Begin panicked: %v", recovered)
		}
	}()
	return coordinator.Begin(ctx, domain, locations)
}

func (s *hostArgumentTransactionScope) ensureActive(operation string) error {
	if s == nil {
		return fmt.Errorf("Host transaction %s is invalid without an active transaction", operation)
	}
	if s.state != hostArgumentTransactionActive || s.closeAttempted {
		return fmt.Errorf("Host transaction %s is invalid in state %d (close attempted: %t)", operation, s.state, s.closeAttempted)
	}
	return nil
}

func (s *hostArgumentTransactionScope) read(inputIndex int) (value runtime.Variant, err error) {
	if err := s.ensureActive("read"); err != nil { return runtime.Variant{}, err }
	location, ok := s.locations[inputIndex]
	if !ok { return runtime.Variant{}, fmt.Errorf("Host transaction has no location for argument %d", inputIndex+1) }
	defer func() {
		if recovered := recover(); recovered != nil { err = hostTransactionPanicError("Read", recovered, false) }
	}()
	// Transaction adapters transfer an interpreter-owned snapshot. Do not
	// use Variant.Clone here: it strips native object leases. The receiving
	// hostProcedureStage records this snapshot for teardown after retaining
	// its original/current copies.
	value, err = s.transaction.Read(s.ctx, location)
	return value, err
}

func (s *hostArgumentTransactionScope) readArray(inputIndex int) (value runtime.Variant, metadata runtime.ArrayArgumentMetadata, err error) {
	if err := s.ensureActive("read array"); err != nil { return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, err }
	location, ok := s.locations[inputIndex]
	if !ok { return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, fmt.Errorf("Host transaction has no location for argument %d", inputIndex+1) }
	arrayTransaction, ok := s.transaction.(runtime.HostArgumentArrayTransaction)
	if !ok || isNilHostArrayTransaction(arrayTransaction) {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, fmt.Errorf("%w: Host transaction does not support atomic array reads", ErrUnsupportedArgument)
	}
	defer func() {
		if recovered := recover(); recovered != nil { err = hostTransactionPanicError("ReadArray", recovered, false) }
	}()
	// ReadArray transfers an owned snapshot and metadata default to the
	// interpreter. Preserve their native leases until the stage has retained
	// its own copies and registered these transferred values for teardown.
	value, metadata, err = arrayTransaction.ReadArray(s.ctx, location)
	return value, metadata, err
}

func (s *hostArgumentTransactionScope) reserveStage(location runtime.HostArgumentTransactionLocation, inputIndex int) error {
	if s.stagedLocations == nil {
		s.stagedLocations = make(map[string]bool)
	}
	if s.stagedLocations[location.Identity] {
		return fmt.Errorf("%w: Host transaction location %q was staged more than once (argument %d)", ErrUnsupportedArgument, location.Identity, inputIndex+1)
	}
	// Reserve before invoking adapter code: even a panic must not permit a
	// second Stage call against the same location in this transaction.
	s.stagedLocations[location.Identity] = true
	return nil
}

func (s *hostArgumentTransactionScope) stageArray(inputIndex int, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (err error) {
	if err := s.ensureActive("stage array"); err != nil { return err }
	if err := metadata.ValidateValue(value); err != nil {
		return fmt.Errorf("Host transaction array stage for argument %d violates its declaration snapshot: %w", inputIndex+1, err)
	}
	location, ok := s.locations[inputIndex]
	if !ok { return fmt.Errorf("Host transaction has no location for argument %d", inputIndex+1) }
	if err := s.reserveStage(location, inputIndex); err != nil { return err }
	arrayTransaction, ok := s.transaction.(runtime.HostArgumentArrayTransaction)
	if !ok || isNilHostArrayTransaction(arrayTransaction) {
		return fmt.Errorf("%w: Host transaction does not support atomic array staging", ErrUnsupportedArgument)
	}
	defer func() {
		if recovered := recover(); recovered != nil { err = hostTransactionPanicError("StageArray", recovered, false) }
	}()
	return arrayTransaction.StageArray(s.ctx, location, value.Clone(), metadata.Clone())
}

func (s *hostArgumentTransactionScope) stage(inputIndex int, value runtime.Variant) (err error) {
	if err := s.ensureActive("stage"); err != nil { return err }
	location, ok := s.locations[inputIndex]
	if !ok { return fmt.Errorf("Host transaction has no location for argument %d", inputIndex+1) }
	if err := s.reserveStage(location, inputIndex); err != nil { return err }
	defer func() {
		if recovered := recover(); recovered != nil { err = hostTransactionPanicError("Stage", recovered, false) }
	}()
	return s.transaction.Stage(s.ctx, location, value.Clone())
}

func (s *hostArgumentTransactionScope) commit() (err error) {
	// Cancellation observed after the final successful Stage but before the
	// terminal operation still permits a safe Rollback. Check it before
	// transitioning to CommitAttempted; after Commit is invoked, its outcome
	// may be unknown and no automatic Rollback or retry is safe.
	if s.state != hostArgumentTransactionActive || s.closeAttempted {
		return fmt.Errorf("Host transaction Commit is invalid in state %d (close attempted: %t)", s.state, s.closeAttempted)
	}
	if s.ctx != nil {
		if contextErr := s.ctx.Err(); contextErr != nil {
			return contextErr
		}
	}
	s.state = hostArgumentTransactionCommitAttempted
	s.commitAttempted = true
	defer func() {
		if recovered := recover(); recovered != nil {
			// A panic may happen after the adapter's publication point. The
			// outcome is unknown, so do not issue another terminal operation.
			s.state = hostArgumentTransactionCommitOutcomeUnknown
			s.commitOutcomeUnknown = true
			err = hostTransactionPanicError("Commit", recovered, true)
			s.commitErr = err
		}
	}()
	if err = s.transaction.Commit(s.ctx); err == nil {
		s.state = hostArgumentTransactionCommitted
		s.commitSucceeded = true
		return nil
	}
	if errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		s.state = hostArgumentTransactionCommitOutcomeUnknown
		s.commitOutcomeUnknown = true
	} else {
		s.state = hostArgumentTransactionCommitFailed
	}
	s.commitErr = err
	return err
}

func (s *hostArgumentTransactionScope) rollback() (err error) {
	if s == nil || s.state != hostArgumentTransactionActive || s.closeAttempted { return nil }
	s.rollbackAttempted = true
	defer func() {
		if recovered := recover(); recovered != nil {
			s.state = hostArgumentTransactionRollbackFailed
			err = hostTransactionPanicError("Rollback", recovered, false)
			s.rollbackErr = err
		}
	}()
	cleanupBase := s.ctx
	if cleanupBase == nil {
		cleanupBase = context.Background()
	}
	cleanupContext := context.WithoutCancel(cleanupBase)
	err = s.transaction.Rollback(cleanupContext)
	if err != nil {
		s.state = hostArgumentTransactionRollbackFailed
		s.rollbackErr = err
		return err
	}
	s.state = hostArgumentTransactionRolledBack
	s.rollbackSucceeded = true
	return nil
}

func (s *hostArgumentTransactionScope) close() (err error) {
	if s == nil {
		return nil
	}
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	if s.closeAttempted {
		return nil
	}
	s.closeAttempted = true
	err = callHostTransactionClose(s.transaction)
	if err != nil {
		s.closeErr = err
		return err
	}
	s.closeSucceeded = true
	return nil
}

// retryCloseAfterFailure returns a stable, idempotent cleanup callback only
// when the terminal Close attempt failed. The callback owns the same adapter
// handle and remains retryable until Close succeeds.
func (s *hostArgumentTransactionScope) retryCloseAfterFailure() func() error {
	if s == nil {
		return nil
	}
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	if s.closeSucceeded || s.closeErr == nil || isNilHostArgumentTransaction(s.transaction) {
		return nil
	}
	tx := s.transaction
	return func() error {
		s.closeMu.Lock()
		defer s.closeMu.Unlock()
		if s.closeSucceeded {
			return nil
		}
		err := callHostTransactionClose(tx)
		if err != nil {
			s.closeErr = fmt.Errorf("retry Host transaction Close: %w", err)
			return s.closeErr
		}
		s.closeSucceeded = true
		s.closeErr = nil
		return nil
	}
}

func callHostTransactionClose(tx runtime.HostArgumentTransaction) (err error) {
	if isNilHostArgumentTransaction(tx) {
		return nil
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = hostTransactionPanicError("Close", recovered, false)
		}
	}()
	return tx.Close()
}

func (s *hostArgumentTransactionScope) finish(primary error) error {
	if s == nil {
		return primary
	}
	s.rollback()
	s.close()
	if primary == nil && s.commitErr == nil && s.rollbackErr == nil && s.closeErr == nil {
		return nil
	}
	return &HostArgumentTransactionError{Outcome: HostArgumentTransactionOutcome{
		State:                hostArgumentTransactionStateName(s.state),
		CommitAttempted:      s.commitAttempted,
		CommitSucceeded:      s.commitSucceeded,
		CommitOutcomeUnknown: s.commitOutcomeUnknown,
		CommitError:          s.commitErr,
		RollbackAttempted:    s.rollbackAttempted,
		RollbackSucceeded:    s.rollbackSucceeded,
		RollbackError:        s.rollbackErr,
		CloseAttempted:       s.closeAttempted,
		CloseSucceeded:       s.closeSucceeded,
		CloseError:           s.closeErr,
		PrimaryError:         primary,
	}}
}

func hostArgumentTransactionStateName(state hostArgumentTransactionState) HostArgumentTransactionState {
	switch state {
	case hostArgumentTransactionActive:
		return HostArgumentTransactionStateActive
	case hostArgumentTransactionCommitAttempted:
		return HostArgumentTransactionStateCommitAttempted
	case hostArgumentTransactionCommitted:
		return HostArgumentTransactionStateCommitted
	case hostArgumentTransactionRolledBack:
		return HostArgumentTransactionStateRolledBack
	case hostArgumentTransactionBeginFailed:
		return HostArgumentTransactionStateBeginFailed
	case hostArgumentTransactionRollbackFailed:
		return HostArgumentTransactionStateRollbackFailed
	case hostArgumentTransactionCommitFailed:
		return HostArgumentTransactionStateCommitFailed
	case hostArgumentTransactionCommitOutcomeUnknown:
		return HostArgumentTransactionStateCommitOutcomeUnknown
	default:
		return HostArgumentTransactionState("invalid")
	}
}

func isNilHostTransactionCoordinator(coordinator runtime.HostArgumentTransactionCoordinator) bool {
	if coordinator == nil { return true }
	value := reflect.ValueOf(coordinator)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

func sampleHostTransactionCoordinatorIdentity(coordinator runtime.HostArgumentTransactionCoordinator) (identity string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if cause, ok := recovered.(error); ok {
				err = fmt.Errorf("Host transaction Coordinator.Identity panicked: %w", cause)
				return
			}
			err = fmt.Errorf("Host transaction Coordinator.Identity panicked: %v", recovered)
		}
	}()
	return coordinator.Identity(), nil
}

func isNilHostTransactionHandle(handle any) bool {
	if handle == nil { return true }
	value := reflect.ValueOf(handle)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

func isNilHostArgumentTransaction(transaction runtime.HostArgumentTransaction) bool {
	if transaction == nil { return true }
	value := reflect.ValueOf(transaction)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

func isNilHostArrayTransaction(transaction runtime.HostArgumentArrayTransaction) bool {
	if transaction == nil { return true }
	value := reflect.ValueOf(transaction)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}
