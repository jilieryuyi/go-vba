package interpreter

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

var (
	ErrDuplicateVariable         = errors.New("VBA variable already declared")
	ErrUnknownVariable           = errors.New("unknown VBA variable")
	ErrConstantAssignment        = errors.New("cannot assign to VBA constant")
	ErrInvalidAssignment         = errors.New("invalid VBA assignment kind or target")
	ErrEnvironmentClosing        = errors.New("VBA environment teardown is already in progress")
	ErrEnvironmentClosed         = errors.New("VBA environment is already closed")
	ErrVariableBusy              = errors.New("VBA variable is already being accessed")
	ErrEnvironmentCleanupPending = errors.New("VBA environment cleanup obligations remain; teardown is retryable")
	ErrEnvironmentParentClosed   = errors.New("VBA parent environment is already closed")
	ErrEnvironmentBorrowCycle    = errors.New("VBA ByRef Environment dependency would create a lifecycle cycle")
	ErrObjectTypeMismatch        = errors.New("VBA object type mismatch")
	ErrUDTTypeMismatch           = errors.New("VBA user-defined type mismatch")
	errAssignmentCommitted       = errors.New("VBA assignment committed before cleanup error")
)

var nextEnvironmentDispatchOrder atomic.Uint64

// environmentBorrowGraphMu serializes cross-Environment ByRef dependency edges.
var environmentBorrowGraphMu sync.Mutex

type environmentLValueCleanup struct {
	value    runtime.Variant
	token    *CleanupDependencyToken
	hasValue bool
}

type Environment struct {
	dispatchOrder   uint64
	dispatchMu      sync.RWMutex
	lvalueCleanupMu sync.Mutex
	cleanupTokenMu  sync.Mutex
	values          map[string]*variable
	order           []*variable
	parent          *Environment
	childrenMu      sync.Mutex
	children        map[*Environment]struct{}
	// borrowers are Environments that hold ByRef aliases to cells owned here.
	// Protected by childrenMu so Close and BindReference agree on admission.
	borrowers map[*Environment]struct{}
	// borrowedOwners records the owners this Environment must keep alive until
	// its own teardown has completed successfully. Mutated under dispatchMu.
	borrowedOwners      map[*Environment]struct{}
	closeComplete       atomic.Bool
	closeAttemptsMu     sync.Mutex
	closeAttempts       int
	parentErr           error
	closed              bool
	closing             bool
	lvalueCleanup       []environmentLValueCleanup
	cleanupDependencies *CleanupDependencyRegistry
	// contextCleanupToken travels with this Environment across failed Close retries.
	// cleanupTokenMu protects attachment when an Environment is presented to multiple contexts.
	contextCleanupToken    *CleanupDependencyToken
	contextCleanupRegistry *CleanupDependencyRegistry
	contextCleanupTokenProvisional bool
	pendingCloneCleanupMu  sync.Mutex
	pendingCloneCleanup    []*runtime.PendingObjectReferenceCleanup
	pendingCloneCleanupSet map[*runtime.PendingObjectReferenceCleanup]struct{}
	objectReferenceOwnerMu sync.Mutex
	objectReferenceOwner   *runtime.ObjectReferenceOwnerToken
	ownerContext           *EvaluationContext
}

type assignmentCommittedError struct {
	cause error
}

func (e *assignmentCommittedError) Error() string {
	if e == nil || e.cause == nil {
		return ""
	}
	return e.cause.Error()
}

func (e *assignmentCommittedError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *assignmentCommittedError) Is(target error) bool {
	return target == errAssignmentCommitted
}

func markAssignmentCommitted(err error) error {
	if err == nil {
		return nil
	}
	return &assignmentCommittedError{cause: err}
}

type variable struct {
	// accessMu serializes writes with reads to this storage cell. Environment
	// leases protect the cell's lifetime; this lock protects its mutable value
	// and metadata. TryLock avoids deadlocks when Host callbacks re-enter the
	// same variable through Get/Assign.
	accessMu                      sync.RWMutex
	name                          string
	proxyContext                  *EvaluationContext
	value                         runtime.Variant
	dispatchRevision              atomic.Uint64
	sharedDispatchRevision        *atomic.Uint64
	externalDispatchRevision      func() (uint64, error)
	readDispatchSnapshot          func() (runtime.Variant, uint64, error)
	constant                      bool
	declaredKind                  runtime.Kind
	hasDeclaredKind               bool
	declaredVariant               bool
	declaredObjectType            string
	declaredObjectIdentity        string
	arrayElementObjectType        string
	arrayElementObjectIdentity    string
	declaredUDTType               string
	declaredUDTIdentity           string
	declaredEnumType              string
	declaredEnumIdentity          string
	allowIdentitylessUDT          bool
	arrayFixed                    bool
	arrayDeclared                 bool
	arrayRank                     int
	arrayRankMutableAlias         bool
	arrayElementDefault           runtime.Variant
	arrayElementFixedStringLength int
	fixedStringLength             int
	readValue                     func() (runtime.Variant, error)
	// propertyGetLocation marks a getter-backed logical property proxy. When
	// used as a Property Set's assigned ByRef value it is an r-value snapshot,
	// not caller storage; ordinary field/member proxies remain aliasable.
	propertyGetLocation            bool
	writeValue                    func(runtime.Variant, ast.AssignmentKind) error
	// withEventsTarget points at the storage cell a WithEvents field proxy
	// forwards to. bindWithEvents resolves the proxy back to this cell so a
	// caller that passes the published field cell cannot re-enter the same
	// field reservation.
	withEventsTarget     *variable
	refreshByRefValue    bool
	referenceIdentity    any
	ownerEnvironment     *Environment
	temporary            bool
	// admittedTransaction marks a Host ByRef parameter cell created by a
	// class-member invocation that the Context admitted before teardown began.
	// Such a cell still has to publish its final snapshot after Close seals
	// admission, so it keeps using the admitted-operation boundary.
	admittedTransaction  bool
	ownsObjectReferences bool
	pendingObjectCleanup []runtime.Variant
	// pendingObjectCleanupInFlight keeps detached Release batches visible to diagnostics.
	// It is a count (rather than a slice) so nested/reentrant retries compose safely.
	pendingObjectCleanupInFlight int
	pendingCloneCleanup          []*runtime.PendingObjectReferenceCleanup
	pendingCloneCleanupSet       map[*runtime.PendingObjectReferenceCleanup]struct{}
}

// variableStoragePath identifies proxy cells reconstructed for the same
// underlying l-value. Parent identities are stable pointers or nested paths.
type variableStoragePath struct {
	parent  any
	segment string
}

// stagedCopy detaches the cell metadata so a caller can probe an assignment
// without mutating or publishing to the real storage cell. The access lock and
// the private dispatch revision counter are intentionally not carried over: the
// staged copy is never shared, and copying a lock would both trip copylocks and
// alias the original cell's mutual exclusion.
func (v *variable) stagedCopy() *variable {
	if v == nil {
		return nil
	}
	return &variable{
		name:                          v.name,
		proxyContext:                  v.proxyContext,
		value:                         v.value,
		sharedDispatchRevision:        v.sharedDispatchRevision,
		externalDispatchRevision:      v.externalDispatchRevision,
		readDispatchSnapshot:          v.readDispatchSnapshot,
		constant:                      v.constant,
		declaredKind:                  v.declaredKind,
		hasDeclaredKind:               v.hasDeclaredKind,
		declaredVariant:               v.declaredVariant,
		declaredObjectType:            v.declaredObjectType,
		declaredObjectIdentity:        v.declaredObjectIdentity,
		arrayElementObjectType:        v.arrayElementObjectType,
		arrayElementObjectIdentity:    v.arrayElementObjectIdentity,
		declaredUDTType:               v.declaredUDTType,
		declaredUDTIdentity:           v.declaredUDTIdentity,
		declaredEnumType:              v.declaredEnumType,
		declaredEnumIdentity:          v.declaredEnumIdentity,
		allowIdentitylessUDT:          v.allowIdentitylessUDT,
		arrayFixed:                    v.arrayFixed,
		arrayDeclared:                 v.arrayDeclared,
		arrayRank:                     v.arrayRank,
		arrayRankMutableAlias:         v.arrayRankMutableAlias,
		arrayElementDefault:           v.arrayElementDefault,
		arrayElementFixedStringLength: v.arrayElementFixedStringLength,
		fixedStringLength:             v.fixedStringLength,
		readValue:                     v.readValue,
		propertyGetLocation:            v.propertyGetLocation,
		writeValue:                    v.writeValue,
		withEventsTarget:              v.withEventsTarget,
		refreshByRefValue:             v.refreshByRefValue,
		referenceIdentity:             v.referenceIdentity,
		ownerEnvironment:              v.ownerEnvironment,
		temporary:                     v.temporary,
		admittedTransaction:           v.admittedTransaction,
		ownsObjectReferences:          v.ownsObjectReferences,
		pendingObjectCleanup:          v.pendingObjectCleanup,
		pendingObjectCleanupInFlight:  v.pendingObjectCleanupInFlight,
		pendingCloneCleanup:           v.pendingCloneCleanup,
		pendingCloneCleanupSet:        v.pendingCloneCleanupSet,
	}
}

func (v *variable) storageIdentity() any {
	if v == nil {
		return nil
	}
	if v.referenceIdentity != nil {
		return v.referenceIdentity
	}
	return v
}

// revisionCounter selects the shared counter for proxy cells and the embedded
// counter for ordinary Environment-owned variables.
func (v *variable) revisionCounter() *atomic.Uint64 {
	if v == nil {
		return nil
	}
	if v.sharedDispatchRevision != nil {
		return v.sharedDispatchRevision
	}
	return &v.dispatchRevision
}

// currentDispatchRevision prefers a Host-owned revision when the proxy exposes
// one. This makes out-of-band Host mutations visible to Automation snapshots;
// the Host provider is responsible for advancing its revision on every write.
func (v *variable) currentDispatchRevision() (uint64, error) {
	if v == nil {
		return 0, ErrUnknownVariable
	}
	// A Host-owned revision provider is an external callback just like proxy
	// reads and writes. Keep Context teardown from racing a direct revision
	// query, including callers that do not go through currentDispatchSnapshot.
	releaseContext, err := v.acquireContextOperationLease()
	if err != nil {
		return 0, err
	}
	defer releaseContext()
	if v.proxyContext != nil {
		if err := v.ensureAdmittedOpen(); err != nil {
			return 0, err
		}
	}
	if v.externalDispatchRevision != nil {
		return v.externalDispatchRevision()
	}
	return v.revisionCounter().Load(), nil
}

// publishStagedAliasGroup updates every parameter cell backed by one Host
// ByRef staging location. The assigning cell has already advanced its revision
// in assignValue; sibling aliases advance exactly once as their snapshots move.
func publishStagedAliasGroup(cells []*variable, writer *variable, value runtime.Variant) error {
	// Acquire every sibling's lifecycle lease and access lock before changing
	// any snapshot. A per-cell publish can leave the alias group inconsistent
	// when an earlier cell is updated but a later cell is busy.
	releases := make([]func(), 0, len(cells))
	locked := make([]*variable, 0, len(cells))
	seen := make(map[*variable]struct{}, len(cells))
	defer func() {
		for i := len(locked) - 1; i >= 0; i-- {
			locked[i].accessMu.Unlock()
		}
		for i := len(releases) - 1; i >= 0; i-- {
			releases[i]()
		}
	}()

	for _, cell := range cells {
		if cell == nil || cell == writer {
			continue
		}
		if _, exists := seen[cell]; exists {
			continue
		}
		seen[cell] = struct{}{}

		releaseContext, err := cell.acquireContextOperationLease()
		if err != nil {
			return err
		}
		releases = append(releases, releaseContext)
		if cell.proxyContext != nil {
			if err := cell.ensureAdmittedOpen(); err != nil {
				return err
			}
		}
		if !cell.accessMu.TryLock() {
			return ErrVariableBusy
		}
		locked = append(locked, cell)
	}

	// assignValue holds the writer's access lock while invoking this callback
	// and has already advanced its revision. Publish the local snapshot for
	// every writer shape; getter-backed proxies may ignore it on reads, but
	// keeping the cached cell state coherent is still required by alias-group
	// publication. Do not advance the writer revision a second time.
	if writer != nil {
		writer.value = value.Clone()
	}
	// Once all siblings are locked, the whole alias group can be published
	// without a partial-update failure.
	for _, cell := range locked {
		cell.value = value.Clone()
		cell.revisionCounter().Add(1)
	}
	return nil
}

// publishStagedAliasSnapshot mirrors a host ByRef group's staged value into a
// parameter cell. A cell whose assignValue initiated the write has already
// advanced its revision; every other alias must advance its own revision when
// its observable snapshot changes.
func (v *variable) acquireContextOperationLease() (func(), error) {
	if v == nil || v.proxyContext == nil {
		return func() {}, nil
	}
	if v.admittedTransaction {
		return v.proxyContext.beginAdmittedOperation()
	}
	return v.proxyContext.beginOperation()
}

// ensureAdmittedOpen applies the Context admission rule that matches this
// cell: an admitted Host ByRef transaction only stops at completion, while an
// ordinary cell also stops once Close seals admission.
func (v *variable) ensureAdmittedOpen() error {
	if v == nil || v.proxyContext == nil {
		return nil
	}
	if v.admittedTransaction {
		return v.proxyContext.ensureOpenForAdmittedOperation()
	}
	return v.proxyContext.ensureOpen()
}

func (v *variable) publishStagedAliasSnapshot(value runtime.Variant, advanceRevision bool) error {
	if v == nil {
		return nil
	}
	// Alias publication mutates a retained parameter cell even though it does
	// not invoke the Host callback itself. Keep it behind the same Context
	// lifetime boundary as ordinary reads and writes.
	releaseContext, err := v.acquireContextOperationLease()
	if err != nil {
		return err
	}
	defer releaseContext()
	if v.proxyContext != nil {
		if err := v.ensureAdmittedOpen(); err != nil {
			return err
		}
	}
	// Publication can be triggered by another alias while this cell is being
	// read or written. Never wait here: publication may run from a writeValue
	// callback while the initiating cell's accessMu is already held.
	if !v.accessMu.TryLock() {
		return ErrVariableBusy
	}
	defer v.accessMu.Unlock()
	// Use the ordinary owned-value replacement path: a staged alias snapshot
	// is an independently owned graph, and replacing it must release the
	// previous graph (retaining failed Releases on this cell for retry).
	if err := v.replaceOwnedValue(value); err != nil {
		return err
	}
	if advanceRevision {
		v.revisionCounter().Add(1)
	}
	return nil
}

// currentDispatchSnapshot reads a proxy value and its revision as one
// lifecycle operation. Snapshot callbacks can reach Host storage directly,
// so they must enforce the owning EvaluationContext guard just like ordinary
// variable reads do.
func (v *variable) currentDispatchSnapshot() (runtime.Variant, uint64, error) {
	if v == nil {
		return runtime.Variant{}, 0, ErrUnknownVariable
	}
	releaseContext, err := v.acquireContextOperationLease()
	if err != nil {
		return runtime.Variant{}, 0, err
	}
	defer releaseContext()
	if v.proxyContext != nil {
		if err := v.ensureAdmittedOpen(); err != nil {
			return runtime.Variant{}, 0, err
		}
	}
	if v.readDispatchSnapshot != nil {
		value, revision, err := v.readDispatchSnapshot()
		if err != nil {
			return runtime.Variant{}, 0, err
		}
		return value.Clone(), revision, nil
	}
	value, err := v.currentValue()
	if err != nil {
		return runtime.Variant{}, 0, err
	}
	revision, err := v.currentDispatchRevision()
	if err != nil {
		return runtime.Variant{}, 0, err
	}
	return value, revision, nil
}

// acquireOwnerLease makes direct cell access obey the lifetime of the
// Environment that owns the storage. Most callers already hold an Environment
// lease; the nested read lease is intentional because internal ByRef paths can
// retain a cell pointer and call currentValue/assignValue directly.
func (v *variable) acquireOwnerLease() (func(), error) {
	if v == nil {
		return nil, ErrUnknownVariable
	}
	owner := v.ownerEnvironment
	if owner == nil {
		return func() {}, nil
	}
	if !owner.dispatchMu.TryRLock() {
		return nil, ErrEnvironmentClosing
	}
	if owner.closed || owner.closing {
		owner.dispatchMu.RUnlock()
		return nil, ErrEnvironmentClosed
	}
	return owner.dispatchMu.RUnlock, nil
}

func (v *variable) currentValue() (runtime.Variant, error) {
	if v == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	releaseContext, err := v.acquireContextOperationLease()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseContext()
	releaseOwner, err := v.acquireOwnerLease()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseOwner()
	if !v.accessMu.TryRLock() {
		return runtime.Variant{}, ErrVariableBusy
	}
	defer v.accessMu.RUnlock()
	if v.proxyContext != nil {
		if err := v.ensureAdmittedOpen(); err != nil {
			return runtime.Variant{}, err
		}
	}
	if v.readValue != nil {
		value, err := v.readValue()
		if err != nil {
			return runtime.Variant{}, err
		}
		// A proxy read may produce an independently owned graph (a class
		// Property Get retains its result before returning). Cloning it would
		// discard that ownership without releasing it, so only borrowed reads
		// are detached from their storage.
		if !runtime.HasOwnedObjectReferences(value) {
			value = value.Clone()
		}
		if v.declaredEnumType != "" && value.Kind() == runtime.LongKind {
			annotated, err := value.WithEnumType(v.declaredEnumType, v.declaredEnumIdentity)
			if err != nil {
				return runtime.Variant{}, err
			}
			value = annotated
		}
		return value, nil
	}
	value := v.value.Clone()
	if v.declaredEnumType != "" && value.Kind() == runtime.LongKind {
		annotated, err := value.WithEnumType(v.declaredEnumType, v.declaredEnumIdentity)
		if err != nil {
			return runtime.Variant{}, err
		}
		value = annotated
	}
	return value, nil
}

// currentKind reads only the storage kind needed by statement preflight.
// Unlike currentValue, it does not clone the stored Variant, so inspecting an
// array containing Automation references cannot trigger AddRef/Release work.
// Proxy-backed cells still have to invoke their getter; any independently
// owned result is closed before returning the kind.
func (v *variable) currentKind() (runtime.Kind, error) {
	if v == nil {
		return runtime.EmptyKind, ErrUnknownVariable
	}
	releaseContext, err := v.acquireContextOperationLease()
	if err != nil {
		return runtime.EmptyKind, err
	}
	defer releaseContext()
	releaseOwner, err := v.acquireOwnerLease()
	if err != nil {
		return runtime.EmptyKind, err
	}
	defer releaseOwner()
	if !v.accessMu.TryRLock() {
		return runtime.EmptyKind, ErrVariableBusy
	}
	defer v.accessMu.RUnlock()
	if v.proxyContext != nil {
		if err := v.ensureAdmittedOpen(); err != nil {
			return runtime.EmptyKind, err
		}
	}
	if v.readValue == nil {
		return v.value.Kind(), nil
	}
	value, err := v.readValue()
	if err != nil {
		return runtime.EmptyKind, err
	}
	kind := value.Kind()
	if runtime.HasOwnedObjectReferences(value) {
		if err := closeOwnedObjectReferencesSafely(value); err != nil {
			// Keep failed cleanup attached to the lifetime owner. Proxy cells
			// may not be registered in Environment.values, so transfer their
			// obligation to the owning EvaluationContext.
			if v.proxyContext != nil {
				v.proxyContext.pendingVariantCleanup = append(
					v.proxyContext.pendingVariantCleanup,
					v.proxyContext.trackVariantCleanup(value),
				)
			} else {
				v.pendingObjectCleanup = append(v.pendingObjectCleanup, value)
			}
			return runtime.EmptyKind, fmt.Errorf("release Erase preflight read: %w", err)
		}
	}
	return kind, nil
}

// currentOwnedValue returns a snapshot whose contained Automation references
// are owned by the caller: every nested reference is AddRef'd and must be
// matched by CloseOwnedObjectReferences. currentValue alone yields a borrowed
// graph, so a transaction that stages a whole replacement array must read
// through this form to keep the snapshots it defers release on balanced.
func (v *variable) currentOwnedValue() (runtime.Variant, error) {
	if v == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	// Keep both lifecycle owners alive across the read, clone, and cleanup
	// registration. Host member l-value proxy cells are not necessarily stored
	// in Environment.values, so their private variable cleanup queue is not
	// guaranteed to be visited by Environment.Close. Transfer failed temporary
	// graph cleanup to the EvaluationContext queue when one owns the proxy;
	// ordinary cells retain it locally.
	releaseContext, err := v.acquireContextOperationLease()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseContext()
	releaseOwner, err := v.acquireOwnerLease()
	if err != nil {
		return runtime.Variant{}, err
	}
	defer releaseOwner()

	retainFailedCleanup := func(pending runtime.Variant) {
		if v.proxyContext != nil {
			v.proxyContext.pendingVariantCleanup = append(
				v.proxyContext.pendingVariantCleanup,
				v.proxyContext.trackVariantCleanup(pending),
			)
			return
		}
		v.pendingObjectCleanup = append(v.pendingObjectCleanup, pending)
	}

	value, err := v.currentValue()
	if err != nil {
		return runtime.Variant{}, err
	}
	owned, cloneErr := cloneEnvironmentOwnedObjectReferences(v.ownerEnvironment, value)
	if cloneErr != nil {
		// A transient Host member proxy is not necessarily registered with its
		// Environment, so a failed partial-clone rollback must be owned by the
		// EvaluationContext just like a failed source Release below. The context
		// helper deduplicates in-flight handles and registers the dependency token.
		if v.proxyContext != nil {
			var pending *runtime.PendingObjectReferenceCleanup
			if errors.As(cloneErr, &pending) && pending != nil {
				v.proxyContext.retainPendingCloneCleanup(pending)
			}
		} else {
			v.retainPendingCloneCleanup(cloneErr)
		}
	}
	// Proxy reads may already return an independently owned graph (for
	// example, a Host Property Get result). currentOwnedValue adds a second,
	// caller-owned snapshot; release the read result after that clone so the
	// transaction does not leak one reference per object leaf.
	var sourceCloseErr error
	if runtime.HasOwnedObjectReferences(value) {
		sourceCloseErr = closeOwnedObjectReferencesSafely(value)
		if sourceCloseErr != nil {
			retainFailedCleanup(value)
		}
	}
	if cloneErr != nil || sourceCloseErr != nil {
		var ownedCloseErr error
		if cloneErr == nil {
			ownedCloseErr = closeOwnedObjectReferencesSafely(owned)
			if ownedCloseErr != nil {
				retainFailedCleanup(owned)
			}
		}
		return runtime.Variant{}, errors.Join(cloneErr, sourceCloseErr, ownedCloseErr)
	}
	return owned, nil
}
// prepareAssignment performs the deterministic, side-effect-free portion of
// VBA assignment validation and coercion. Proxy writes and object ownership
// changes remain in assignValue so callers can preflight a value without
// invoking host callbacks or mutating caller storage.
func isVBANumericKind(kind runtime.Kind) bool {
	switch kind {
	case runtime.ByteKind, runtime.IntegerKind, runtime.LongKind, runtime.LongLongKind,
		runtime.LongPtrKind, runtime.SingleKind, runtime.DoubleKind, runtime.CurrencyKind, runtime.DecimalKind:
		return true
	default:
		return false
	}
}

func (v *variable) prepareAssignment(value runtime.Variant, kind ast.AssignmentKind) (runtime.Variant, error) {
	if v == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	if v.constant {
		return runtime.Variant{}, fmt.Errorf("%w: %s", ErrConstantAssignment, v.name)
	}
	switch kind {
	case ast.LetAssignment:
		if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
			return runtime.Variant{}, fmt.Errorf("%w: Let cannot store an object reference", ErrInvalidAssignment)
		}
	case ast.SetAssignment:
		if value.Kind() != runtime.ObjectKind && value.Kind() != runtime.NothingKind {
			return runtime.Variant{}, fmt.Errorf("%w: Set requires an object reference or Nothing", ErrInvalidAssignment)
		}
	default:
		return runtime.Variant{}, ErrInvalidAssignment
	}
	if v.declaredUDTType != "" {
		if value.Kind() != runtime.UserDefinedKind {
			return runtime.Variant{}, fmt.Errorf("%w: variable %s requires UDT %s, got %s", ErrUDTTypeMismatch, v.name, v.declaredUDTType, value.Kind())
		}
		actual, err := value.UserDefinedTypeName()
		if err != nil || !strings.EqualFold(actual, v.declaredUDTType) {
			return runtime.Variant{}, fmt.Errorf("%w: variable %s requires UDT %s, got %s", ErrUDTTypeMismatch, v.name, v.declaredUDTType, actual)
		}
		if v.declaredUDTIdentity != "" {
			identity, identityErr := value.UserDefinedTypeIdentity()
			if identityErr != nil || (identity != v.declaredUDTIdentity && !(identity == "" && v.allowIdentitylessUDT)) {
				return runtime.Variant{}, fmt.Errorf("%w: variable %s requires UDT declaration %s, got %s", ErrUDTTypeMismatch, v.name, v.declaredUDTIdentity, identity)
			}
		}
	}
	// A typed UDT array stores its element declaration in
	// arrayElementDefault, not declaredUDTType (which describes scalar UDT
	// variables). Variant-returned arrays therefore need an element-wise
	// identity check before the replacement can be committed.
	if v.arrayDeclared && v.arrayElementDefault.Kind() == runtime.UserDefinedKind && value.Kind() == runtime.ArrayKind {
		if err := validateUDTArrayElementDeclaration(value, v.arrayElementDefault); err != nil {
			return runtime.Variant{}, fmt.Errorf("variable %s: %w", v.name, err)
		}
	}
	if kind == ast.SetAssignment {
		if err := validateObjectType(value, v.declaredObjectType); err != nil {
			return runtime.Variant{}, fmt.Errorf("%w: variable %s: %v", err, v.name, err)
		}
		if err := validateObjectTypeIdentity(value, v.declaredObjectType, v.declaredObjectIdentity); err != nil {
			return runtime.Variant{}, fmt.Errorf("%w: variable %s: %v", ErrObjectTypeMismatch, v.name, err)
		}
		if v.declaredObjectType != "" && value.Kind() == runtime.ObjectKind {
			viewed, err := interfaceViewValue(value, v.declaredObjectType)
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("%w: variable %s: %v", ErrObjectTypeMismatch, v.name, err)
			}
			value = viewed
		}
	}
	if v.fixedStringLength > 0 {
		normalized, err := normalizeFixedLengthString(value, v.fixedStringLength)
		if err != nil {
			return runtime.Variant{}, err
		}
		value = normalized
	} else if v.arrayElementFixedStringLength > 0 && value.Kind() == runtime.ArrayKind {
		normalized, err := normalizeFixedLengthStringArray(value, v.arrayElementFixedStringLength)
		if err != nil {
			return runtime.Variant{}, err
		}
		value = normalized
	} else if v.hasDeclaredKind {
		var converted runtime.Variant
		var err error
		if kind == ast.LetAssignment && isVBANumericKind(value.Kind()) && isVBANumericKind(v.declaredKind) {
			converted, err = runtime.LetCoerceNumeric(value, v.declaredKind)
		} else {
			converted, err = runtime.Convert(value, v.declaredKind)
		}
		if err != nil {
			return runtime.Variant{}, err
		}
		value = converted
	}
	if v.declaredEnumType != "" && value.Kind() == runtime.LongKind {
		annotated, err := value.WithEnumType(v.declaredEnumType, v.declaredEnumIdentity)
		if err != nil {
			return runtime.Variant{}, err
		}
		value = annotated
	}
	return value, nil
}

// validateUDTArrayElementDeclaration enforces the declared UDT identity of
// every element in a typed array. The outer Variant/Array value carries no
// declaration identity of its own, so checking only its Kind would allow a
// same-named Private UDT from another module to cross the assignment boundary.
func validateUDTArrayElementDeclaration(value, expectedDefault runtime.Variant) error {
	expectedName, err := expectedDefault.UserDefinedTypeName()
	if err != nil {
		return fmt.Errorf("%w: read declared UDT array element type: %v", ErrUDTTypeMismatch, err)
	}
	expectedIdentity, err := expectedDefault.UserDefinedTypeIdentity()
	if err != nil {
		return fmt.Errorf("%w: read declared UDT array element identity: %v", ErrUDTTypeMismatch, err)
	}
	bounds, err := value.ArrayBounds()
	if err != nil {
		return fmt.Errorf("%w: inspect UDT array bounds: %v", ErrUDTTypeMismatch, err)
	}
	if len(bounds) == 0 {
		return nil
	}
	indices := make([]int64, len(bounds))
	var visit func(int) error
	visit = func(dimension int) error {
		if dimension < len(bounds) {
			for index := bounds[dimension].Lower; ; index++ {
				indices[dimension] = index
				if err := visit(dimension + 1); err != nil {
					return err
				}
				if index == bounds[dimension].Upper {
					break
				}
			}
			return nil
		}
		element, elementErr := value.ArrayAt(indices)
		if elementErr != nil {
			return fmt.Errorf("%w: read UDT array element %v: %v", ErrUDTTypeMismatch, indices, elementErr)
		}
		var validationErr error
		if element.Kind() != runtime.UserDefinedKind {
			validationErr = fmt.Errorf("%w: UDT array element %v has kind %s, want %s", ErrUDTTypeMismatch, indices, element.Kind(), expectedName)
		} else {
			actualName, nameErr := element.UserDefinedTypeName()
			actualIdentity, identityErr := element.UserDefinedTypeIdentity()
			if nameErr != nil || identityErr != nil || !strings.EqualFold(actualName, expectedName) || actualIdentity != expectedIdentity {
				validationErr = fmt.Errorf("%w: UDT array element %v requires %s (%s), got %s (%s)", ErrUDTTypeMismatch, indices, expectedName, expectedIdentity, actualName, actualIdentity)
			}
		}
		return errors.Join(validationErr, closeOwnedObjectReferencesSafely(element))
	}
	return visit(0)
}

func (v *variable) assignValue(value runtime.Variant, kind ast.AssignmentKind) error {
	return v.assignValueWithOwnerLease(value, kind, true)
}

// assignValueUnderDispatchWriteLease commits a value for a caller that already
// holds this cell's Environment lifecycle exclusion through a dispatch write
// lease. The lease is the owner guard, so acquiring the nested owner read lease
// here would deadlock: sync.RWMutex is not reentrant.
func (v *variable) assignValueUnderDispatchWriteLease(value runtime.Variant, kind ast.AssignmentKind) error {
	return v.assignValueWithOwnerLease(value, kind, false)
}

func (v *variable) assignValueWithOwnerLease(value runtime.Variant, kind ast.AssignmentKind, acquireOwner bool) error {
	if v == nil {
		return ErrUnknownVariable
	}
	releaseContext, err := v.acquireContextOperationLease()
	if err != nil {
		return err
	}
	defer releaseContext()
	if acquireOwner {
		releaseOwner, err := v.acquireOwnerLease()
		if err != nil {
			return err
		}
		defer releaseOwner()
	}
	if !v.accessMu.TryLock() {
		return ErrVariableBusy
	}
	defer v.accessMu.Unlock()
	if v.proxyContext != nil {
		if err := v.ensureAdmittedOpen(); err != nil {
			return err
		}
	}
	prepared, err := v.prepareAssignment(value, kind)
	if err != nil {
		return err
	}
	// Revision advances for every accepted write attempt. Advancing before
	// invoking proxy/Host callbacks is conservative: even a callback that
	// partially mutates storage and then errors invalidates older snapshots.
	v.revisionCounter().Add(1)
	if v.writeValue != nil {
		return v.writeValue(prepared.Clone(), kind)
	}
	return v.replaceOwnedValue(prepared)
}

// replaceOwnedValue commits a new owned value before releasing the previous
// one. Failed releases remain attached to the cell so Environment.Close can
// retry them without losing the replacement.
func (v *variable) replaceOwnedValue(value runtime.Variant) error {
	next, err := cloneEnvironmentOwnedObjectReferences(v.ownerEnvironment, value)
	if err != nil {
		v.retainPendingCloneCleanup(err)
		return fmt.Errorf("retain object references for variable %s: %w", v.name, err)
	}
	previous := v.value
	hadPrevious := v.ownsObjectReferences
	v.value = next
	// The flag is the cell's cleanup obligation, not a record of having been
	// assigned: Environment.Close and temporary argument cleanup both release
	// and then empty any cell that claims ownership. Scalar payloads have
	// nothing to release, so claiming ownership of them would discard the
	// stored value.
	v.ownsObjectReferences = runtime.HasOwnedObjectReferences(next)
	if hadPrevious {
		if err := runtime.CloseOwnedObjectReferences(previous); err != nil {
			v.pendingObjectCleanup = append(v.pendingObjectCleanup, previous)
			return markAssignmentCommitted(fmt.Errorf("release previous object value for variable %s (replacement is committed): %w", v.name, err))
		}
	}
	if err := v.retryObjectCleanup(); err != nil {
		return markAssignmentCommitted(err)
	}
	return nil
}

// hasPendingCleanupObligations reports cleanup work appended by reentrant
// Host callbacks after a retry batch was detached.
func (v *variable) hasPendingCleanupObligations() bool {
	return v != nil && (len(v.pendingCloneCleanup) > 0 || len(v.pendingObjectCleanup) > 0 || v.pendingObjectCleanupInFlight > 0)
}

func (v *variable) retainPendingCloneCleanup(err error) {
	if v == nil || err == nil {
		return
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if errors.As(err, &pending) && pending != nil {
		// An error can be propagated after another cleanup owner has already
		// discharged the shared rollback handle. Do not resurrect that stale
		// handoff as a phantom Variable obligation.
		if _, _, complete := pending.Status(); complete {
			return
		}
		if v.pendingCloneCleanupSet == nil {
			v.pendingCloneCleanupSet = make(map[*runtime.PendingObjectReferenceCleanup]struct{})
		}
		if _, exists := v.pendingCloneCleanupSet[pending]; exists {
			return
		}
		v.pendingCloneCleanupSet[pending] = struct{}{}
		v.pendingCloneCleanup = append(v.pendingCloneCleanup, pending)
	}
}

// retryPendingCloneCleanupSafely converts a panic from a Host Release callback
// into a retryable cleanup error. The pending handle retains any reference
// whose release did not complete.
func retryPendingCloneCleanupSafely(cleanup *runtime.PendingObjectReferenceCleanup) (result error) {
	if cleanup == nil {
		return nil
	}
	completed := false
	defer func() {
		if !completed {
			result = interpreterCallbackPanic("pending object-reference cleanup panicked", recover())
		}
	}()
	result = cleanup.Retry()
	completed = true
	return result
}

func (v *variable) retryObjectCleanup() error {
	if v == nil {
		return nil
	}
	var result error
	// Detach before invoking Host Release callbacks. A callback may register
	// another failed clone cleanup on this variable; it must not overwrite the
	// active batch or be erased when the older batch is committed.
	batch := v.pendingCloneCleanup
	v.pendingCloneCleanup = nil
	pendingClone := make([]*runtime.PendingObjectReferenceCleanup, 0, len(batch))
	for _, cleanup := range batch {
		if cleanup == nil {
			continue
		}
		if err := retryPendingCloneCleanupSafely(cleanup); err != nil {
			pendingClone = append(pendingClone, cleanup)
			result = errors.Join(result, err)
		} else {
			delete(v.pendingCloneCleanupSet, cleanup)
		}
	}
	// Older failed entries retain FIFO priority over work registered by a
	// reentrant callback while this batch was being drained.
	v.pendingCloneCleanup = append(pendingClone, v.pendingCloneCleanup...)
	// Detach object cleanup entries as well: a Release callback can re-enter
	// this variable and append another pending object obligation.
	objectBatch := v.pendingObjectCleanup
	v.pendingObjectCleanup = nil
	v.pendingObjectCleanupInFlight += len(objectBatch)
	defer func() {
		v.pendingObjectCleanupInFlight -= len(objectBatch)
		if v.pendingObjectCleanupInFlight < 0 {
			// Keep diagnostics fail-safe if an internal caller violates retry ownership.
			v.pendingObjectCleanupInFlight = 0
		}
	}()
	if len(objectBatch) == 0 {
		return result
	}
	remaining := make([]runtime.Variant, 0, len(objectBatch))
	// Release in reverse acquisition order, matching composite Variant cleanup.
	for i := len(objectBatch) - 1; i >= 0; i-- {
		pending := objectBatch[i]
		if err := closeOwnedObjectReferencesSafely(pending); err != nil {
			remaining = append(remaining, pending)
			result = errors.Join(result, err)
		}
	}
	// Keep the original acquisition order so each retry again walks backward.
	for left, right := 0, len(remaining)-1; left < right; left, right = left+1, right-1 {
		remaining[left], remaining[right] = remaining[right], remaining[left]
	}
	v.pendingObjectCleanup = append(remaining, v.pendingObjectCleanup...)
	return result
}

// validateObjectTypeIdentity prevents a same-named Class from another
// referenced VBA project from satisfying an identity-bound declaration.
func validateObjectTypeIdentity(value runtime.Variant, expectedType, expectedIdentity string) error {
	if expectedIdentity == "" || value.Kind() == runtime.NothingKind {
		return nil
	}
	if value.Kind() != runtime.ObjectKind {
		return fmt.Errorf("%w: expected object identity %s, got %s", ErrObjectTypeMismatch, expectedIdentity, value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		return err
	}
	// A declared interface has its own project identity, while an implementing
	// object's VBATypeIdentity identifies its concrete class. Those identities
	// are intentionally different. Type compatibility has already been
	// established by validateObjectType; do not compare a concrete class
	// identity against an interface declaration identity.
	if expectedType != "" {
		if _, ok := object.(*classInterfaceView); ok {
			return nil
		}
		if _, ok := object.(*externalInterfaceView); ok {
			return nil
		}
		if typedObject, ok := object.(runtime.ObjectTypeProvider); ok &&
			!strings.EqualFold(typedObject.VBATypeName(), expectedType) {
			if interfaces, supported := object.(runtime.ObjectInterfaceProvider); supported && interfaces.ImplementsVBAType(expectedType) {
				return nil
			}
		}
	}
	// A concrete Class that implements the declared interface satisfies the
	// interface's declaration identity: the slot asks for that contract, not
	// for an instance whose own class is the contract.
	if membership, supported := object.(interface {
		ImplementsVBATypeIdentity(string) bool
	}); supported && membership.ImplementsVBATypeIdentity(expectedIdentity) {
		return nil
	}
	typed, ok := object.(interface{ VBATypeIdentity() string })
	if !ok {
		return fmt.Errorf("%w: expected object identity %s, got object without VBA type identity", ErrObjectTypeMismatch, expectedIdentity)
	}
	actual := typed.VBATypeIdentity()
	if actual != expectedIdentity {
		return fmt.Errorf("%w: expected object identity %s, got %s", ErrObjectTypeMismatch, expectedIdentity, actual)
	}
	return nil
}

func validateObjectType(value runtime.Variant, expected string) error {
	if expected == "" || value.Kind() == runtime.NothingKind {
		return nil
	}
	if value.Kind() != runtime.ObjectKind {
		return fmt.Errorf("%w: expected object %s, got %s", ErrObjectTypeMismatch, expected, value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		return err
	}
	typed, ok := object.(runtime.ObjectTypeProvider)
	if ok && strings.EqualFold(typed.VBATypeName(), expected) {
		return nil
	}
	if interfaces, supported := object.(runtime.ObjectInterfaceProvider); supported && interfaces.ImplementsVBAType(expected) {
		return nil
	}
	actual := "untyped host object"
	if ok {
		actual = typed.VBATypeName()
	}
	return fmt.Errorf("%w: expected %s, got %s", ErrObjectTypeMismatch, expected, actual)
}

func NewEnvironment() *Environment {
	return &Environment{dispatchOrder: nextEnvironmentDispatchOrder.Add(1), values: make(map[string]*variable)}
}

// attachToParent installs the lexical parent edge for a newly-created,
// previously unparented Environment. It must be called before the child is
// published to execution. Keeping the parent pointer and parent's child set
// in one operation is essential: teardown uses the child set as the ownership
// graph and name resolution uses the parent pointer.
func (e *Environment) attachToParent(parent *Environment) error {
	if e == nil || parent == nil {
		return ErrEnvironmentParentClosed
	}
	e.dispatchMu.Lock()
	defer e.dispatchMu.Unlock()
	if e.closed || e.closing || e.closeComplete.Load() {
		return ErrEnvironmentClosing
	}
	if e.parent != nil {
		return fmt.Errorf("Environment already has a parent")
	}
	parent.dispatchMu.RLock()
	defer parent.dispatchMu.RUnlock()
	if parent.closed || parent.closing || parent.closeComplete.Load() {
		return ErrEnvironmentParentClosed
	}
	parent.childrenMu.Lock()
	defer parent.childrenMu.Unlock()
	if parent.children == nil {
		parent.children = make(map[*Environment]struct{})
	}
	e.parent = parent
	parent.children[e] = struct{}{}
	return nil
}

// NewChildEnvironment creates an isolated local scope that resolves names
// through parent scopes without declaring new names in them. It preserves the
// historical non-error-returning API; callers that need to handle a parent
// teardown race explicitly should use NewChildEnvironmentChecked.
func NewChildEnvironment(parent *Environment) *Environment {
	child, err := NewChildEnvironmentChecked(parent)
	if err == nil {
		return child
	}
	// Preserve the legacy constructor contract while making the failed scope
	// observably expired to every declaration and Close operation.
	rejected := &Environment{
		dispatchOrder: nextEnvironmentDispatchOrder.Add(1),
		values:        make(map[string]*variable),
		parentErr:     err,
		closed:        true,
	}
	rejected.closeComplete.Store(true)
	return rejected
}

// NewChildEnvironmentChecked creates and registers a child scope atomically
// with respect to parent teardown. Unlike NewChildEnvironment, it reports a
// closed/closing parent directly and returns no partially initialized scope.
func NewChildEnvironmentChecked(parent *Environment) (*Environment, error) {
	child := &Environment{
		dispatchOrder: nextEnvironmentDispatchOrder.Add(1),
		values:        make(map[string]*variable),
		parent:        parent,
	}
	if parent == nil {
		return child, nil
	}
	parent.dispatchMu.RLock()
	defer parent.dispatchMu.RUnlock()
	if parent.closed || parent.closing {
		return nil, ErrEnvironmentParentClosed
	}
	parent.childrenMu.Lock()
	if parent.children == nil {
		parent.children = make(map[*Environment]struct{})
	}
	parent.children[child] = struct{}{}
	parent.childrenMu.Unlock()
	return child, nil
}

func normalizeIdentifier(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func (e *Environment) Declare(name string, initial runtime.Variant, constant bool) error {
	if e == nil {
		return ErrInvalidAssignment
	}
	if e.parentErr != nil {
		return e.parentErr
	}
	if !e.dispatchMu.TryLock() {
		return ErrEnvironmentClosing
	}
	defer e.dispatchMu.Unlock()
	if e.closed || e.closing {
		return ErrEnvironmentClosed
	}
	return e.declare(name, initial, constant, 0, false)
}

func (e *Environment) DeclareTyped(name string, initial runtime.Variant, kind runtime.Kind, constant bool) error {
	if e == nil {
		return ErrInvalidAssignment
	}
	if e.parentErr != nil {
		return e.parentErr
	}
	if !e.dispatchMu.TryLock() {
		return ErrEnvironmentClosing
	}
	defer e.dispatchMu.Unlock()
	if e.closed || e.closing {
		return ErrEnvironmentClosed
	}
	return e.declare(name, initial, constant, kind, true)
}

// DeclareUserDefinedType declares a variable bound to one specific VBA Type
// declaration. The stable identity prevents same-named UDTs from unrelated
// modules from being treated as assignment-compatible.
func (e *Environment) DeclareUserDefinedType(name string, initial runtime.Variant, typeName, identity string, constant bool) error {
	if e == nil {
		return ErrInvalidAssignment
	}
	if e.parentErr != nil {
		return e.parentErr
	}
	if !e.dispatchMu.TryLock() {
		return ErrEnvironmentClosing
	}
	defer e.dispatchMu.Unlock()
	if e.closed || e.closing {
		return ErrEnvironmentClosed
	}
	if strings.TrimSpace(typeName) == "" || strings.TrimSpace(identity) == "" {
		return ErrUDTTypeMismatch
	}
	if initial.Kind() != runtime.UserDefinedKind {
		return fmt.Errorf("%w: initial value for %s is not a UDT", ErrUDTTypeMismatch, name)
	}
	actualName, err := initial.UserDefinedTypeName()
	if err != nil || !strings.EqualFold(actualName, typeName) {
		return fmt.Errorf("%w: variable %s requires UDT %s, got %s", ErrUDTTypeMismatch, name, typeName, actualName)
	}
	actualIdentity, err := initial.UserDefinedTypeIdentity()
	if err != nil || actualIdentity != identity {
		return fmt.Errorf("%w: variable %s requires UDT declaration %s, got %s", ErrUDTTypeMismatch, name, identity, actualIdentity)
	}
	if err := e.declare(name, initial, constant, 0, false); err != nil {
		return err
	}
	cell, err := e.findVariable(name)
	if err != nil {
		return err
	}
	cell.declaredUDTType = typeName
	cell.declaredUDTIdentity = identity
	return nil
}

// DeclareVariant records that a variable was declared As Variant. This is
// distinct from its current runtime subtype and is required by VBA operations
// whose representation depends on the declared type (for example Put #).
func (e *Environment) DeclareVariant(name string, initial runtime.Variant, constant bool) error {
	if e == nil {
		return ErrInvalidAssignment
	}
	if e.parentErr != nil {
		return e.parentErr
	}
	if !e.dispatchMu.TryLock() {
		return ErrEnvironmentClosing
	}
	defer e.dispatchMu.Unlock()
	if e.closed || e.closing {
		return ErrEnvironmentClosed
	}
	if err := e.declare(name, initial, constant, 0, false); err != nil {
		return err
	}
	cell, err := e.findVariable(name)
	if err != nil {
		return err
	}
	cell.declaredVariant = true
	return nil
}

// DeclareFixedLengthString marks a String variable as fixed-width. Assignment
// converts to String, truncates by UTF-16 code units, and pads with spaces.
func (e *Environment) DeclareFixedLengthString(name string, length int) error {
	if e != nil && e.parentErr != nil {
		return e.parentErr
	}
	if e == nil || length < 1 || length > 1<<20 {
		return ErrInvalidAssignment
	}
	if !e.dispatchMu.TryLock() {
		return ErrEnvironmentClosing
	}
	defer e.dispatchMu.Unlock()
	if e.closed || e.closing {
		return ErrEnvironmentClosed
	}
	cell, err := e.findVariable(name)
	if err != nil {
		return err
	}
	if cell.declaredUDTType != "" || cell.arrayDeclared || cell.hasDeclaredKind && cell.declaredKind != runtime.StringKind {
		return ErrInvalidAssignment
	}
	cell.hasDeclaredKind = true
	cell.declaredKind = runtime.StringKind
	cell.fixedStringLength = length
	return nil
}

// IsDeclaredVariant reports the declared type of the nearest variable cell.
// It deliberately does not infer declaration metadata from the current value.
func (e *Environment) IsDeclaredVariant(name string) (bool, error) {
	if e == nil {
		return false, ErrUnknownVariable
	}
	if e.parentErr != nil {
		return false, e.parentErr
	}
	if !e.dispatchMu.TryRLock() {
		return false, ErrEnvironmentClosing
	}
	defer e.dispatchMu.RUnlock()
	if e.closed || e.closing {
		return false, ErrEnvironmentClosed
	}
	cell, err := e.findVariable(name)
	if err != nil {
		return false, err
	}
	return cell.declaredVariant, nil
}

func (e *Environment) declare(name string, initial runtime.Variant, constant bool, kind runtime.Kind, typed bool) error {
	if e != nil && e.parentErr != nil {
		return e.parentErr
	}
	if e == nil || e.closed || normalizeIdentifier(name) == "" {
		return ErrInvalidAssignment
	}
	key := normalizeIdentifier(name)
	if _, exists := e.values[key]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateVariable, name)
	}
	value := initial.Clone()
	if typed {
		converted, err := runtime.Convert(value, kind)
		if err != nil {
			return err
		}
		value = converted
	}
	ownedValue, err := cloneEnvironmentOwnedObjectReferences(e, value)
	if err != nil {
		e.retainPendingCloneCleanup(err)
		return fmt.Errorf("retain initial object references for variable %s: %w", name, err)
	}
	cell := &variable{
		name:                 name,
		value:                ownedValue,
		constant:             constant,
		declaredKind:         kind,
		hasDeclaredKind:      typed,
		ownerEnvironment:     e,
		ownsObjectReferences: true,
	}
	e.values[key] = cell
	e.order = append(e.order, cell)
	return nil
}

// objectReferenceOwnerToken is the receiving-owner identity for object
// references stored in this Environment. It is created lazily so rejected or
// value-only scopes do not allocate lifecycle state unnecessarily.
func (e *Environment) objectReferenceOwnerToken() *runtime.ObjectReferenceOwnerToken {
	if e == nil {
		return nil
	}
	e.cleanupTokenMu.Lock()
	ownerContext := e.ownerContext
	e.cleanupTokenMu.Unlock()
	e.objectReferenceOwnerMu.Lock()
	defer e.objectReferenceOwnerMu.Unlock()
	if e.objectReferenceOwner == nil {
		e.objectReferenceOwner = runtime.NewObjectReferenceOwnerToken()
	}
	e.objectReferenceOwner.SetOwnerIdentity(ownerContext)
	return e.objectReferenceOwner
}

func cloneEnvironmentOwnedObjectReferences(owner *Environment, value runtime.Variant) (runtime.Variant, error) {
	return cloneEnvironmentOwnedObjectReferencesGuarded(owner, value)
}

// cloneEnvironmentOwnedObjectReferencesGuarded converts a Host clone-hook
// panic into an error so the Environment can retain the partial-clone rollback
// obligation. Without this the panic escapes Declare/Assign and the caller has
// no way to observe the retryable cleanup the runtime already recorded.
func cloneEnvironmentOwnedObjectReferencesGuarded(owner *Environment, value runtime.Variant) (cloned runtime.Variant, err error) {
	completed := false
	defer func() {
		if completed {
			return
		}
		recovered := recover()
		cloned = runtime.Variant{}
		if cause, ok := recovered.(error); ok {
			var callbackPanic *runtime.ObjectReferenceCallbackPanicError
			if errors.As(cause, &callbackPanic) {
				err = errors.Join(
					interpreterCallbackPanic("COM object AddRef callback panicked", callbackPanic.Value),
					callbackPanic.Cleanup,
				)
				return
			}
			err = cause
			return
		}
		err = interpreterCallbackPanic("COM object AddRef callback panicked", recovered)
	}()
	if owner == nil {
		cloned, err = runtime.CloneOwnedObjectReferences(value)
	} else {
		cloned, err = runtime.CloneOwnedObjectReferencesFor(value, owner.objectReferenceOwnerToken())
	}
	completed = true
	return cloned, err
}

// retainPendingCloneCleanup transfers a failed clone transaction's retry handle
// to the Environment that owns the operation which attempted the clone.
func (e *Environment) retainPendingCloneCleanup(err error) {
	if e == nil || err == nil {
		return
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) || pending == nil {
		return
	}
	// A stale error may be propagated through another cleanup owner after the
	// original queue has already discharged this handle. Do not resurrect a
	// completed obligation as a phantom queue entry.
	if _, _, complete := pending.Status(); complete {
		return
	}
	e.pendingCloneCleanupMu.Lock()
	defer e.pendingCloneCleanupMu.Unlock()
	if e.pendingCloneCleanupSet == nil {
		e.pendingCloneCleanupSet = make(map[*runtime.PendingObjectReferenceCleanup]struct{})
	}
	if _, exists := e.pendingCloneCleanupSet[pending]; exists {
		return
	}
	e.pendingCloneCleanupSet[pending] = struct{}{}
	e.pendingCloneCleanup = append(e.pendingCloneCleanup, pending)
}

func (e *Environment) pendingCloneCleanupCount() int {
	if e == nil {
		return 0
	}
	e.pendingCloneCleanupMu.Lock()
	defer e.pendingCloneCleanupMu.Unlock()
	return len(e.pendingCloneCleanup)
}

// findVariable returns the nearest storage cell for a name. The returned
// pointer is stable for the lifetime of the declaring environment and can be
// shared by a ByRef parameter binding.
func (e *Environment) findVariable(name string) (*variable, error) {
	if e == nil {
		return nil, ErrUnknownVariable
	}
	if e.parentErr != nil {
		return nil, e.parentErr
	}
	if item, ok := e.values[normalizeIdentifier(name)]; ok {
		return item, nil
	}
	if e.parent != nil {
		return e.parent.findVariable(name)
	}
	return nil, fmt.Errorf("%w: %s", ErrUnknownVariable, name)
}

func (e *Environment) BindReference(name string, target *variable) error {
	if e != nil && e.parentErr != nil {
		return e.parentErr
	}
	if e == nil || target == nil || normalizeIdentifier(name) == "" {
		return ErrInvalidAssignment
	}
	// Serialize graph mutations so concurrent bindings cannot jointly create a cycle.
	environmentBorrowGraphMu.Lock()
	defer environmentBorrowGraphMu.Unlock()

	// Binding changes the scope's name table and must be atomic with respect
	// to Close. TryLock mirrors Close's non-blocking lifecycle contract: a
	// reentrant Host callback must not wait on a dispatch lease it already
	// participates in.
	if !e.dispatchMu.TryLock() {
		return ErrEnvironmentClosing
	}
	defer e.dispatchMu.Unlock()
	if e.closed || e.closing {
		return ErrEnvironmentClosing
	}

	key := normalizeIdentifier(name)
	if _, exists := e.values[key]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateVariable, name)
	}

	// Reject an edge that would make the owner depend on this borrower. Such a
	// cycle would prevent every Environment in the cycle from closing.
	owner := target.ownerEnvironment
	if owner != nil && owner != e && environmentBorrowPathExists(owner, e) {
		return ErrEnvironmentBorrowCycle
	}

	// A ByRef alias borrows a cell, not its lifetime. Register the borrower
	// under the owner's lifecycle read lease so Close cannot miss admission.
	if owner != nil && owner != e {
		if !owner.dispatchMu.TryRLock() {
			return ErrEnvironmentParentClosed
		}
		ownerClosed := owner.closed || owner.closing
		if !ownerClosed {
			owner.childrenMu.Lock()
			if owner.borrowers == nil {
				owner.borrowers = make(map[*Environment]struct{})
			}
			owner.borrowers[e] = struct{}{}
			owner.childrenMu.Unlock()
		}
		owner.dispatchMu.RUnlock()
		if ownerClosed {
			return ErrEnvironmentParentClosed
		}
	}
	e.values[key] = target
	if owner != nil && owner != e {
		if e.borrowedOwners == nil {
			e.borrowedOwners = make(map[*Environment]struct{})
		}
		e.borrowedOwners[owner] = struct{}{}
	}
	return nil
}

// localCell returns a cell declared or bound directly in this scope without
// following lexical parents. Callers that retain the returned pointer across
// an operation must hold the owning Environment's lifetime lease; class
// instance member operations satisfy this through their invocation lease.
func (e *Environment) localCell(name string) (*variable, error) {
	if e == nil {
		return nil, ErrUnknownVariable
	}
	if e.parentErr != nil {
		return nil, e.parentErr
	}
	if e.closed || e.closing {
		return nil, ErrEnvironmentClosed
	}
	cell := e.values[normalizeIdentifier(name)]
	if cell == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownVariable, name)
	}
	return cell, nil
}

func (e *Environment) Get(name string) (runtime.Variant, error) {
	if e == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	if e.parentErr != nil {
		return runtime.Variant{}, e.parentErr
	}
	// Keep the scope alive for the entire read, including any proxy/Host
	// callback. TryRLock preserves the non-blocking reentrancy contract:
	// a callback that re-enters Close receives ErrEnvironmentClosing.
	if !e.dispatchMu.TryRLock() {
		return runtime.Variant{}, ErrEnvironmentClosing
	}
	defer e.dispatchMu.RUnlock()
	if e.closed || e.closing {
		return runtime.Variant{}, ErrEnvironmentClosed
	}
	item, ok := e.values[normalizeIdentifier(name)]
	if !ok {
		if e.parent != nil {
			return e.parent.Get(name)
		}
		return runtime.Variant{}, fmt.Errorf("%w: %s", ErrUnknownVariable, name)
	}
	return item.currentValue()
}

func (e *Environment) Assign(name string, value runtime.Variant, kind ast.AssignmentKind) error {
	if e == nil {
		return ErrUnknownVariable
	}
	if e.parentErr != nil {
		return e.parentErr
	}
	// Assignment can invoke proxy/Host callbacks and must not overlap scope
	// teardown. A read lease is sufficient because Close requires exclusivity.
	if !e.dispatchMu.TryRLock() {
		return ErrEnvironmentClosing
	}
	defer e.dispatchMu.RUnlock()
	if e.closed || e.closing {
		return ErrEnvironmentClosed
	}
	item, ok := e.values[normalizeIdentifier(name)]
	if !ok {
		if e.parent != nil {
			return e.parent.Assign(name, value, kind)
		}
		return fmt.Errorf("%w: %s", ErrUnknownVariable, name)
	}
	return item.assignValue(value, kind)
}

// takeOwnedValue transfers a local cell's owned Variant graph to its caller.
// The cell is cleared before the Environment can close, so a function return
// does not need an AddRef/Release pair merely to cross its activation boundary.
func (e *Environment) takeOwnedValue(name string) (runtime.Variant, bool, error) {
	if e == nil {
		return runtime.Variant{}, false, ErrUnknownVariable
	}
	if e.parentErr != nil {
		return runtime.Variant{}, false, e.parentErr
	}
	if !e.dispatchMu.TryLock() {
		return runtime.Variant{}, false, ErrEnvironmentClosing
	}
	defer e.dispatchMu.Unlock()
	if e.closed || e.closing {
		return runtime.Variant{}, false, ErrEnvironmentClosed
	}
	cell := e.values[normalizeIdentifier(name)]
	if cell == nil || cell.ownerEnvironment != e || !cell.ownsObjectReferences {
		return runtime.Variant{}, false, nil
	}
	value := cell.value
	if err := runtime.DetachOwnedObjectReferencesFor(&value, e.objectReferenceOwnerToken()); err != nil {
		return runtime.Variant{}, false, err
	}
	cell.value = runtime.Empty()
	cell.ownsObjectReferences = false
	return value, true, nil
}

// GetOwned returns an independently owned copy of a variable's COM object
// references. The caller must release it with runtime.CloseOwnedObjectReferences.
// Get remains a borrowed read whose object references are valid while the
// declaring Environment retains the variable.
func (e *Environment) GetOwned(name string) (runtime.Variant, error) {
	if e == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	if e.parentErr != nil {
		return runtime.Variant{}, e.parentErr
	}
	// Keep the source cell alive until the independent object-reference clone
	// is complete. Calling Get and cloning after it releases its lease would
	// allow Close to release the source references in between those operations.
	if !e.dispatchMu.TryRLock() {
		return runtime.Variant{}, ErrEnvironmentClosing
	}
	defer e.dispatchMu.RUnlock()
	if e.closed || e.closing {
		return runtime.Variant{}, ErrEnvironmentClosed
	}
	item, ok := e.values[normalizeIdentifier(name)]
	if !ok {
		if e.parent != nil {
			return e.parent.GetOwned(name)
		}
		return runtime.Variant{}, fmt.Errorf("%w: %s", ErrUnknownVariable, name)
	}
	value, err := item.currentValue()
	if err != nil {
		return runtime.Variant{}, err
	}
	owned, err := cloneOwnedObjectReferencesSafely(value)
	if err != nil {
		e.retainPendingCloneCleanup(err)
		return runtime.Variant{}, fmt.Errorf("snapshot owned variable %s: %w", name, err)
	}
	return owned, nil
}

// cloneCleanupStatus returns a deduplicated snapshot of clone rollback work
// retained by this Environment and its owned variable cells. It walks the
// retained sets, not the retry queues, because Close detaches active batches
// while invoking Host Release callbacks.
func (e *Environment) cloneCleanupStatus() (handles, pendingReferences, retryingHandles, completedHandles, pendingObjectValues int) {
	if e == nil {
		return
	}
	e.pendingCloneCleanupMu.Lock()
	seen := make(map[*runtime.PendingObjectReferenceCleanup]struct{}, len(e.pendingCloneCleanupSet))
	for cleanup := range e.pendingCloneCleanupSet {
		if cleanup != nil {
			seen[cleanup] = struct{}{}
		}
	}
	e.pendingCloneCleanupMu.Unlock()
	seenCells := make(map[*variable]struct{}, len(e.values))
	for _, cell := range e.values {
		if cell == nil || cell.ownerEnvironment != e {
			continue
		}
		if _, exists := seenCells[cell]; exists {
			continue
		}
		seenCells[cell] = struct{}{}
		for cleanup := range cell.pendingCloneCleanupSet {
			if cleanup != nil {
				seen[cleanup] = struct{}{}
			}
		}
		pendingObjectValues += len(cell.pendingObjectCleanup) + cell.pendingObjectCleanupInFlight
	}
	for cleanup := range seen {
		pending, retrying, complete := cleanup.Status()
		handles++
		pendingReferences += pending
		if retrying {
			retryingHandles++
		}
		if complete {
			completedHandles++
		}
	}
	return
}

// CloseOwnedSubtree releases this scope together with every descendant scope.
//
// A parent refuses to become complete while a child is still retryable, and no
// other code path revisits that child, so a procedure frame whose Release
// callback failed once would stay attached forever. Pending teardown uses this
// entry point so a later attempt can drain the whole tree.
//
// The first attempt on a scope does not pre-drain: a Release failure raised by
// this pass must be reported to the caller, who retains the instance and
// retries. Draining descendants inside the same pass would let a later
// transient success mask the failure the caller still has to observe.
func (e *Environment) CloseOwnedSubtree() error {
	if e == nil {
		return nil
	}
	if e.closeComplete.Load() {
		return nil
	}
	// A first attempt closes descendants that have never been attempted,
	// but never retries a child that already failed during this owner pass.
	// The parent must retain its own owners while any child remains pending:
	// those owners may be needed by the child cleanup and are released only
	// after a later pass has completed the child.
	retryDescendants := e.beginSubtreeAttempt()
	var childErr error
	if retryDescendants {
		childErr = e.retryIncompleteChildScopes()
	} else {
		childErr = e.closeUnattemptedChildScopes()
	}
	// A child cleanup failure is a hard ownership barrier for this pass.
	// Do not enter the parent's local cleanup at all: besides preserving
	// dependencies, this keeps the pending result observable even if a
	// concurrent child completion changes the parent's diagnostic registry.
	if childErr != nil {
		return errors.Join(childErr, ErrEnvironmentCleanupPending)
	}
	return e.close(true, true)
}

// beginSubtreeAttempt reports whether this is a retry, i.e. an earlier pending
// teardown already visited this scope and left work behind.
func (e *Environment) beginSubtreeAttempt() bool {
	e.closeAttemptsMu.Lock()
	defer e.closeAttemptsMu.Unlock()
	previous := e.closeAttempts
	e.closeAttempts++
	return previous > 0
}

// notePriorSubtreeAttempt records a failed descendant cleanup pass that
// happened before its owning parent began teardown. The next parent-owned pass
// must therefore retry, rather than mistake the failed child for work that
// failed earlier in the same pass.
func (e *Environment) notePriorSubtreeAttempt() {
	if e == nil || e.closeComplete.Load() {
		return
	}
	e.closeAttemptsMu.Lock()
	e.closeAttempts++
	e.closeAttemptsMu.Unlock()
}

// closeUnattemptedChildScopes gives descendants their first cleanup attempt
// without retrying a descendant that already failed earlier in this owner
// lifecycle pass. This is important when a child activation has already run
// its own deferred cleanup before its Static/field parent is closed.
func (e *Environment) closeUnattemptedChildScopes() error {
	if e == nil {
		return nil
	}
	e.childrenMu.Lock()
	children := make([]*Environment, 0, len(e.children))
	for child := range e.children {
		if child == nil || child.closeComplete.Load() {
			continue
		}
		children = append(children, child)
	}
	e.childrenMu.Unlock()
	sort.Slice(children, func(i, j int) bool {
		return children[i].dispatchOrder < children[j].dispatchOrder
	})
	var result error
	for _, child := range children {
		child.closeAttemptsMu.Lock()
		attempted := child.closeAttempts > 0
		child.closeAttemptsMu.Unlock()
		if attempted {
			// This child already failed in an earlier direct or parent-owned
			// cleanup pass. Preserve the obligation and report it to the
			// parent instead of silently treating the skip as success.
			result = errors.Join(result, ErrEnvironmentCleanupPending)
			continue
		}
		result = errors.Join(result, child.CloseOwnedSubtree())
	}
	return result
}

// retryIncompleteChildScopes visits every unfinished descendant deepest
// first. Independent siblings must all receive a cleanup attempt even when an
// earlier sibling fails; errors are aggregated and each failed scope remains
// attached for a later retry.
func (e *Environment) retryIncompleteChildScopes() error {
	if e == nil {
		return nil
	}
	e.childrenMu.Lock()
	children := make([]*Environment, 0, len(e.children))
	for child := range e.children {
		if child == nil || child.closeComplete.Load() {
			continue
		}
		children = append(children, child)
	}
	e.childrenMu.Unlock()
	sort.Slice(children, func(i, j int) bool {
		return children[i].dispatchOrder < children[j].dispatchOrder
	})
	var result error
	for _, child := range children {
		result = errors.Join(result, child.CloseOwnedSubtree())
	}
	return result
}

// Close releases COM references owned by variables declared in this scope.
// Bound ByRef aliases are not owners; the declaring scope remains responsible
// for their storage. Failed releases remain attached for a later Close retry.
func (e *Environment) Close() error {
	if e != nil && !e.closeComplete.Load() {
		// Count direct Close attempts as lifecycle attempts too. A parent
		// subtree pass must not mistake a child whose direct Close already
		// failed for a never-attempted child and retry it immediately.
		e.beginSubtreeAttempt()
	}
	return e.close(false)
}

// close optionally permits this scope to release its own independent owners
// while child scopes remain pending. It never marks the scope complete until
// every child and every local cleanup obligation has completed.
func (e *Environment) close(allowPendingChildren bool, deferLocalCleanupForPendingChildren ...bool) error {
	if e == nil {
		return nil
	}
	// A legacy child rejected because its parent was already closing is an
	// expired sentinel scope, not a successfully closed independent scope.
	// Preserve the constructor's failure on every lifecycle operation,
	// including Close, even though no cleanup work was ever admitted.
	if e.parentErr != nil {
		return e.parentErr
	}
	if e.closeComplete.Load() {
		return nil
	}
	// A dispatch write lease holds a read lock until its caller-storage write
	// finishes. TryLock deliberately rejects teardown instead of waiting:
	// Host callbacks invoked by a leased write may re-enter Close on this same
	// goroutine, and blocking here would deadlock the callback.
	if !e.dispatchMu.TryLock() {
		return ErrEnvironmentClosing
	}
	if e.closing {
		e.dispatchMu.Unlock()
		return ErrEnvironmentClosing
	}
	e.childrenMu.Lock()
	pendingChildren := false
	for child := range e.children {
		if child != nil && !child.closeComplete.Load() {
			pendingChildren = true
			if !allowPendingChildren {
				e.childrenMu.Unlock()
				e.dispatchMu.Unlock()
				return fmt.Errorf("%w: child Environment cleanup is pending", ErrEnvironmentCleanupPending)
			}
		}
	}
	for borrower := range e.borrowers {
		if borrower != nil && !borrower.closeComplete.Load() {
			e.childrenMu.Unlock()
			e.dispatchMu.Unlock()
			return fmt.Errorf("%w: ByRef borrower Environment is still active", ErrEnvironmentCleanupPending)
		}
	}
	e.childrenMu.Unlock()
	// Publish scope expiry while exclusively holding the lifecycle lock. Once
	// this lock is released, no new dispatch lease can be acquired.
	e.closed = true
	e.closing = true
	e.dispatchMu.Unlock()
	// Close admission before invoking any Release callback. Existing owner
	// leases remain retryable and are drained by the cleanup work below.
	ownerToken := e.objectReferenceOwnerToken()
	ownerToken.CloseAdmission()
	defer func() {
		e.dispatchMu.Lock()
		e.closing = false
		e.dispatchMu.Unlock()
	}()
	// The exclusive Environment dispatch lock should have drained every
	// owner-aware Retain callback before teardown reaches cleanup queues. Keep
	// the boundary explicit: never retry rollback cleanup while a late Retain
	// can still publish another cleanup obligation.
	select {
	case <-ownerToken.AcquisitionsDone():
	default:
		return fmt.Errorf("%w: owner-aware clone transactions are still in progress", ErrEnvironmentCleanupPending)
	}
	// CloseOwnedSubtree uses this barrier to preserve the parent's local owners
	// until every child scope is complete. The parent is already closed to new
	// dispatches, but releasing its cells before a failed child can be retried
	// would consume the child's dependency in the same lifecycle pass.
	if pendingChildren && len(deferLocalCleanupForPendingChildren) != 0 && deferLocalCleanupForPendingChildren[0] {
		return fmt.Errorf("%w: child Environment cleanup is pending", ErrEnvironmentCleanupPending)
	}
	var result error
	if pendingChildren {
		result = errors.Join(result, fmt.Errorf("%w: child Environment cleanup is pending", ErrEnvironmentCleanupPending))
	}
	seen := make(map[*variable]struct{}, len(e.values))
	cells := make([]*variable, 0, len(e.values))
	// Declaration order is explicit because map iteration is randomized.
	// Close in reverse declaration order, and do not include borrowed aliases.
	for i := len(e.order) - 1; i >= 0; i-- {
		cell := e.order[i]
		if cell == nil || cell.ownerEnvironment != e {
			continue
		}
		if _, exists := seen[cell]; exists {
			continue
		}
		seen[cell] = struct{}{}
		cells = append(cells, cell)
	}
	// Preserve deterministic behavior for any internally installed owned cell
	// that did not pass through declare (for example, legacy adapters).
	keys := make([]string, 0, len(e.values))
	for key := range e.values {
		keys = append(keys, key)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))
	for _, key := range keys {
		cell := e.values[key]
		if cell == nil || cell.ownerEnvironment != e {
			continue
		}
		if _, exists := seen[cell]; exists {
			continue
		}
		seen[cell] = struct{}{}
		cells = append(cells, cell)
	}
	for _, cell := range cells {
		if cell.ownsObjectReferences {
			if err := closeOwnedObjectReferencesSafely(cell.value); err != nil {
				result = errors.Join(result, fmt.Errorf("release variable %s: %w", cell.name, err))
			} else {
				cell.value = runtime.Empty()
				cell.ownsObjectReferences = false
			}
		}
		if err := cell.retryObjectCleanup(); err != nil {
			result = errors.Join(result, fmt.Errorf("retry variable %s cleanup: %w", cell.name, err))
		}
	}
	// retryObjectCleanup detaches its batches so Release callbacks can append
	// fresh work. Even when the detached batch succeeds, that fresh work must
	// keep this Environment and its parent scopes alive for another Close.
	for _, cell := range cells {
		if cell.hasPendingCleanupObligations() {
			result = errors.Join(result, fmt.Errorf("%w: variable %s", ErrEnvironmentCleanupPending, cell.name))
		}
	}
	// Retry failed clone-transaction rollback handles owned by this scope.
	// Detach the active batch because Release callbacks may re-enter this
	// Environment and register additional rollback obligations.
	e.pendingCloneCleanupMu.Lock()
	cloneBatch := e.pendingCloneCleanup
	e.pendingCloneCleanup = nil
	e.pendingCloneCleanupMu.Unlock()
	pendingCloneCleanup := make([]*runtime.PendingObjectReferenceCleanup, 0, len(cloneBatch))
	for _, cleanup := range cloneBatch {
		if cleanup == nil {
			continue
		}
		// The same rollback handle may be visible through the owner-token
		// diagnostic registry and this ordered Environment queue. If another
		// owner already completed it, discard the stale queue record rather
		// than invoking Retry again. In-progress handles remain retryable:
		// Status reports complete=false until their release actually drains.
		if _, _, complete := cleanup.Status(); complete {
			e.pendingCloneCleanupMu.Lock()
			delete(e.pendingCloneCleanupSet, cleanup)
			e.pendingCloneCleanupMu.Unlock()
			continue
		}
		if err := retryPendingCloneCleanupSafely(cleanup); err != nil {
			pendingCloneCleanup = append(pendingCloneCleanup, cleanup)
			result = errors.Join(result, fmt.Errorf("retry failed clone transaction cleanup: %w", err))
		} else {
			e.pendingCloneCleanupMu.Lock()
			delete(e.pendingCloneCleanupSet, cleanup)
			e.pendingCloneCleanupMu.Unlock()
		}
	}
	// Preserve older retry obligations ahead of anything registered by a
	// callback during this pass.
	e.pendingCloneCleanupMu.Lock()
	e.pendingCloneCleanup = append(pendingCloneCleanup, e.pendingCloneCleanup...)
	pendingCloneCleanupCount := len(e.pendingCloneCleanup)
	e.pendingCloneCleanupMu.Unlock()

	// Persistent indexed l-value proxies belong to the activation/environment
	// in which they were created. Release them after local cells so a proxy
	// cannot outlive the variables and object references it was evaluated from.
	// Detach the batch before invoking Release callbacks so reentrant
	// registrations remain in the live queue and cannot overwrite this batch.
	e.lvalueCleanupMu.Lock()
	lvalueBatch := e.lvalueCleanup
	e.lvalueCleanup = nil
	e.lvalueCleanupMu.Unlock()

	pendingLValues := make([]environmentLValueCleanup, 0, len(lvalueBatch))
	for i := len(lvalueBatch) - 1; i >= 0; i-- {
		entry := lvalueBatch[i]
		// A borrower or another cleanup owner may have discharged this
		// acquisition-time obligation before the Environment reaches its
		// fallback queue. Drop the stale record without releasing twice.
		if entry.token != nil && entry.token.IsCompleted() {
			continue
		}
		if !entry.hasValue {
			result = errors.Join(result, fmt.Errorf("indexed l-value cleanup entry %d has no snapshot value", i))
			if entry.token != nil {
				entry.token.Complete()
			}
			continue
		}
		if entry.token == nil {
			result = errors.Join(result, fmt.Errorf(
				"indexed l-value cleanup entry %d has no acquisition-time dependency token", i,
			))
		}
		if err := closeOwnedObjectReferencesSafely(entry.value); err != nil {
			pendingLValues = append(pendingLValues, entry)
			result = errors.Join(result, fmt.Errorf("release indexed l-value snapshot: %w", err))
		} else if entry.token != nil {
			entry.token.Complete()
		}
	}
	// Restore acquisition order while keeping each Variant and its exact
	// dependency token inseparable across retries and callback reentrancy.
	for left, right := 0, len(pendingLValues)-1; left < right; left, right = left+1, right-1 {
		pendingLValues[left], pendingLValues[right] = pendingLValues[right], pendingLValues[left]
	}
	e.lvalueCleanupMu.Lock()
	e.lvalueCleanup = append(pendingLValues, e.lvalueCleanup...)
	pendingLValueCount := len(e.lvalueCleanup)
	e.lvalueCleanupMu.Unlock()
	// A callback may have transferred fresh work while the detached batch was
	// running. Report it to the owning EvaluationContext so it does not mark
	// this Environment released or detach its parent dependencies prematurely.
	if pendingLValueCount > 0 || pendingCloneCleanupCount > 0 {
		result = errors.Join(result, ErrEnvironmentCleanupPending)
	}
	// Environment's ordered cleanup queues own the actual retry sequence.
	// Prune the token's parallel diagnostic registry after those queues have
	// attempted their handles, without retrying the same failed Host Release
	// twice in one Close pass.
	ownerToken.PruneCompletedPendingCleanups()
	if _, active := ownerToken.Status(); active > 0 {
		result = errors.Join(result, fmt.Errorf("%w: %d owner-aware object references remain", ErrEnvironmentCleanupPending, active))
	}
	if result != nil {
		// Every retained obligation makes this Environment's teardown retryable,
		// so the caller must always be able to classify the pass as pending.
		result = errors.Join(result, ErrEnvironmentCleanupPending)
	}
	if result == nil {
		e.closeComplete.Store(true)
		// A successful borrower teardown releases every owner dependency.
		// Keep registrations on failed Close so owners cannot free aliased cells
		// while this Environment still has retryable cleanup obligations.
		environmentBorrowGraphMu.Lock()
		for owner := range e.borrowedOwners {
			if owner == nil {
				continue
			}
			owner.childrenMu.Lock()
			delete(owner.borrowers, e)
			owner.childrenMu.Unlock()
		}
		e.borrowedOwners = nil
		environmentBorrowGraphMu.Unlock()
		if e.parent != nil {
			e.parent.childrenMu.Lock()
			delete(e.parent.children, e)
			e.parent.childrenMu.Unlock()
		}
	}
	return result
}

// retainLValueSnapshotFromCleanup accepts a new snapshot transferred by a
// Release callback while Close is draining a detached l-value batch. Ordinary
// execution must use retainLValueSnapshots, which takes a dispatch lease and
// rejects a closing Environment. This narrow path is safe because Close owns
// the lifecycle transition and protects the live queue with lvalueCleanupMu.
func (e *Environment) retainLValueSnapshotFromCleanup(value runtime.Variant, registry *CleanupDependencyRegistry) error {
	if e == nil {
		return ErrEnvironmentClosing
	}
	e.lvalueCleanupMu.Lock()
	defer e.lvalueCleanupMu.Unlock()
	if !e.closed || !e.closing {
		return ErrEnvironmentClosing
	}
	if e.cleanupDependencies == nil {
		if registry != nil {
			e.cleanupDependencies = registry
		} else {
			e.cleanupDependencies = NewCleanupDependencyRegistry()
		}
	} else if registry != nil && e.cleanupDependencies != registry {
		return fmt.Errorf("Environment cleanup dependencies are already owned by another registry")
	}
	token, err := e.cleanupDependencies.Register(cleanupOwnerEnvironmentLValue)
	if err != nil {
		return fmt.Errorf("register callback-enqueued indexed l-value cleanup dependency: %w", err)
	}
	e.lvalueCleanup = append(e.lvalueCleanup, environmentLValueCleanup{
		value: value, token: token, hasValue: true,
	})
	return nil
}

// retainLValueSnapshot attaches one persistent indexed-argument snapshot to
// this Environment and registers its cleanup dependency at acquisition time.
// The token and Variant are appended together so a later Close retry preserves
// the exact obligation identity rather than manufacturing it during teardown.
func (e *Environment) retainLValueSnapshot(value runtime.Variant) error {
	return e.retainLValueSnapshots([]runtime.Variant{value}, nil)
}

// retainLValueSnapshots atomically attaches a batch of persistent indexed
// l-value snapshots. When registry is supplied, its tokens are visible to the
// owning EvaluationContext while Environment remains responsible for release.
func (e *Environment) retainLValueSnapshots(values []runtime.Variant, registry *CleanupDependencyRegistry) error {
	if e == nil {
		return ErrEnvironmentClosing
	}
	if len(values) == 0 {
		return nil
	}
	// Hold a read lease while registering and attaching the obligation. Close
	// uses TryLock, so it rejects teardown rather than racing a partially
	// appended Variant/token pair or deadlocking a reentrant Host callback.
	e.dispatchMu.RLock()
	defer e.dispatchMu.RUnlock()
	return e.retainLValueSnapshotsUnderDispatchLease(values, registry)
}

// retainLValueSnapshotsUnderDispatchLease attaches snapshots while the caller
// already holds dispatchMu for reading. Keeping this operation separate lets
// callers retain owner-aware references and publish their cleanup records
// under one Environment lifecycle lease.
func (e *Environment) retainLValueSnapshotsUnderDispatchLease(values []runtime.Variant, registry *CleanupDependencyRegistry) error {
	if e == nil {
		return ErrEnvironmentClosing
	}
	if e.closed || e.closing {
		return ErrEnvironmentClosing
	}
	if len(values) == 0 {
		return nil
	}
	e.lvalueCleanupMu.Lock()
	defer e.lvalueCleanupMu.Unlock()
	if e.cleanupDependencies == nil {
		if registry != nil {
			e.cleanupDependencies = registry
		} else {
			e.cleanupDependencies = NewCleanupDependencyRegistry()
		}
	} else if registry != nil && e.cleanupDependencies != registry {
		return fmt.Errorf("Environment cleanup dependencies are already owned by another registry")
	}
	tokens := make([]*CleanupDependencyToken, 0, len(values))
	for range values {
		token, err := e.cleanupDependencies.Register(cleanupOwnerEnvironmentLValue)
		if err != nil {
			for _, registered := range tokens {
				registered.Complete()
			}
			return fmt.Errorf("register indexed l-value cleanup dependency: %w", err)
		}
		tokens = append(tokens, token)
	}
	for i, value := range values {
		e.lvalueCleanup = append(e.lvalueCleanup, environmentLValueCleanup{
			value:    value,
			token:    tokens[i],
			hasValue: true,
		})
	}
	return nil
}

// normalizeFixedLengthString applies VBA fixed-width String storage semantics.
// The declared width is measured in UTF-16 code units, not UTF-8 bytes or runes.
func normalizeFixedLengthString(value runtime.Variant, length int) (runtime.Variant, error) {
	if length < 1 || length > 1<<20 {
		return runtime.Variant{}, fmt.Errorf("fixed-length String width must be between 1 and 1048576")
	}
	converted, err := runtime.Convert(value, runtime.StringKind)
	if err != nil {
		return runtime.Variant{}, err
	}
	units, err := converted.TextUTF16()
	if err != nil {
		return runtime.Variant{}, err
	}
	if len(units) > length {
		units = units[:length]
	} else if len(units) < length {
		originalLength := len(units)
		units = append(units, make([]uint16, length-originalLength)...)
		for i := originalLength; i < len(units); i++ {
			units[i] = 0x20
		}
	}
	return runtime.StringFromUTF16(units), nil
}

// normalizeFixedLengthStringArray rebuilds an array with every stored element
// normalized to the declared fixed-width String element type.
func normalizeFixedLengthStringArray(value runtime.Variant, length int) (runtime.Variant, error) {
	if value.Kind() != runtime.ArrayKind {
		return runtime.Variant{}, runtime.ErrKindMismatch
	}
	defaultValue, err := value.ArrayElementDefault()
	if err != nil {
		return runtime.Variant{}, err
	}
	normalizedDefault, err := normalizeFixedLengthString(defaultValue, length)
	if err != nil {
		return runtime.Variant{}, err
	}
	bounds, err := value.ArrayBounds()
	if err != nil {
		return runtime.Variant{}, err
	}
	if len(bounds) == 0 {
		return runtime.UnallocatedArrayWithDefault(normalizedDefault), nil
	}
	elements, err := value.Elements()
	if err != nil {
		return runtime.Variant{}, err
	}
	result, err := runtime.ArrayWithBounds(bounds, normalizedDefault)
	if err != nil {
		return runtime.Variant{}, err
	}
	for flat, element := range elements {
		normalized, normalizeErr := normalizeFixedLengthString(element, length)
		if normalizeErr != nil {
			return runtime.Variant{}, fmt.Errorf("array element %d: %w", flat, normalizeErr)
		}
		indices := make([]int64, len(bounds))
		remaining := flat
		for dimension := len(bounds) - 1; dimension >= 0; dimension-- {
			width := bounds[dimension].Upper - bounds[dimension].Lower + 1
			if width <= 0 {
				return runtime.Variant{}, fmt.Errorf("invalid array bounds")
			}
			indices[dimension] = bounds[dimension].Lower + int64(remaining%int(width))
			remaining /= int(width)
		}
		if err := result.SetArrayAt(indices, normalized); err != nil {
			return runtime.Variant{}, err
		}
	}
	return result, nil
}

// environmentBorrowPathExists reports whether start already borrows from target.
// The caller must hold environmentBorrowGraphMu; all graph mutations use it.
func environmentBorrowPathExists(start, target *Environment) bool {
	visited := make(map[*Environment]struct{})
	var visit func(*Environment) bool
	visit = func(current *Environment) bool {
		if current == nil {
			return false
		}
		if current == target {
			return true
		}
		if _, ok := visited[current]; ok {
			return false
		}
		visited[current] = struct{}{}
		for owner := range current.borrowedOwners {
			if visit(owner) {
				return true
			}
		}
		return false
	}
	return visit(start)
}
