package interpreter

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)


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
