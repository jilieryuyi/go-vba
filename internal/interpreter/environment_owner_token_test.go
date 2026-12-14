package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

var errEnvironmentOwnerLeaseRelease = errors.New("injected Environment owner lease release failure")

type environmentOwnerLeaseState struct {
	retains       int
	closes        int
	fail          bool
	retainedOwner *runtime.ObjectReferenceOwnerToken
}

type environmentOwnerLeaseObject struct {
	state *environmentOwnerLeaseState
}

type environmentOwnerLease struct {
	state *environmentOwnerLeaseState
}

func (o *environmentOwnerLeaseObject) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if owner == nil {
		return nil, runtime.ErrObjectReferenceOwnerClosed
	}
	o.state.retains++
	o.state.retainedOwner = owner
	return &environmentOwnerLease{state: o.state}, nil
}

func (lease *environmentOwnerLease) Close() error {
	lease.state.closes++
	if lease.state.fail {
		lease.state.fail = false
		return errEnvironmentOwnerLeaseRelease
	}
	return nil
}

func TestEnvironmentOwnsAndDrainsClassStyleObjectReferenceLeases(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{}
	if err := env.Declare("item", runtime.ObjectValue(&environmentOwnerLeaseObject{state: state}), false); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner status after Declare = (%v, %d), want (false, 1)", closed, active)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("Environment owner token did not drain after Close")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner status after Close = (%v, %d), want (true, 0)", closed, active)
	}
	if state.retains != 1 || state.closes != 1 {
		t.Fatalf("retain/release calls = %d/%d, want 1/1", state.retains, state.closes)
	}
}

func TestEnvironmentOwnerLeaseReleaseFailureRemainsRetryable(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{fail: true}
	if err := env.Declare("item", runtime.ObjectValue(&environmentOwnerLeaseObject{state: state}), false); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	if err := env.Close(); !errors.Is(err, errEnvironmentOwnerLeaseRelease) {
		t.Fatalf("first Close = %v, want injected release failure", err)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment completed while an owner-aware lease remained active")
	}
	if closed, active := token.Status(); !closed || active != 1 {
		t.Fatalf("owner status after failed Close = (%v, %d), want (true, 1)", closed, active)
	}
	select {
	case <-token.Done():
		t.Fatal("owner drain notification closed after failed release")
	default:
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner drain notification did not close after successful retry")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final owner status = (%v, %d), want (true, 0)", closed, active)
	}
	if state.retains != 1 || state.closes != 2 {
		t.Fatalf("retain/release calls = %d/%d, want 1/2", state.retains, state.closes)
	}
}

func TestExternalInterfaceViewForwardsEnvironmentOwnerToken(t *testing.T) {
	state := &environmentOwnerLeaseState{}
	host := &environmentOwnerLeaseObject{state: state}
	view := &externalInterfaceView{instance: host}
	token := runtime.NewObjectReferenceOwnerToken()

	cloned, err := runtime.CloneOwnedObjectReferencesFor(runtime.ObjectValue(view), token)
	if err != nil {
		t.Fatalf("clone external interface view: %v", err)
	}
	if state.retains != 1 {
		t.Fatalf("Host owner-token retain calls = %d, want 1", state.retains)
	}
	if state.retainedOwner != token {
		t.Fatalf("external interface projection forwarded owner %p, want exact receiving token %p", state.retainedOwner, token)
	}
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission pending = %d, want 1", pending)
	}
	if err := runtime.CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("close projected reference: %v", err)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner token did not drain after projected reference release")
	}
	if state.closes != 1 {
		t.Fatalf("Host lease release calls = %d, want 1", state.closes)
	}
}

func TestPersistentLValueSnapshotUsesEnvironmentOwnerToken(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{}
	ctx := &EvaluationContext{Variables: env}
	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&environmentOwnerLeaseObject{state: state}),
	})
	if err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner status after l-value snapshot = (%v, %d), want (false, 1)", closed, active)
	}
	if state.retains != 1 {
		t.Fatalf("owner retain calls = %d, want 1", state.retains)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close: %v", err)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner status after Environment Close = (%v, %d), want (true, 0)", closed, active)
	}
	if state.closes != 1 {
		t.Fatalf("owner release calls = %d, want 1", state.closes)
	}
}

func TestPersistentLValueOwnerLeaseReleaseFailureRemainsRetryable(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{fail: true}
	ctx := &EvaluationContext{Variables: env}
	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&environmentOwnerLeaseObject{state: state}),
	})
	if err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	if err := env.Close(); !errors.Is(err, errEnvironmentOwnerLeaseRelease) {
		t.Fatalf("first Environment Close = %v, want injected release failure", err)
	}
	if closed, active := token.Status(); !closed || active != 1 {
		t.Fatalf("owner status after failed Close = (%v, %d), want (true, 1)", closed, active)
	}
	select {
	case <-token.Done():
		t.Fatal("owner token drained after failed l-value snapshot release")
	default:
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close retry: %v", err)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner token did not drain after l-value snapshot retry")
	}
	if state.retains != 1 || state.closes != 2 {
		t.Fatalf("retain/release calls = %d/%d, want 1/2", state.retains, state.closes)
	}
}

type environmentOwnerReentrantCloseObject struct {
	env *Environment
	state *environmentOwnerLeaseState
	closeErr error
}

func (o *environmentOwnerReentrantCloseObject) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if owner == nil {
		return nil, runtime.ErrObjectReferenceOwnerClosed
	}
	o.state.retains++
	o.closeErr = o.env.Close()
	return &environmentOwnerLease{state: o.state}, nil
}

func TestLValueSnapshotCloneHoldsEnvironmentLeaseAcrossHostRetain(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{}
	ctx := &EvaluationContext{Variables: env}
	object := &environmentOwnerReentrantCloseObject{env: env, state: state}

	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{runtime.ObjectValue(object)})
	if err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	if !errors.Is(object.closeErr, ErrEnvironmentClosing) {
		t.Fatalf("reentrant Environment Close = %v, want ErrEnvironmentClosing", object.closeErr)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment completed Close while a l-value snapshot was being acquired")
	}
	if state.retains != 1 || state.closes != 0 {
		t.Fatalf("retain/release calls before Environment Close = %d/%d, want 1/0", state.retains, state.closes)
	}
	token := env.objectReferenceOwnerToken()
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner status after snapshot acquisition = (%v, %d), want (false, 1)", closed, active)
	}
	if len(env.lvalueCleanup) != 1 {
		t.Fatalf("attached l-value snapshots = %d, want 1", len(env.lvalueCleanup))
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close after snapshot publication: %v", err)
	}
	if state.closes != 1 {
		t.Fatalf("Host lease release calls = %d, want 1", state.closes)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner status after Environment Close = (%v, %d), want (true, 0)", closed, active)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner token did not drain after Environment Close")
	}
}


type environmentOwnerInFlightState struct {
	entered chan struct{}
	resume  chan struct{}
	closes  int
}

type environmentOwnerInFlightObject struct {
	state       *environmentOwnerInFlightState
	blockRetain bool
}

type environmentOwnerInFlightLease struct {
	state *environmentOwnerInFlightState
}

func (lease *environmentOwnerInFlightLease) Close() error {
	lease.state.closes++
	return nil
}

func (object *environmentOwnerInFlightObject) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if owner == nil {
		return nil, runtime.ErrObjectReferenceOwnerClosed
	}
	if object.blockRetain {
		close(object.state.entered)
		<-object.state.resume
	}
	return &environmentOwnerInFlightLease{state: object.state}, nil
}

func TestEnvironmentCloseWaitsForOwnerTokenRetainInFlight(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerInFlightState{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	object := &environmentOwnerInFlightObject{state: state}
	if err := env.Declare("item", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	object.blockRetain = true

	cloneResult := make(chan error, 1)
	go func() {
		_, err := runtime.CloneOwnedObjectReferencesFor(runtime.ObjectValue(object), token)
		cloneResult <- err
	}()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("second Host retain callback did not start")
	}

	closeErr := env.Close()
	if !errors.Is(closeErr, ErrEnvironmentCleanupPending) {
		t.Fatalf("Environment Close during in-flight retain = %v, want ErrEnvironmentCleanupPending", closeErr)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment completed Close while an owner-token retain was in flight")
	}
	// Status counts active leases plus in-flight acquisitions, so the declared
	// variable and the blocked Retain callback both contribute (d49772fc6).
	if closed, outstanding := token.Status(); !closed || outstanding != 2 {
		t.Fatalf("owner status during in-flight retain = (%v, %d), want (true, 2)", closed, outstanding)
	}

	close(state.resume)
	select {
	case err := <-cloneResult:
		if !errors.Is(err, runtime.ErrObjectReferenceOwnerClosed) {
			t.Fatalf("late clone result = %v, want ErrObjectReferenceOwnerClosed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight clone did not finish")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close retry after in-flight rollback: %v", err)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close after in-flight retain drained")
	}
	if closed, outstanding := token.Status(); !closed || outstanding != 0 {
		t.Fatalf("final owner status = (%v, %d), want (true, 0)", closed, outstanding)
	}
	if state.closes != 2 {
		t.Fatalf("Host lease Close calls = %d, want 2", state.closes)
	}
}


var errEnvironmentOwnerRetainAfterLease = errors.New("injected owner-aware retain failure after lease acquisition")

type environmentOwnerRollbackObject struct {
	state *environmentOwnerLeaseState
}

func (o *environmentOwnerRollbackObject) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if owner == nil {
		return nil, runtime.ErrObjectReferenceOwnerClosed
	}
	o.state.retains++
	o.state.retainedOwner = owner
	return &environmentOwnerLease{state: o.state}, errEnvironmentOwnerRetainAfterLease
}

func TestEnvironmentCloseRetriesOwnerRegisteredRollbackAndPrunesRegistry(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{fail: true}
	token := env.objectReferenceOwnerToken()

	_, cloneErr := runtime.CloneOwnedObjectReferencesFor(
		runtime.ObjectValue(&environmentOwnerRollbackObject{state: state}),
		token,
	)
	if !errors.Is(cloneErr, errEnvironmentOwnerRetainAfterLease) ||
		!errors.Is(cloneErr, errEnvironmentOwnerLeaseRelease) {
		t.Fatalf("owner-aware clone error = %v, want retain and rollback Release errors", cloneErr)
	}
	if state.retainedOwner != token {
		t.Fatalf("RetainObjectReferenceFor owner = %p, want Environment token %p", state.retainedOwner, token)
	}
	if handles, refs := token.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("token pending registry after rollback = (%d,%d), want (1,1)", handles, refs)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("Environment cleanup queue before handoff = %d, want 0", got)
	}

	// Transfer the exact rollback handle to Environment's ordered queue. Close
	// owns the retry; the token registry is only a parallel diagnostic index.
	env.retainPendingCloneCleanup(cloneErr)
	if got := env.pendingCloneCleanupCount(); got != 1 {
		t.Fatalf("Environment cleanup queue after handoff = %d, want 1", got)
	}
	done := token.Done()
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close: %v", err)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("Environment cleanup queue after Close = %d, want 0", got)
	}
	if handles, refs := token.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("token registry after Environment Close = (%d,%d), want (0,0)", handles, refs)
	}
	select {
	case <-done:
	default:
		t.Fatal("owner token Done remained open after Environment discharged rollback cleanup")
	}
	if state.retains != 1 || state.closes != 2 {
		t.Fatalf("Host retain/release calls = %d/%d, want 1/2", state.retains, state.closes)
	}
}


type environmentLValueExternalReleaseObject struct {
	releases int
}

func (*environmentLValueExternalReleaseObject) VBATypeName() string { return "EnvironmentLValueExternalRelease" }
func (o *environmentLValueExternalReleaseObject) Close() error {
	o.releases++
	return nil
}

func TestEnvironmentCloseSkipsExternallyCompletedLValueSnapshot(t *testing.T) {
	env := NewEnvironment()
	object := &environmentLValueExternalReleaseObject{}
	if err := env.retainLValueSnapshot(runtime.ObjectValue(object)); err != nil {
		t.Fatalf("retain indexed l-value snapshot: %v", err)
	}
	if len(env.lvalueCleanup) != 1 || env.lvalueCleanup[0].token == nil {
		t.Fatalf("l-value cleanup entries = %+v, want one tokenized snapshot", env.lvalueCleanup)
	}
	token := env.lvalueCleanup[0].token

	// A borrower/proxy owner releases the shared snapshot before Environment
	// teardown drains its fallback queue.
	if err := object.Close(); err != nil {
		t.Fatalf("external owner release: %v", err)
	}
	if !token.Complete() {
		t.Fatal("external owner failed to complete indexed l-value token")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close should discard stale snapshot entry: %v", err)
	}
	if object.releases != 1 {
		t.Fatalf("snapshot release count = %d, want exactly 1", object.releases)
	}
	if len(env.lvalueCleanup) != 0 || !env.closeComplete.Load() {
		t.Fatalf("remaining l-value entries=%d closeComplete=%v, want 0/true",
			len(env.lvalueCleanup), env.closeComplete.Load())
	}
	if pending := env.cleanupDependencies.Pending(); pending != 0 {
		t.Fatalf("Environment cleanup tokens pending = %d, want 0", pending)
	}
}


func TestEnvironmentCloseDiscardsExternallyCompletedCloneRollbackHandle(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{fail: true}
	owner := env.objectReferenceOwnerToken()

	_, cloneErr := runtime.CloneOwnedObjectReferencesFor(
		runtime.ObjectValue(&environmentOwnerRollbackObject{state: state}),
		owner,
	)
	if !errors.Is(cloneErr, errEnvironmentOwnerLeaseRelease) {
		t.Fatalf("clone rollback error = %v, want injected lease release failure", cloneErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone rollback error %T does not expose pending cleanup handle", cloneErr)
	}

	// The Environment queue and owner-token registry both retain this exact
	// handle. A secondary owner wins the retry before Environment.Close.
	env.retainPendingCloneCleanup(cloneErr)
	if got := env.pendingCloneCleanupCount(); got != 1 {
		t.Fatalf("Environment rollback queue = %d, want 1", got)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("secondary owner retry: %v", err)
	}
	if _, _, complete := pending.Status(); !complete {
		t.Fatal("secondary owner retry did not complete rollback handle")
	}
	if state.closes != 2 {
		t.Fatalf("release attempts before Environment.Close = %d, want 2 (one failed, one succeeded)", state.closes)
	}

	done := owner.Done()
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close should discard completed rollback handle: %v", err)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("Environment rollback queue after Close = %d, want 0", got)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("owner pending registry after Close = (%d,%d), want (0,0)", handles, refs)
	}
	select {
	case <-done:
	default:
		t.Fatal("owner Done remained open after stale rollback handle was pruned")
	}
	if state.closes != 2 {
		t.Fatalf("release attempts after Environment.Close = %d, want exactly 2", state.closes)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close after stale rollback handle was discarded")
	}
}
