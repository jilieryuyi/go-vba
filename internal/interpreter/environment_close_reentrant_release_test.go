package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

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
