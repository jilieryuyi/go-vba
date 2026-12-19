package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Source: internal/interpreter/environment_close_concurrent_contenders_test.go
// A single in-flight teardown must remain the sole owner even when many
// independent callers attempt Close while a Host Release callback is blocked.
func TestEnvironmentCloseRejectsConcurrentContenderBatch(t *testing.T) {
	const contenders = 32

	env := NewEnvironment()
	state := &environmentCloseReentrantState{}
	entered := make(chan struct{})
	release := make(chan struct{})
	object := &environmentCloseReentrantObject{state: state}
	object.onClose = func() {
		close(entered)
		<-release
	}
	if err := env.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}

	firstResult := make(chan error, 1)
	go func() { firstResult <- env.Close() }()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("timed out waiting for the first Close to enter Host Release")
	}

	results := make(chan error, contenders)
	for i := 0; i < contenders; i++ {
		go func() { results <- env.Close() }()
	}

	for i := 0; i < contenders; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrEnvironmentClosing) {
				close(release)
				<-firstResult
				t.Fatalf("concurrent Close contender %d returned %v, want ErrEnvironmentClosing", i, err)
			}
		case <-time.After(5 * time.Second):
			close(release)
			<-firstResult
			t.Fatalf("timed out waiting for concurrent Close contender %d (received %d of %d)", i, i, contenders)
		}
	}

	close(release)
	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("owning Close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for owning Close after releasing Host callback")
	}

	if state.closeCalls != 1 {
		t.Fatalf("Host Release callback count = %d, want exactly 1", state.closeCalls)
	}
	if !env.closed || env.closing {
		t.Fatalf("Environment lifecycle after Close: closed=%v closing=%v, want true/false", env.closed, env.closing)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("Host Release callback count after idempotent Close = %d, want 1", state.closeCalls)
	}
}

// Source: internal/interpreter/environment_close_inflight_declaration_clone_test.go
type environmentAdmissionCloneState struct {
	entered chan struct{}
	release chan struct{}
	mu sync.Mutex
	closeCalls int
}

type environmentAdmissionCloneObject struct {
	state *environmentAdmissionCloneState
}

func (object *environmentAdmissionCloneObject) CloneAutomationObjectReference() (runtime.Object, error) {
	close(object.state.entered)
	<-object.state.release
	return &environmentAdmissionCloneObject{state: object.state}, nil
}

func (object *environmentAdmissionCloneObject) Close() error {
	object.state.mu.Lock()
	object.state.closeCalls++
	object.state.mu.Unlock()
	return nil
}

func (state *environmentAdmissionCloneState) calls() int {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.closeCalls
}

func TestEnvironmentCloseRejectsWhileDeclarationCloneIsInFlight(t *testing.T) {
	env := NewEnvironment()
	state := &environmentAdmissionCloneState{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	declareDone := make(chan error, 1)
	go func() {
		declareDone <- env.Declare("object", runtime.ObjectValue(
			&environmentAdmissionCloneObject{state: state},
		), false)
	}()

	<-state.entered
	if err := env.Close(); err != ErrEnvironmentClosing {
		t.Fatalf("Close during in-flight declaration clone = %v, want ErrEnvironmentClosing", err)
	}
	if got := state.calls(); got != 0 {
		t.Fatalf("object Release calls before clone commits = %d, want 0", got)
	}

	close(state.release)
	if err := <-declareDone; err != nil {
		t.Fatalf("Declare after clone callback completes: %v", err)
	}
	if got := state.calls(); got != 0 {
		t.Fatalf("object Release calls after declaration = %d, want 0 before Close", got)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close after declaration commits: %v", err)
	}
	if got := state.calls(); got != 1 {
		t.Fatalf("owned clone Release calls = %d, want exactly 1", got)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close")
	}
}

// Source: internal/interpreter/environment_close_partial_failure_test.go
var errSelectiveRelease = errors.New("selective COM Release failure")

type selectiveReleaseState struct {
	attempts map[string]int
	failOnce map[string]bool
	order    []string
}

type selectiveReleaseObject struct {
	state *selectiveReleaseState
	name  string
}

func (o *selectiveReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &selectiveReleaseObject{state: o.state, name: o.name}, nil
}

func (o *selectiveReleaseObject) Close() error {
	o.state.order = append(o.state.order, o.name)
	o.state.attempts[o.name]++
	if o.state.failOnce[o.name] {
		delete(o.state.failOnce, o.name)
		return errSelectiveRelease
	}
	return nil
}

func TestEnvironmentCloseContinuesAfterIndependentReleaseFailure(t *testing.T) {
	state := &selectiveReleaseState{
		attempts: make(map[string]int),
		failOnce: map[string]bool{"B": true},
	}
	env := NewEnvironment()
	for _, name := range []string{"A", "B", "C"} {
		if err := env.Declare(name, runtime.ObjectValue(&selectiveReleaseObject{
			state: state,
			name:  name,
		}), false); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := env.Close()
	if !errors.Is(err, errSelectiveRelease) {
		t.Fatalf("first Close error = %v, want wrapped selective release error", err)
	}
	if want := []string{"C", "B", "A"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("first cleanup order = %v, want %v", state.order, want)
	}
	if state.attempts["A"] != 1 || state.attempts["B"] != 1 || state.attempts["C"] != 1 {
		t.Fatalf("first cleanup attempts = %v, want one attempt per variable", state.attempts)
	}

	// Successful siblings must be detached even though B failed. A retry must
	// visit only B, not release A or C a second time.
	state.order = nil
	if err := env.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if want := []string{"B"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", state.order, want)
	}
	if state.attempts["A"] != 1 || state.attempts["B"] != 2 || state.attempts["C"] != 1 {
		t.Fatalf("cleanup attempts after retry = %v, want A=1 B=2 C=1", state.attempts)
	}
}


// Indexed ByRef l-value snapshots are owned by the environment in which the
// argument expression was resolved, not by the callee activation borrowing
// the proxy. Closing a nested activation must not release the snapshot; the
// owner later retries only the snapshot whose Release failed.
func TestBorrowedActivationDoesNotReleaseCallerLValueSnapshots(t *testing.T) {
	state := &selectiveReleaseState{
		attempts: make(map[string]int),
		failOnce: map[string]bool{"B": true},
	}
	owner := NewEnvironment()
	if err := owner.Declare("target", runtime.Long(1), false); err != nil {
		t.Fatalf("declare caller target: %v", err)
	}
	target, err := owner.findVariable("target")
	if err != nil {
		t.Fatalf("find caller target: %v", err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.Variables = owner
	if _, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&selectiveReleaseObject{state: state, name: "A"}),
		runtime.ObjectValue(&selectiveReleaseObject{state: state, name: "B"}),
	}); err != nil {
		t.Fatalf("retain caller l-value snapshots: %v", err)
	}
	if len(owner.lvalueCleanup) != 2 {
		t.Fatalf("caller l-value snapshot registrations = %d, want 2", len(owner.lvalueCleanup))
	}
	borrower := NewChildEnvironment(owner)
	if err := borrower.BindReference("left", target); err != nil {
		t.Fatalf("bind borrowed ByRef alias: %v", err)
	}
	if err := borrower.Close(); err != nil {
		t.Fatalf("close borrower activation: %v", err)
	}
	if len(state.order) != 0 || state.attempts["A"] != 0 || state.attempts["B"] != 0 {
		t.Fatalf("borrower activation released caller snapshots: order=%v attempts=%v", state.order, state.attempts)
	}

	err = owner.Close()
	if !errors.Is(err, errSelectiveRelease) {
		t.Fatalf("owner Close error = %v, want retained snapshot Release failure", err)
	}
	if want := []string{"B", "A"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("owner snapshot cleanup order = %v, want %v", state.order, want)
	}
	if len(owner.lvalueCleanup) != 1 || state.attempts["A"] != 1 || state.attempts["B"] != 1 {
		t.Fatalf("owner retained snapshots=%d attempts=%v, want only failed B retained", len(owner.lvalueCleanup), state.attempts)
	}

	state.order = nil
	if err := owner.Close(); err != nil {
		t.Fatalf("retry owner Close: %v", err)
	}
	if want := []string{"B"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("retry snapshot cleanup order = %v, want %v", state.order, want)
	}
	if len(owner.lvalueCleanup) != 0 || state.attempts["A"] != 1 || state.attempts["B"] != 2 {
		t.Fatalf("snapshot cleanup after retry: pending=%d attempts=%v, want pending=0 A=1 B=2", len(owner.lvalueCleanup), state.attempts)
	}
}

// Source: internal/interpreter/environment_close_reentrant_release_test.go
type environmentCloseReentrantState struct {
	closeCalls int
	nestedErr  error
}

type environmentCloseReentrantObject struct {
	state      *environmentCloseReentrantState
	onClose    func()
	closeError func() error
}

func (o *environmentCloseReentrantObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentCloseReentrantObject{state: o.state, onClose: o.onClose, closeError: o.closeError}, nil
}

func (o *environmentCloseReentrantObject) Close() error {
	o.state.closeCalls++
	if o.onClose != nil {
		callback := o.onClose
		o.onClose = nil
		callback()
	}
	if o.closeError != nil {
		return o.closeError()
	}
	return nil
}

func TestEnvironmentCloseRejectsReentrantCloseFromReleaseCallback(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCloseReentrantState{}
	object := &environmentCloseReentrantObject{state: state}
	object.onClose = func() {
		state.nestedErr = env.Close()
	}
	if err := env.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("outer Close: %v", err)
	}
	if !errors.Is(state.nestedErr, ErrEnvironmentClosing) {
		t.Fatalf("nested Close error = %v, want ErrEnvironmentClosing", state.nestedErr)
	}
	if state.closeCalls != 1 {
		t.Fatalf("object Close calls = %d, want exactly 1", state.closeCalls)
	}
	if !env.closed || env.closing {
		t.Fatalf("environment lifecycle after Close: closed=%v closing=%v, want true/false", env.closed, env.closing)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Close after teardown: %v", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("object Close calls after idempotent Close = %d, want 1", state.closeCalls)
	}
}


func TestEnvironmentConcurrentCloseRejectsSecondTeardownPass(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCloseReentrantState{}
	entered := make(chan struct{})
	release := make(chan struct{})
	object := &environmentCloseReentrantObject{state: state}
	object.onClose = func() {
		close(entered)
		<-release
	}
	if err := env.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- env.Close()
	}()
	<-entered

	secondErr := env.Close()
	close(release)
	if err := <-firstResult; err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if !errors.Is(secondErr, ErrEnvironmentClosing) {
		t.Fatalf("concurrent Close error = %v, want ErrEnvironmentClosing", secondErr)
	}
	if state.closeCalls != 1 {
		t.Fatalf("object Close calls = %d, want exactly 1", state.closeCalls)
	}
	if !env.closed || env.closing {
		t.Fatalf("environment lifecycle after concurrent Close: closed=%v closing=%v, want true/false", env.closed, env.closing)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("object Close calls after idempotent Close = %d, want 1", state.closeCalls)
	}
}

func TestChildEnvironmentReleaseCallbackCannotDeadlockClosingParent(t *testing.T) {
	parent := NewEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}

	state := &environmentCloseReentrantState{}
	object := &environmentCloseReentrantObject{state: state}
	object.onClose = func() {
		state.nestedErr = parent.Close()
	}
	if err := child.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare child resource: %v", err)
	}

	if err := child.Close(); err != nil {
		t.Fatalf("child Close: %v", err)
	}
	if !errors.Is(state.nestedErr, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close from child release callback = %v, want ErrEnvironmentCleanupPending", state.nestedErr)
	}
	if state.closeCalls != 1 {
		t.Fatalf("child resource Close calls = %d, want 1", state.closeCalls)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("parent Close after child completed: %v", err)
	}
}

func TestNestedEnvironmentTeardownRequiresLeafToRootOrder(t *testing.T) {
	root := NewEnvironment()
	middle, err := NewChildEnvironmentChecked(root)
	if err != nil {
		t.Fatalf("create middle: %v", err)
	}
	leaf, err := NewChildEnvironmentChecked(middle)
	if err != nil {
		t.Fatalf("create leaf: %v", err)
	}

	if err := root.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("root Close with descendants = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := middle.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("middle Close with active leaf = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := leaf.Close(); err != nil {
		t.Fatalf("leaf Close: %v", err)
	}
	if err := middle.Close(); err != nil {
		t.Fatalf("middle Close after leaf: %v", err)
	}
	if err := root.Close(); err != nil {
		t.Fatalf("root Close after descendants: %v", err)
	}
}


func TestSiblingEnvironmentCloseAttemptsKeepParentAliveUntilAllChildrenFinish(t *testing.T) {
	parent := NewEnvironment()
	first, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create first child: %v", err)
	}
	second, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create second child: %v", err)
	}

	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	for name, child := range map[string]*Environment{"first": first, "second": second} {
		object := &environmentCloseReentrantObject{state: &environmentCloseReentrantState{}}
		object.onClose = func() {
			entered <- struct{}{}
			<-release
		}
		if err := child.Declare(name, runtime.ObjectValue(object), false); err != nil {
			t.Fatalf("declare %s child resource: %v", name, err)
		}
	}

	closeResults := make(chan error, 2)
	go func() { closeResults <- first.Close() }()
	go func() { closeResults <- second.Close() }()

	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatal("timed out waiting for sibling cleanup callbacks")
		}
	}
	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		close(release)
		t.Fatalf("parent Close while sibling callbacks are active = %v, want ErrEnvironmentCleanupPending", err)
	}

	close(release)
	for i := 0; i < 2; i++ {
		select {
		case err := <-closeResults:
			if err != nil {
				t.Fatalf("sibling Close %d: %v", i, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for sibling Close")
		}
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("parent Close after both siblings finish: %v", err)
	}
}


func TestChildEnvironmentCloseDoesNotReleaseBorrowedByRefAlias(t *testing.T) {
	parent := NewEnvironment()
	state := &environmentCloseReentrantState{}
	if err := parent.Declare("owner", runtime.ObjectValue(&environmentCloseReentrantObject{state: state}), false); err != nil {
		t.Fatalf("declare owner: %v", err)
	}
	target, err := parent.findVariable("owner")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}

	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	if err := child.BindReference("alias", target); err != nil {
		t.Fatalf("bind ByRef alias: %v", err)
	}
	if err := child.Close(); err != nil {
		t.Fatalf("close child alias scope: %v", err)
	}
	if state.closeCalls != 0 {
		t.Fatalf("owner release calls after alias scope Close = %d, want 0", state.closeCalls)
	}
	if _, err := parent.Get("owner"); err != nil {
		t.Fatalf("owner storage unavailable after alias scope Close: %v", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("close owner scope: %v", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("owner release calls after owner scope Close = %d, want exactly 1", state.closeCalls)
	}
}


// Forwarding a ByRef cell through multiple Environment frames must not
// transfer ownership to either intermediate alias scope.
func TestNestedEnvironmentByRefAliasChainReleasesOnlyAtOriginalOwner(t *testing.T) {
	root := NewEnvironment()
	state := &environmentCloseReentrantState{}
	if err := root.Declare("owner", runtime.ObjectValue(&environmentCloseReentrantObject{state: state}), false); err != nil {
		t.Fatalf("declare root owner: %v", err)
	}

	middle, err := NewChildEnvironmentChecked(root)
	if err != nil {
		t.Fatalf("create middle scope: %v", err)
	}
	rootCell, err := middle.findVariable("owner")
	if err != nil {
		t.Fatalf("resolve root owner through middle scope: %v", err)
	}
	if err := middle.BindReference("middleAlias", rootCell); err != nil {
		t.Fatalf("bind middle alias: %v", err)
	}

	leaf, err := NewChildEnvironmentChecked(middle)
	if err != nil {
		t.Fatalf("create leaf scope: %v", err)
	}
	middleCell, err := leaf.findVariable("middleAlias")
	if err != nil {
		t.Fatalf("resolve forwarded alias through leaf scope: %v", err)
	}
	if err := leaf.BindReference("leafAlias", middleCell); err != nil {
		t.Fatalf("bind leaf alias: %v", err)
	}

	if err := leaf.Close(); err != nil {
		t.Fatalf("close leaf alias scope: %v", err)
	}
	if state.closeCalls != 0 {
		t.Fatalf("owner release calls after leaf close = %d, want 0", state.closeCalls)
	}
	if err := middle.Close(); err != nil {
		t.Fatalf("close middle alias scope: %v", err)
	}
	if state.closeCalls != 0 {
		t.Fatalf("owner release calls after middle close = %d, want 0", state.closeCalls)
	}
	if got, err := root.Get("owner"); err != nil || got.Kind() != runtime.ObjectKind {
		t.Fatalf("root owner after alias chain teardown = %v, %v", got, err)
	}
	if err := root.Close(); err != nil {
		t.Fatalf("close root owner scope: %v", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("owner release calls after root close = %d, want exactly 1", state.closeCalls)
	}
}


// BindReference must reject a storage cell after its declaring Environment
// has completed teardown; an alias cannot extend the owner's lifetime.
func TestBindReferenceRejectsCellFromClosedOwnerEnvironment(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.Long(42), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	target, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close owner scope: %v", err)
	}

	aliasScope := NewEnvironment()
	if err := aliasScope.BindReference("stale", target); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("BindReference error = %v, want ErrEnvironmentParentClosed", err)
	}
	if _, err := aliasScope.Get("stale"); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("stale alias lookup error = %v, want ErrUnknownVariable", err)
	}
	if err := aliasScope.Close(); err != nil {
		t.Fatalf("close alias scope: %v", err)
	}
}

// BindReference must not mutate a scope whose teardown has completed.
func TestBindReferenceRejectsClosedAliasEnvironment(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.Long(7), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	target, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}
	aliasScope := NewEnvironment()
	if err := aliasScope.Close(); err != nil {
		t.Fatalf("close alias scope: %v", err)
	}
	if err := aliasScope.BindReference("alias", target); !errors.Is(err, ErrEnvironmentClosing) {
		t.Fatalf("BindReference error = %v, want ErrEnvironmentClosing", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close owner scope: %v", err)
	}
}


// BindReference uses a non-blocking destination lifecycle lease. It must
// reject a bind while another operation holds a read lease, rather than
// racing the scope's variable table or waiting through a reentrant callback.
func TestBindReferenceRejectsDestinationWithActiveDispatchLease(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.Long(11), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	target, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}
	destination := NewEnvironment()
	destination.dispatchMu.RLock()
	err = destination.BindReference("alias", target)
	destination.dispatchMu.RUnlock()
	if !errors.Is(err, ErrEnvironmentClosing) {
		t.Fatalf("BindReference error = %v, want ErrEnvironmentClosing", err)
	}
	if _, err := destination.Get("alias"); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("alias lookup error = %v, want ErrUnknownVariable", err)
	}
	if err := destination.Close(); err != nil {
		t.Fatalf("close destination: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close owner: %v", err)
	}
}

// A target owner that is in its exclusive teardown phase cannot be safely
// borrowed. TryRLock must fail promptly rather than blocking behind Close.
func TestBindReferenceRejectsTargetOwnerDuringExclusiveTeardown(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.Long(13), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	target, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}
	destination := NewEnvironment()
	owner.dispatchMu.Lock()
	err = destination.BindReference("alias", target)
	owner.dispatchMu.Unlock()
	if !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("BindReference error = %v, want ErrEnvironmentParentClosed", err)
	}
	if _, err := destination.Get("alias"); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("alias lookup error = %v, want ErrUnknownVariable", err)
	}
	if err := destination.Close(); err != nil {
		t.Fatalf("close destination: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close owner: %v", err)
	}
}

// Source: internal/interpreter/environment_close_rejects_reentrant_declare_test.go
var errEnvironmentCloseAdmissionRelease = errors.New("temporary Release failure")

type environmentCloseAdmissionState struct {
	env          *Environment
	declareErrs  []error
	releaseCalls int
}

type environmentCloseAdmissionObject struct {
	state *environmentCloseAdmissionState
}

func (object *environmentCloseAdmissionObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentCloseAdmissionObject{state: object.state}, nil
}

func (object *environmentCloseAdmissionObject) Close() error {
	state := object.state
	state.releaseCalls++
	state.declareErrs = append(state.declareErrs,
		state.env.Declare("late", runtime.Long(42), false))
	if state.releaseCalls == 1 {
		return errEnvironmentCloseAdmissionRelease
	}
	return nil
}

func TestEnvironmentCloseRejectsDeclarationFromReleaseCallback(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCloseAdmissionState{env: env}
	if err := env.Declare("resource", runtime.ObjectValue(
		&environmentCloseAdmissionObject{state: state},
	), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}

	if err := env.Close(); !errors.Is(err, errEnvironmentCloseAdmissionRelease) {
		t.Fatalf("first Environment.Close = %v, want temporary Release failure", err)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment marked complete while Release cleanup remains pending")
	}
	if state.releaseCalls != 1 {
		t.Fatalf("first Release calls = %d, want 1", state.releaseCalls)
	}
	if len(state.declareErrs) != 1 || !errors.Is(state.declareErrs[0], ErrEnvironmentClosed) {
		t.Fatalf("Declare from first Release callback = %v, want ErrEnvironmentClosed", state.declareErrs)
	}
	if _, exists := env.values["late"]; exists {
		t.Fatal("Release callback published a declaration after teardown admission closed")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("retry Environment.Close: %v", err)
	}
	if state.releaseCalls != 2 {
		t.Fatalf("total Release calls = %d, want 2 (one failed attempt and one retry)", state.releaseCalls)
	}
	if len(state.declareErrs) != 2 {
		t.Fatalf("Release callback count = %d, want 2", len(state.declareErrs))
	}
	for i, err := range state.declareErrs {
		if !errors.Is(err, ErrEnvironmentClosed) {
			t.Errorf("Declare from Release callback %d = %v, want ErrEnvironmentClosed", i+1, err)
		}
	}
	if _, exists := env.values["late"]; exists {
		t.Fatal("Release retry callback published a declaration after teardown admission closed")
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close after cleanup retry")
	}
}

// Source: internal/interpreter/environment_close_retry_contenders_test.go
func TestEnvironmentCloseRetryOwnsFailedReleaseAfterConcurrentContenders(t *testing.T) {
	const contenders = 32
	releaseFailure := errors.New("temporary Host Release failure")

	env := NewEnvironment()
	state := &environmentCloseReentrantState{}
	entered := make(chan struct{})
	unblock := make(chan struct{})
	attempts := 0
	object := &environmentCloseReentrantObject{state: state}
	object.onClose = func() {
		close(entered)
		<-unblock
	}
	object.closeError = func() error {
		attempts++
		if attempts == 1 {
			return releaseFailure
		}
		return nil
	}
	if err := env.Declare("resource", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}

	firstResult := make(chan error, 1)
	go func() { firstResult <- env.Close() }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(unblock)
		t.Fatal("timed out waiting for initial Host Release")
	}

	results := make(chan error, contenders)
	for i := 0; i < contenders; i++ {
		go func() { results <- env.Close() }()
	}
	for i := 0; i < contenders; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrEnvironmentClosing) {
				close(unblock)
				t.Fatalf("contender %d returned %v, want ErrEnvironmentClosing", i, err)
			}
		case <-time.After(5 * time.Second):
			close(unblock)
			t.Fatalf("timed out waiting for contender %d", i)
		}
	}

	close(unblock)
	select {
	case err := <-firstResult:
		if !errors.Is(err, releaseFailure) {
			t.Fatalf("initial Close error = %v, want release failure", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for failed owning Close")
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment marked complete after failed Host Release")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("Host Release attempts = %d, want failed attempt plus one successful retry", attempts)
	}
	if state.closeCalls != 2 {
		t.Fatalf("Host Close callback calls = %d, want 2 attempts", state.closeCalls)
	}
	if !env.closeComplete.Load() || env.closing {
		t.Fatalf("Environment lifecycle after successful retry: complete=%v closing=%v", env.closeComplete.Load(), env.closing)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Close after retry: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("Host Release attempts after idempotent Close = %d, want 2", attempts)
	}
}

// Source: internal/interpreter/environment_parent_failed_close_admission_test.go
// A failed parent Close is still a terminal admission boundary: retryable
// cleanup does not make the Environment available for new lexical children.
func TestEnvironmentRejectsChildCreationAfterFailedParentClose(t *testing.T) {
	parent := NewEnvironment()
	state := &parentChildReleaseState{failures: 1}
	if err := parent.Declare("owned", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare parent-owned object: %v", err)
	}

	if err := parent.Close(); err == nil {
		t.Fatal("first parent Close should retain the transient Release failure")
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent published completion after failed Release")
	}
	if state.attempts != 1 {
		t.Fatalf("Release attempts after failed Close = %d, want 1", state.attempts)
	}

	if child, err := NewChildEnvironmentChecked(parent); !errors.Is(err, ErrEnvironmentParentClosed) || child != nil {
		t.Fatalf("child creation during retryable parent teardown = (%v, %v), want (nil, ErrEnvironmentParentClosed)", child, err)
	}
	if got := len(parent.children); got != 0 {
		t.Fatalf("parent child registry after rejected creation = %d, want 0", got)
	}

	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close: %v", err)
	}
	if !parent.closeComplete.Load() || state.attempts != 2 {
		t.Fatalf("parent retry state: complete=%v Release attempts=%d, want true and 2", parent.closeComplete.Load(), state.attempts)
	}
}


// The legacy constructor cannot return an error. It must therefore return an
// inert scope whose public lifecycle operations preserve the admission error.
func TestLegacyChildConstructorReturnsInertScopeAfterFailedParentClose(t *testing.T) {
	parent := NewEnvironment()
	state := &parentChildReleaseState{failures: 1}
	if err := parent.Declare("owned", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare parent-owned object: %v", err)
	}
	if err := parent.Close(); err == nil {
		t.Fatal("first parent Close should retain the transient Release failure")
	}

	before := len(parent.children)
	child := NewChildEnvironment(parent)
	if child == nil {
		t.Fatal("legacy child constructor returned nil")
	}
	if err := child.Declare("must-not-exist", runtime.Empty(), false); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("Declare on rejected legacy child = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := child.Close(); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("Close on rejected legacy child = %v, want ErrEnvironmentParentClosed", err)
	}
	if got := len(parent.children); got != before {
		t.Fatalf("parent child registry changed from %d to %d after rejected legacy construction", before, got)
	}
	if state.attempts != 1 {
		t.Fatalf("parent-owned Host Release attempts = %d, want 1 (child must not retry parent cleanup)", state.attempts)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close: %v", err)
	}
	if state.attempts != 2 || !parent.closeComplete.Load() {
		t.Fatalf("parent retry state: attempts=%d complete=%v, want 2/true", state.attempts, parent.closeComplete.Load())
	}
}


func TestRejectedLegacyChildPreservesAdmissionErrorAcrossPublicAPIs(t *testing.T) {
	parent := NewEnvironment()
	state := &parentChildReleaseState{failures: 1}
	if err := parent.Declare("source", runtime.String("before"), false); err != nil {
		t.Fatalf("declare parent source: %v", err)
	}
	if err := parent.Declare("release-probe", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare parent release probe: %v", err)
	}
	source := parent.values["source"]
	if err := parent.Close(); err == nil {
		t.Fatal("first parent Close should fail and remain retryable")
	}

	child := NewChildEnvironment(parent)
	if err := child.BindReference("alias", source); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("BindReference on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if _, err := child.Get("source"); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("Get on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := child.Assign("source", runtime.String("after"), ast.LetAssignment); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("Assign on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if _, err := child.IsDeclaredVariant("source"); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("IsDeclaredVariant on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := child.DeclareFixedLengthString("source", 8); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("DeclareFixedLengthString on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if _, err := child.localCell("source"); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("localCell on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if got, err := parent.Get("source"); err == nil {
		t.Errorf("parent Get after failed Close unexpectedly succeeded with %v", got)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close: %v", err)
	}
}


func TestEnvironmentGetAndAssignHoldLifecycleReadLease(t *testing.T) {
	env := NewEnvironment()
	entered := make(chan struct{})
	release := make(chan struct{})
	cell := &variable{
		name: "proxy",
		readValue: func() (runtime.Variant, error) {
			close(entered)
			<-release
			return runtime.String("value"), nil
		},
	}
	if err := env.BindReference("proxy", cell); err != nil {
		t.Fatalf("bind proxy: %v", err)
	}

	readDone := make(chan error, 1)
	go func() {
		_, err := env.Get("proxy")
		readDone <- err
	}()
	<-entered
	if err := env.Close(); !errors.Is(err, ErrEnvironmentClosing) {
		t.Fatalf("Close during proxy read = %v, want ErrEnvironmentClosing", err)
	}
	close(release)
	if err := <-readDone; err != nil {
		t.Fatalf("proxy read: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close after proxy read: %v", err)
	}
	if _, err := env.Get("proxy"); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("Get after Close = %v, want ErrEnvironmentClosed", err)
	}
	if err := env.Assign("proxy", runtime.String("next"), ast.LetAssignment); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("Assign after Close = %v, want ErrEnvironmentClosed", err)
	}
}


func TestEnvironmentDeclarationAndMetadataAPIsRespectLifecycleLease(t *testing.T) {
	env := NewEnvironment()
	calls := []struct {
		name string
		call func() error
	}{
		{name: "Declare", call: func() error { return env.Declare("plain", runtime.Empty(), false) }},
		{name: "DeclareTyped", call: func() error { return env.DeclareTyped("typed", runtime.Empty(), runtime.StringKind, false) }},
		{name: "DeclareUserDefinedType", call: func() error { return env.DeclareUserDefinedType("udt", runtime.Empty(), "T", "module:T", false) }},
		{name: "DeclareVariant", call: func() error { return env.DeclareVariant("variant", runtime.Empty(), false) }},
		{name: "DeclareFixedLengthString", call: func() error { return env.DeclareFixedLengthString("missing", 8) }},
		{name: "IsDeclaredVariant", call: func() error { _, err := env.IsDeclaredVariant("missing"); return err }},
	}

	env.dispatchMu.Lock()
	for _, tc := range calls {
		if err := tc.call(); !errors.Is(err, ErrEnvironmentClosing) {
			t.Errorf("%s during exclusive lifecycle transition = %v, want ErrEnvironmentClosing", tc.name, err)
		}
	}
	env.dispatchMu.Unlock()

	if err := env.Declare("plain", runtime.String("ok"), false); err != nil {
		t.Fatalf("Declare after rejected attempts: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	for _, tc := range calls {
		if err := tc.call(); !errors.Is(err, ErrEnvironmentClosed) {
			t.Errorf("%s after Close = %v, want ErrEnvironmentClosed", tc.name, err)
		}
	}
}


func TestVariableCellSerializesReadsAndWrites(t *testing.T) {
	t.Run("write rejected during read callback", func(t *testing.T) {
		env := NewEnvironment()
		entered := make(chan struct{})
		release := make(chan struct{})
		cell := &variable{
			name: "shared",
			readValue: func() (runtime.Variant, error) {
				close(entered)
				<-release
				return runtime.String("before"), nil
			},
		}
		if err := env.BindReference("shared", cell); err != nil {
			t.Fatalf("BindReference: %v", err)
		}
		readDone := make(chan error, 1)
		go func() {
			_, err := env.Get("shared")
			readDone <- err
		}()
		<-entered
		if err := env.Assign("shared", runtime.String("after"), ast.LetAssignment); !errors.Is(err, ErrVariableBusy) {
			t.Fatalf("Assign during read callback = %v, want ErrVariableBusy", err)
		}
		close(release)
		if err := <-readDone; err != nil {
			t.Fatalf("Get: %v", err)
		}
	})

	t.Run("read rejected during write callback", func(t *testing.T) {
		env := NewEnvironment()
		entered := make(chan struct{})
		release := make(chan struct{})
		cell := &variable{
			name: "shared",
			value: runtime.String("before"),
			writeValue: func(runtime.Variant, ast.AssignmentKind) error {
				close(entered)
				<-release
				return nil
			},
		}
		if err := env.BindReference("shared", cell); err != nil {
			t.Fatalf("BindReference: %v", err)
		}
		writeDone := make(chan error, 1)
		go func() {
			writeDone <- env.Assign("shared", runtime.String("after"), ast.LetAssignment)
		}()
		<-entered
		if _, err := env.Get("shared"); !errors.Is(err, ErrVariableBusy) {
			t.Fatalf("Get during write callback = %v, want ErrVariableBusy", err)
		}
		close(release)
		if err := <-writeDone; err != nil {
			t.Fatalf("Assign: %v", err)
		}
	})
}

// Source: internal/interpreter/environment_parent_lifecycle_regression_test.go
type inFlightObjectCleanupProbe struct {
	onClose func()
}

func (o *inFlightObjectCleanupProbe) CloneAutomationObjectReference() (runtime.Object, error) {
	return &inFlightObjectCleanupProbe{onClose: o.onClose}, nil
}

func (o *inFlightObjectCleanupProbe) Close() error {
	if o.onClose != nil {
		o.onClose()
	}
	return nil
}

func TestEnvironmentCleanupDiagnosticsCountInFlightVariableObjectRelease(t *testing.T) {
	environment := NewEnvironment()
	cell := &variable{
		name: "probe",
		ownerEnvironment: environment,
		pendingObjectCleanup: []runtime.Variant{
			runtime.ObjectValue(&inFlightObjectCleanupProbe{
				onClose: func() {
					_, _, _, _, pending := environment.cloneCleanupStatus()
					if pending != 1 {
						t.Errorf("pending object cleanup during Release = %d, want 1", pending)
					}
				},
			}),
		},
	}
	environment.values = map[string]*variable{"probe": cell}
	environment.order = []*variable{cell}

	if err := environment.Close(); err != nil {
		t.Fatalf("close Environment: %v", err)
	}
	if _, _, _, _, pending := environment.cloneCleanupStatus(); pending != 0 {
		t.Fatalf("pending object cleanup after Close = %d, want 0", pending)
	}
}

func TestEnvironmentParentWaitsForLiveChildAndReleasesOwnership(t *testing.T) {
	parent := NewEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close with live child = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent marked complete while child is still live")
	}

	if err := child.Close(); err != nil {
		t.Fatalf("close child Environment: %v", err)
	}
	if !child.closeComplete.Load() {
		t.Fatal("child did not publish completed close")
	}

	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close after child completion: %v", err)
	}
	if !parent.closeComplete.Load() {
		t.Fatal("parent did not complete after child ownership was released")
	}
}

func TestEnvironmentRejectsChildCreationAfterParentClose(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent Environment: %v", err)
	}

	if child, err := NewChildEnvironmentChecked(parent); !errors.Is(err, ErrEnvironmentParentClosed) || child != nil {
		t.Fatalf("NewChildEnvironmentChecked after parent Close = (%v, %v), want (nil, ErrEnvironmentParentClosed)", child, err)
	}
}


type parentChildReleaseState struct {
	attempts int
	failures int
}

type parentChildReleaseObject struct {
	state *parentChildReleaseState
}

func (o *parentChildReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &parentChildReleaseObject{state: o.state}, nil
}

func (o *parentChildReleaseObject) Close() error {
	o.state.attempts++
	if o.state.attempts <= o.state.failures {
		return errors.New("transient child-owned object Release failure")
	}
	return nil
}

func TestEnvironmentParentRemainsBlockedUntilChildCleanupRetrySucceeds(t *testing.T) {
	parent := NewEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	state := &parentChildReleaseState{failures: 1}
	if err := child.Declare("owned", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare child-owned object: %v", err)
	}

	if err := child.Close(); err == nil {
		t.Fatal("first child Close should report transient object Release failure")
	}
	if child.closeComplete.Load() {
		t.Fatal("child marked complete after failed object Release")
	}
	if state.attempts != 1 {
		t.Fatalf("child object Release attempts after first Close = %d, want 1", state.attempts)
	}

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close while child cleanup is pending = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent marked complete while child-owned cleanup remains pending")
	}

	if err := child.Close(); err != nil {
		t.Fatalf("retry child Close: %v", err)
	}
	if !child.closeComplete.Load() || state.attempts != 2 {
		t.Fatalf("child retry state: complete=%v Release attempts=%d, want true and 2", child.closeComplete.Load(), state.attempts)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close after child cleanup succeeds: %v", err)
	}
	if !parent.closeComplete.Load() {
		t.Fatal("parent did not complete after child cleanup succeeded")
	}
}

func TestEnvironmentGrandparentWaitsForNestedChildTeardown(t *testing.T) {
	grandparent := NewEnvironment()
	parent, err := NewChildEnvironmentChecked(grandparent)
	if err != nil {
		t.Fatalf("create parent Environment: %v", err)
	}
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create nested child Environment: %v", err)
	}

	if err := grandparent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("grandparent Close with nested descendants = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close with live child = %v, want ErrEnvironmentCleanupPending", err)
	}
	if grandparent.closeComplete.Load() || parent.closeComplete.Load() {
		t.Fatal("an ancestor completed while a descendant remained live")
	}

	if err := child.Close(); err != nil {
		t.Fatalf("close leaf child: %v", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent after leaf child: %v", err)
	}
	if err := grandparent.Close(); err != nil {
		t.Fatalf("close grandparent after descendants: %v", err)
	}
	if !child.closeComplete.Load() || !parent.closeComplete.Load() || !grandparent.closeComplete.Load() {
		t.Fatal("nested Environment hierarchy did not fully close")
	}
}


func TestEnvironmentChildLValueCleanupKeepsTokenIdentityAcrossRetry(t *testing.T) {
	parent := NewEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	registry := NewCleanupDependencyRegistry()
	state := &lvalueCleanupRetryState{failNext: 1, label: "child-lvalue"}
	value := ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: state})
	if err := child.retainLValueSnapshots([]runtime.Variant{value}, registry); err != nil {
		t.Fatalf("retain child l-value snapshot: %v", err)
	}
	if len(child.lvalueCleanup) != 1 || child.lvalueCleanup[0].token == nil {
		t.Fatalf("child l-value cleanup records = %d, want one record with token", len(child.lvalueCleanup))
	}
	token := child.lvalueCleanup[0].token
	tokenID := token.ID()
	if tokenID == 0 || token.Owner() != cleanupOwnerEnvironmentLValue {
		t.Fatalf("initial token identity/owner = %d/%q, want nonzero/%q", tokenID, token.Owner(), cleanupOwnerEnvironmentLValue)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant before child Close: %v", err)
	}

	if err := child.Close(); err == nil {
		t.Fatal("first child Close should report transient l-value Release failure")
	}
	if len(child.lvalueCleanup) != 1 || child.lvalueCleanup[0].token != token {
		t.Fatal("failed child cleanup did not retain the exact original l-value token")
	}
	if child.lvalueCleanup[0].token.ID() != tokenID || token.Owner() != cleanupOwnerEnvironmentLValue {
		t.Fatalf("token changed across failed Close: ID=%d owner=%q, want ID=%d owner=%q",
			child.lvalueCleanup[0].token.ID(), token.Owner(), tokenID, cleanupOwnerEnvironmentLValue)
	}
	if registry.Pending() != 1 || registry.PendingFor(cleanupOwnerEnvironmentLValue) != 1 {
		t.Fatalf("registry after failed child Close: pending=%d owner count=%d, want 1/1",
			registry.Pending(), registry.PendingFor(cleanupOwnerEnvironmentLValue))
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after failed child Close: %v", err)
	}
	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close with child token pending = %v, want ErrEnvironmentCleanupPending", err)
	}

	if err := child.Close(); err != nil {
		t.Fatalf("retry child Close: %v", err)
	}
	if len(child.lvalueCleanup) != 0 || registry.Pending() != 0 || token.Owner() != "" {
		t.Fatalf("successful retry state: records=%d pending=%d token owner=%q, want 0/0/empty",
			len(child.lvalueCleanup), registry.Pending(), token.Owner())
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after successful child retry: %v", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("parent Close after child token completion: %v", err)
	}
	if !child.closeComplete.Load() || !parent.closeComplete.Load() {
		t.Fatal("child and parent must both complete after token is discharged")
	}
}


func TestEnvironmentCloseRejectsReentrantCloseFromHostRelease(t *testing.T) {
	environment := NewEnvironment()
	var reentrantErr error
	probe := &inFlightObjectCleanupProbe{onClose: func() {
		reentrantErr = environment.Close()
	}}
	if err := environment.Declare("reentrant", runtime.ObjectValue(probe), false); err != nil {
		t.Fatalf("Declare reentrant object: %v", err)
	}

	if err := environment.Close(); err != nil {
		t.Fatalf("outer Environment.Close: %v", err)
	}
	if !errors.Is(reentrantErr, ErrEnvironmentClosing) {
		t.Fatalf("reentrant Environment.Close error = %v, want ErrEnvironmentClosing", reentrantErr)
	}
	if !environment.closeComplete.Load() {
		t.Fatal("outer Environment.Close did not publish completion")
	}
	if err := environment.Close(); err != nil {
		t.Fatalf("idempotent Environment.Close after completion: %v", err)
	}
}


type blockingEnvironmentReleaseObject struct {
	entered chan struct{}
	release chan struct{}
	calls   atomic.Int32
	once    sync.Once
}

func (o *blockingEnvironmentReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return o, nil
}

func (o *blockingEnvironmentReleaseObject) Close() error {
	o.calls.Add(1)
	o.once.Do(func() { close(o.entered) })
	<-o.release
	return nil
}

func TestEnvironmentConcurrentCloseRejectsSecondTeardown(t *testing.T) {
	environment := NewEnvironment()
	object := &blockingEnvironmentReleaseObject{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	if err := environment.Declare("blocking", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("Declare blocking object: %v", err)
	}

	firstResult := make(chan error, 1)
	go func() { firstResult <- environment.Close() }()
	<-object.entered

	secondResult := make(chan error, 1)
	go func() { secondResult <- environment.Close() }()
	if err := <-secondResult; !errors.Is(err, ErrEnvironmentClosing) {
		t.Fatalf("second concurrent Close = %v, want ErrEnvironmentClosing", err)
	}
	if environment.closeComplete.Load() {
		t.Fatal("Environment published completion while the first Release callback was blocked")
	}

	close(object.release)
	if err := <-firstResult; err != nil {
		t.Fatalf("first concurrent Close: %v", err)
	}
	if got := object.calls.Load(); got != 1 {
		t.Fatalf("Host Release calls = %d, want exactly 1", got)
	}
	if !environment.closeComplete.Load() {
		t.Fatal("first Close did not publish completion")
	}
}

func TestEnvironmentParentCloseWaitsWhileChildReleaseIsInFlight(t *testing.T) {
	parent := NewEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	object := &blockingEnvironmentReleaseObject{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	if err := child.Declare("blocking", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("Declare child object: %v", err)
	}

	childResult := make(chan error, 1)
	go func() { childResult <- child.Close() }()
	<-object.entered

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close during child Release = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent published completion while child Release was in flight")
	}

	close(object.release)
	if err := <-childResult; err != nil {
		t.Fatalf("child Close: %v", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close after child completion: %v", err)
	}
	if got := object.calls.Load(); got != 1 {
		t.Fatalf("child Host Release calls = %d, want exactly 1", got)
	}
	if !child.closeComplete.Load() || !parent.closeComplete.Load() {
		t.Fatal("parent/child hierarchy did not complete after Release")
	}
}


func TestEnvironmentChildCreationRacingParentClose(t *testing.T) {
	for iteration := 0; iteration < 100; iteration++ {
		parent := NewEnvironment()
		start := make(chan struct{})
		type creationResult struct {
			child *Environment
			err   error
		}
		created := make(chan creationResult, 1)
		closed := make(chan error, 1)

		go func() {
			<-start
			child, err := NewChildEnvironmentChecked(parent)
			created <- creationResult{child: child, err: err}
		}()
		go func() {
			<-start
			closed <- parent.Close()
		}()
		close(start)

		creation := <-created
		closeErr := <-closed
		if creation.err == nil {
			if creation.child == nil || creation.child.parent != parent {
				t.Fatalf("iteration %d: successful child creation returned an invalid child", iteration)
			}
			if closeErr == nil {
				t.Fatalf("iteration %d: parent Close succeeded despite a registered live child", iteration)
			}
			if !errors.Is(closeErr, ErrEnvironmentCleanupPending) && !errors.Is(closeErr, ErrEnvironmentClosing) {
				t.Fatalf("iteration %d: parent Close with registered child = %v, want cleanup pending or closing", iteration, closeErr)
			}
			if parent.closeComplete.Load() {
				t.Fatalf("iteration %d: parent completed while successfully created child remained live", iteration)
			}
			if err := creation.child.Close(); err != nil {
				t.Fatalf("iteration %d: close created child: %v", iteration, err)
			}
			if err := parent.Close(); err != nil {
				t.Fatalf("iteration %d: retry parent Close: %v", iteration, err)
			}
		} else {
			if creation.child != nil || !errors.Is(creation.err, ErrEnvironmentParentClosed) {
				t.Fatalf("iteration %d: failed child creation = (%v, %v), want (nil, ErrEnvironmentParentClosed)", iteration, creation.child, creation.err)
			}
			if closeErr != nil && !errors.Is(closeErr, ErrEnvironmentClosing) {
				t.Fatalf("iteration %d: parent Close after rejected child creation = %v, want nil or ErrEnvironmentClosing", iteration, closeErr)
			}
			if errors.Is(closeErr, ErrEnvironmentClosing) {
				if err := parent.Close(); err != nil {
					t.Fatalf("iteration %d: retry parent Close after transient lifecycle lock: %v", iteration, err)
				}
			}
			if !parent.closeComplete.Load() {
				t.Fatalf("iteration %d: parent did not complete after child creation was rejected", iteration)
			}
		}
	}
}


func TestEnvironmentParentCloseRacingChildCompletion(t *testing.T) {
	for iteration := 0; iteration < 100; iteration++ {
		parent := NewEnvironment()
		child, err := NewChildEnvironmentChecked(parent)
		if err != nil {
			t.Fatalf("iteration %d: create child: %v", iteration, err)
		}
		object := &blockingEnvironmentReleaseObject{
			entered: make(chan struct{}),
			release: make(chan struct{}),
		}
		if err := child.Declare("blocking", runtime.ObjectValue(object), false); err != nil {
			t.Fatalf("iteration %d: Declare child object: %v", iteration, err)
		}

		childResult := make(chan error, 1)
		go func() { childResult <- child.Close() }()
		<-object.entered

		// Release the child and start the parent attempt from the same barrier.
		// Parent may observe either the still-live child or its published
		// completion, but it must never complete before child cleanup does.
		startParent := make(chan struct{})
		parentResult := make(chan error, 1)
		go func() {
			<-startParent
			parentResult <- parent.Close()
		}()
		close(object.release)
		close(startParent)

		childErr := <-childResult
		parentErr := <-parentResult
		if childErr != nil {
			t.Fatalf("iteration %d: child Close: %v", iteration, childErr)
		}
		if parentErr != nil && !errors.Is(parentErr, ErrEnvironmentCleanupPending) && !errors.Is(parentErr, ErrEnvironmentClosing) {
			t.Fatalf("iteration %d: parent Close during child completion = %v, want nil or retryable lifecycle error", iteration, parentErr)
		}
		if !child.closeComplete.Load() {
			t.Fatalf("iteration %d: child Close returned without publishing completion", iteration)
		}
		if parentErr != nil {
			if parent.closeComplete.Load() {
				t.Fatalf("iteration %d: parent published completion despite returning an error", iteration)
			}
			if err := parent.Close(); err != nil {
				t.Fatalf("iteration %d: retry parent Close: %v", iteration, err)
			}
		}
		if !parent.closeComplete.Load() {
			t.Fatalf("iteration %d: parent did not complete after child teardown", iteration)
		}
		if got := object.calls.Load(); got != 1 {
			t.Fatalf("iteration %d: child Host Release calls = %d, want 1", iteration, got)
		}
	}
}


func TestEnvironmentParentChildRegistryTracksRetryCompletion(t *testing.T) {
	parent := NewEnvironment()
	failingChild, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create failing child: %v", err)
	}
	successfulChild, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create successful child: %v", err)
	}
	if got := len(parent.children); got != 2 {
		t.Fatalf("registered children before teardown = %d, want 2", got)
	}

	state := &lvalueCleanupRetryState{failNext: 1, label: "parent-child-registry"}
	value := ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: state})
	if err := failingChild.retainLValueSnapshots([]runtime.Variant{value}, NewCleanupDependencyRegistry()); err != nil {
		t.Fatalf("retain failing child cleanup: %v", err)
	}

	if err := successfulChild.Close(); err != nil {
		t.Fatalf("close successful child: %v", err)
	}
	parent.childrenMu.Lock()
	_, successfulStillRegistered := parent.children[successfulChild]
	_, failingStillRegistered := parent.children[failingChild]
	parent.childrenMu.Unlock()
	if successfulStillRegistered {
		t.Fatal("successfully closed child remains in parent's child registry")
	}
	if !failingStillRegistered {
		t.Fatal("child with failed cleanup was removed from parent's child registry")
	}

	if err := failingChild.Close(); err == nil {
		t.Fatal("first failing-child Close should preserve its retry obligation")
	}
	parent.childrenMu.Lock()
	_, failingStillRegistered = parent.children[failingChild]
	parent.childrenMu.Unlock()
	if !failingStillRegistered {
		t.Fatal("child with outstanding cleanup retry was removed from parent's child registry")
	}
	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close with failed child retry = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent completed while child cleanup remained pending")
	}

	if err := failingChild.Close(); err != nil {
		t.Fatalf("retry failing child Close: %v", err)
	}
	parent.childrenMu.Lock()
	remainingChildren := len(parent.children)
	_, failingStillRegistered = parent.children[failingChild]
	parent.childrenMu.Unlock()
	if remainingChildren != 0 || failingStillRegistered {
		t.Fatalf("parent child registry after successful retries: len=%d failingChildRegistered=%v, want 0/false",
			remainingChildren, failingStillRegistered)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent after all child retries: %v", err)
	}
	if !parent.closeComplete.Load() {
		t.Fatal("parent did not complete after child registry became empty")
	}
}


func TestEnvironmentNestedCleanupFailureBlocksEveryAncestor(t *testing.T) {
	grandparent := NewEnvironment()
	parent, err := NewChildEnvironmentChecked(grandparent)
	if err != nil {
		t.Fatalf("create parent: %v", err)
	}
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}

	state := &lvalueCleanupRetryState{failNext: 1, label: "nested-descendant"}
	registry := NewCleanupDependencyRegistry()
	value := ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: state})
	if err := child.retainLValueSnapshots([]runtime.Variant{value}, registry); err != nil {
		t.Fatalf("retain descendant cleanup: %v", err)
	}
	token := child.lvalueCleanup[0].token
	if token == nil || registry.Pending() != 1 {
		t.Fatalf("initial descendant cleanup state: token=%v pending=%d, want token and 1", token, registry.Pending())
	}

	if err := child.Close(); err == nil {
		t.Fatal("first leaf Close should retain its transient cleanup failure")
	}
	if child.closeComplete.Load() {
		t.Fatal("leaf published completion despite failed cleanup")
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry after leaf cleanup failure: %v", err)
	}

	for name, ancestor := range map[string]*Environment{"parent": parent, "grandparent": grandparent} {
		if err := ancestor.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
			t.Fatalf("%s Close with live descendant = %v, want ErrEnvironmentCleanupPending", name, err)
		}
		if ancestor.closeComplete.Load() {
			t.Fatalf("%s completed while leaf cleanup remained pending", name)
		}
	}
	if registry.Pending() != 1 || token.Owner() != cleanupOwnerEnvironmentLValue {
		t.Fatalf("descendant dependency changed while ancestors were blocked: pending=%d owner=%q",
			registry.Pending(), token.Owner())
	}

	if err := child.Close(); err != nil {
		t.Fatalf("retry leaf Close: %v", err)
	}
	if registry.Pending() != 0 || token.Owner() != "" {
		t.Fatalf("leaf retry did not discharge original dependency: pending=%d owner=%q",
			registry.Pending(), token.Owner())
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry after leaf retry: %v", err)
	}

	if err := parent.Close(); err != nil {
		t.Fatalf("close parent after leaf retry: %v", err)
	}
	if err := grandparent.Close(); err != nil {
		t.Fatalf("close grandparent after parent: %v", err)
	}
	if !child.closeComplete.Load() || !parent.closeComplete.Load() || !grandparent.closeComplete.Load() {
		t.Fatal("nested hierarchy did not complete after leaf cleanup retry")
	}
	if got := state.releases; got != 1 {
		t.Fatalf("leaf Host Release successful releases = %d, want exactly 1 after retry", got)
	}
}


func TestEnvironmentHostReleaseCanReenterAncestorClose(t *testing.T) {
	grandparent := NewEnvironment()
	parent, err := NewChildEnvironmentChecked(grandparent)
	if err != nil {
		t.Fatalf("create parent: %v", err)
	}
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}

	var parentReentrantErr, grandparentReentrantErr error
	probe := &inFlightObjectCleanupProbe{onClose: func() {
		parentReentrantErr = parent.Close()
		grandparentReentrantErr = grandparent.Close()
	}}
	if err := child.Declare("reentrant-ancestor-release", runtime.ObjectValue(probe), false); err != nil {
		t.Fatalf("declare child Host object: %v", err)
	}

	if err := child.Close(); err != nil {
		t.Fatalf("close child: %v", err)
	}
	if !errors.Is(parentReentrantErr, ErrEnvironmentCleanupPending) {
		t.Fatalf("reentrant parent Close = %v, want ErrEnvironmentCleanupPending", parentReentrantErr)
	}
	if !errors.Is(grandparentReentrantErr, ErrEnvironmentCleanupPending) {
		t.Fatalf("reentrant grandparent Close = %v, want ErrEnvironmentCleanupPending", grandparentReentrantErr)
	}
	if child.closeComplete.Load() == false {
		t.Fatal("child did not complete after Host Release callback returned")
	}
	if parent.closeComplete.Load() || grandparent.closeComplete.Load() {
		t.Fatal("ancestor completed reentrantly while descendant Release was in flight")
	}

	if err := parent.Close(); err != nil {
		t.Fatalf("close parent after child completion: %v", err)
	}
	if err := grandparent.Close(); err != nil {
		t.Fatalf("close grandparent after parent completion: %v", err)
	}
	if !parent.closeComplete.Load() || !grandparent.closeComplete.Load() {
		t.Fatal("ancestor hierarchy did not complete after descendant teardown")
	}
}


type concurrentEnvironmentCloseObject struct {
	calls   atomic.Int32
	entered chan struct{}
	resume  chan struct{}
}

func (object *concurrentEnvironmentCloseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return object, nil
}

func (object *concurrentEnvironmentCloseObject) Close() error {
	if object.calls.Add(1) == 1 {
		close(object.entered)
		<-object.resume
	}
	return nil
}

func TestEnvironmentConcurrentCloseDoesNotDuplicateReleaseOrCompleteEarly(t *testing.T) {
	env := NewEnvironment()
	object := &concurrentEnvironmentCloseObject{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	if err := env.Declare("blocking", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare blocking object: %v", err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- env.Close() }()
	<-object.entered

	if err := env.Close(); !errors.Is(err, ErrEnvironmentClosing) {
		t.Fatalf("overlapping Environment.Close error = %v, want ErrEnvironmentClosing", err)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment published close completion while the first Release callback was blocked")
	}
	if got := object.calls.Load(); got != 1 {
		t.Fatalf("Release calls while first Close is blocked = %d, want exactly 1", got)
	}

	close(object.resume)
	if err := <-firstDone; err != nil {
		t.Fatalf("first Environment.Close: %v", err)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not publish close completion after Release returned")
	}
	if got := object.calls.Load(); got != 1 {
		t.Fatalf("final Release calls = %d, want exactly 1", got)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("idempotent Environment.Close after completion: %v", err)
	}
	if got := object.calls.Load(); got != 1 {
		t.Fatalf("Release calls after idempotent Close = %d, want exactly 1", got)
	}
}


func TestEvaluationContextConcurrentEnvironmentCloseKeepsSingleCleanupToken(t *testing.T) {
	environment := NewEnvironment()
	object := &blockingEnvironmentReleaseObject{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	if err := environment.Declare("blocking", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("Declare blocking object: %v", err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- ctx.closeTrackedEnvironmentAs(environment, cleanupOwnerEnvironment)
	}()
	<-object.entered

	// A retry owner may concurrently observe the same Environment while the
	// first owner is still inside Host Release. It must not create another
	// dependency token or detach the original token prematurely.
	secondResult := make(chan error, 1)
	go func() {
		secondResult <- ctx.closeTrackedEnvironmentAs(environment, cleanupOwnerEnvironmentRetry)
	}()
	if err := <-secondResult; !errors.Is(err, ErrEnvironmentClosing) {
		t.Fatalf("concurrent retry-owner close = %v, want ErrEnvironmentClosing", err)
	}
	if ctx.cleanupDependencies.Pending() != 1 {
		t.Fatalf("pending cleanup tokens during in-flight Release = %d, want exactly 1", ctx.cleanupDependencies.Pending())
	}
	if environment.contextCleanupToken == nil {
		t.Fatal("in-flight Environment lost its context cleanup token")
	}
	if environment.closeComplete.Load() {
		t.Fatal("Environment completed while its first Host Release remained blocked")
	}

	close(object.release)
	if err := <-firstResult; err != nil {
		t.Fatalf("first tracked Environment close: %v", err)
	}
	if got := object.calls.Load(); got != 1 {
		t.Fatalf("Host Release calls = %d, want exactly 1", got)
	}
	if !environment.closeComplete.Load() {
		t.Fatal("Environment did not publish completion")
	}
	if environment.contextCleanupToken != nil || environment.contextCleanupRegistry != nil {
		t.Fatal("completed Environment retained its context cleanup token")
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup tokens after successful close = %d, want 0", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invariant: %v", err)
	}
}


func TestTrackedEnvironmentCleanupTransfersSameTokenToRetryOwnerAfterReleaseFailure(t *testing.T) {
	environment := NewEnvironment()
	state := &parentChildReleaseState{failures: 1}
	if err := environment.Declare("retry-owned", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("Declare retry-owned object: %v", err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	if err := ctx.closeTrackedEnvironmentAs(environment, cleanupOwnerEnvironment); err == nil {
		t.Fatal("first tracked close should preserve the injected Host Release failure")
	}
	token := environment.contextCleanupToken
	if token == nil {
		t.Fatal("failed Environment close lost its context cleanup token")
	}
	if token.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("token owner after failed close = %q, want %q", token.Owner(), cleanupOwnerEnvironmentRetry)
	}
	if ctx.cleanupDependencies.Pending() != 1 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 1 {
		t.Fatalf("registry after failed close: pending=%d retry-owner=%d, want 1/1",
			ctx.cleanupDependencies.Pending(), ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry))
	}
	if environment.closeComplete.Load() || state.attempts != 1 {
		t.Fatalf("failed close state: complete=%v Release attempts=%d, want false/1",
			environment.closeComplete.Load(), state.attempts)
	}

	if err := ctx.closeTrackedEnvironmentAs(environment, cleanupOwnerEnvironmentRetry); err != nil {
		t.Fatalf("retry tracked Environment close: %v", err)
	}
	if state.attempts != 2 || !environment.closeComplete.Load() {
		t.Fatalf("successful retry state: Release attempts=%d complete=%v, want 2/true",
			state.attempts, environment.closeComplete.Load())
	}
	if environment.contextCleanupToken != nil || environment.contextCleanupRegistry != nil {
		t.Fatal("successful retry retained the Environment cleanup token attachment")
	}
	if ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup tokens after retry = %d, want 0", ctx.cleanupDependencies.Pending())
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invariant after retry: %v", err)
	}
}


func TestTrackedChildEnvironmentRetryBlocksManagedParentUntilTokenCompletes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	parent := ctx.rootVariables
	if parent == nil {
		t.Fatal("EvaluationContext root Environment is nil")
	}
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	state := &parentChildReleaseState{failures: 1}
	if err := child.Declare("child-owned", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare child-owned object: %v", err)
	}

	if err := ctx.closeTrackedEnvironmentAs(child, cleanupOwnerEnvironment); err == nil {
		t.Fatal("first tracked child close should retain the injected Release failure")
	}
	childToken := child.contextCleanupToken
	parentToken := parent.contextCleanupToken
	if childToken == nil || parentToken == nil {
		t.Fatalf("tracked hierarchy tokens missing: child=%v parent=%v", childToken != nil, parentToken != nil)
	}
	if childToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("child token owner = %q, want retry owner", childToken.Owner())
	}
	if ctx.cleanupDependencies.Pending() != 2 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 1 {
		t.Fatalf("dependency ledger after child failure: pending=%d retry=%d, want 2/1",
			ctx.cleanupDependencies.Pending(), ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry))
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("dependency ledger after child failure: %v", err)
	}

	if err := ctx.closeTrackedEnvironmentAs(parent, cleanupOwnerEnvironment); err == nil {
		t.Fatal("managed parent closed while its child retry token remained pending")
	}
	if parent.closeComplete.Load() {
		t.Fatal("managed parent completed before child retry succeeded")
	}
	if child.contextCleanupToken != childToken || parent.contextCleanupToken != parentToken {
		t.Fatal("parent attempt changed a child or parent cleanup token")
	}

	if err := ctx.closeTrackedEnvironmentAs(child, cleanupOwnerEnvironmentRetry); err != nil {
		t.Fatalf("retry child cleanup: %v", err)
	}
	if child.contextCleanupToken != nil || childToken.Owner() != "" {
		t.Fatal("successful child retry did not complete its original token")
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("dependency ledger after child retry: %v", err)
	}
	if err := ctx.closeTrackedEnvironmentAs(parent, cleanupOwnerEnvironment); err != nil {
		t.Fatalf("close managed parent after child retry: %v", err)
	}
	if !child.closeComplete.Load() || !parent.closeComplete.Load() {
		t.Fatal("child and managed parent did not both complete")
	}
	if parent.contextCleanupToken != nil || parentToken.Owner() != "" || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("final dependency state: parent token=%q pending=%d, want empty/0",
			parentToken.Owner(), ctx.cleanupDependencies.Pending())
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("final dependency ledger: %v", err)
	}
}
