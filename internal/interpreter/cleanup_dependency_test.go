package interpreter

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestCleanupDependencyTokenRegistrationTransferAndCompletion(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	first, err := registry.Register("module:variables")
	if err != nil {
		t.Fatal(err)
	}
	second, err := registry.Register("procedure:static")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID() == 0 || first.ID() == second.ID() {
		t.Fatalf("token IDs must be unique and non-zero: first=%d second=%d", first.ID(), second.ID())
	}
	if registry.Pending() != 2 || registry.PendingFor("module:variables") != 1 {
		t.Fatalf("unexpected initial counts: total=%d module=%d", registry.Pending(), registry.PendingFor("module:variables"))
	}

	if err := first.Transfer("host:lease"); err != nil {
		t.Fatal(err)
	}
	if first.Owner() != "host:lease" || registry.PendingFor("module:variables") != 0 || registry.PendingFor("host:lease") != 1 {
		t.Fatalf("transfer did not move ownership: owner=%q", first.Owner())
	}
	if !registry.HasPendingBefore("host:lease", "enumerator") {
		t.Fatal("transferred prerequisite should remain visible")
	}
	if !first.Complete() {
		t.Fatal("first completion should discharge the obligation")
	}
	if first.Complete() {
		t.Fatal("repeated completion must be idempotent")
	}
	if err := first.Transfer("another-owner"); !errors.Is(err, ErrCleanupDependencyCompleted) {
		t.Fatalf("transfer after completion error = %v, want ErrCleanupDependencyCompleted", err)
	}
	if first.Owner() != "" || registry.Pending() != 1 {
		t.Fatalf("completed token remains visible: owner=%q pending=%d", first.Owner(), registry.Pending())
	}
	if !second.Complete() || registry.Pending() != 0 {
		t.Fatal("second obligation did not complete")
	}
}

func TestCleanupDependencyOwnerIndexTracksRepeatedAndSameOwnerTransfers(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	first, err := registry.Register("owner:a")
	if err != nil {
		t.Fatal(err)
	}
	second, err := registry.Register("owner:a")
	if err != nil {
		t.Fatal(err)
	}

	if err := first.Transfer("owner:a"); err != nil {
		t.Fatal(err)
	}
	if err := first.Transfer("owner:b"); err != nil {
		t.Fatal(err)
	}
	if err := first.TransferFrom("owner:b", "owner:c"); err != nil {
		t.Fatal(err)
	}
	if got := registry.PendingOwners(); len(got) != 2 || got["owner:a"] != 1 || got["owner:c"] != 1 {
		t.Fatalf("owner index after handoffs = %#v, want a:1 c:1", got)
	}
	if !first.Complete() || !second.Complete() {
		t.Fatal("failed to complete owner-index test tokens")
	}
	if got := registry.PendingOwners(); len(got) != 0 {
		t.Fatalf("owner index retained completed obligations: %#v", got)
	}
}

func TestCleanupDependencyTokenRejectsEmptyOwner(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	if _, err := registry.Register(""); !errors.Is(err, ErrCleanupDependencyOwner) {
		t.Fatalf("Register empty owner error = %v", err)
	}
	token, err := registry.Register("frame")
	if err != nil {
		t.Fatal(err)
	}
	if err := token.Transfer(""); !errors.Is(err, ErrCleanupDependencyOwner) {
		t.Fatalf("Transfer empty owner error = %v", err)
	}
	if token.Owner() != "frame" || registry.Pending() != 1 {
		t.Fatal("rejected transfer must preserve the original owner")
	}
}

func TestCleanupDependencyRegistryIDExhaustionIsSticky(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	registry.nextID = ^uint64(0) - 1

	last, err := registry.Register("last-owner")
	if err != nil {
		t.Fatal(err)
	}
	if last.ID() != ^uint64(0) {
		t.Fatalf("last token ID=%d, want MaxUint64", last.ID())
	}
	if registry.Pending() != 1 || registry.PendingFor("last-owner") != 1 {
		t.Fatal("issuing the final ID must retain its live obligation")
	}

	for attempt := 0; attempt < 2; attempt++ {
		if token, err := registry.Register("must-not-register"); token != nil || !errors.Is(err, ErrCleanupDependencyIDExhausted) {
			t.Fatalf("Register after exhaustion attempt %d = (%v, %v), want sticky exhaustion", attempt+1, token, err)
		}
	}
	if registry.Pending() != 1 || last.Owner() != "last-owner" {
		t.Fatalf("exhaustion changed existing obligations: pending=%d owner=%q", registry.Pending(), last.Owner())
	}
	if !last.Complete() || registry.Pending() != 0 {
		t.Fatal("existing tokens must remain completable after identifier exhaustion")
	}
	if token, err := registry.Register("still-exhausted"); token != nil || !errors.Is(err, ErrCleanupDependencyIDExhausted) {
		t.Fatalf("Register after draining exhausted registry = (%v, %v), want sticky exhaustion", token, err)
	}
	events := registry.Events()
	rejected := 0
	for _, event := range events {
		if event.Action == "registration-rejected" {
			rejected++
			if event.Error != ErrCleanupDependencyIDExhausted.Error() {
				t.Fatalf("registration rejection event=%#v, want exhaustion reason", event)
			}
		}
	}
	if rejected != 3 {
		t.Fatalf("recorded %d rejected registrations, want 3: %#v", rejected, events)
	}
}

func TestCleanupDependencyTokenConcurrentCompletionIsExactlyOnce(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("host:lease")
	if err != nil {
		t.Fatal(err)
	}

	const workers = 32
	var wg sync.WaitGroup
	var mu sync.Mutex
	completed := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if token.Complete() {
				mu.Lock()
				completed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if completed != 1 || registry.Pending() != 0 {
		t.Fatalf("completion winners=%d pending=%d, want 1/0", completed, registry.Pending())
	}
}

func TestCleanupDependencyTokenConcurrentTransferAndCompleteRemainConsistent(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("owner:initial")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = token.Transfer("owner:handoff")
			_ = token.Transfer("owner:retry")
			_ = token.Complete()
		}(i)
	}
	wg.Wait()
	if registry.Pending() != 0 || token.Owner() != "" {
		t.Fatalf("registry did not converge after concurrent handoff: pending=%d owner=%q", registry.Pending(), token.Owner())
	}
	if owners := registry.PendingOwners(); len(owners) != 0 {
		t.Fatalf("owner index retained completed concurrent obligation: %#v", owners)
	}
}

func TestCleanupDependencyOwnerIndexMatchesTokenLedgerUnderMixedOperations(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	tokens := make([]*CleanupDependencyToken, 0, 64)
	owners := []string{"owner:a", "owner:b", "owner:c", "owner:d"}
	state := uint64(0x9e3779b97f4a7c15)
	next := func(limit int) int {
		state ^= state << 7
		state ^= state >> 9
		state ^= state << 8
		return int(state % uint64(limit))
	}

	for step := 0; step < 2500; step++ {
		if len(tokens) == 0 || next(5) == 0 {
			owner := owners[next(len(owners))]
			token, err := registry.Register(owner)
			if err != nil {
				t.Fatalf("step %d: register: %v", step, err)
			}
			tokens = append(tokens, token)
		} else {
			token := tokens[next(len(tokens))]
			if token.Owner() != "" {
				switch next(3) {
				case 0:
					if err := token.Transfer(owners[next(len(owners))]); err != nil {
						t.Fatalf("step %d: transfer: %v", step, err)
					}
				case 1:
					current := token.Owner()
					if err := token.TransferFrom(current, owners[next(len(owners))]); err != nil {
						t.Fatalf("step %d: transfer from %q: %v", step, current, err)
					}
				case 2:
					token.Complete()
				}
			}
		}

		expected := make(map[string]int)
		for _, token := range tokens {
			if owner := token.Owner(); owner != "" {
				expected[owner]++
			}
		}
		actual := registry.PendingOwners()
		if len(actual) != len(expected) {
			t.Fatalf("step %d: owner buckets=%#v, want %#v", step, actual, expected)
		}
		for owner, count := range expected {
			if got := actual[owner]; got != count {
				t.Fatalf("step %d: owner %q count=%d, want %d; snapshot=%#v", step, owner, got, count, actual)
			}
			if got := registry.PendingFor(owner); got != count {
				t.Fatalf("step %d: PendingFor(%q)=%d, want %d", step, owner, got, count)
			}
		}
		if got := registry.Pending(); got != len(expectedTokens(tokens)) {
			t.Fatalf("step %d: Pending()=%d, want %d", step, got, len(expectedTokens(tokens)))
		}
	}
}

func expectedTokens(tokens []*CleanupDependencyToken) map[uint64]struct{} {
	pending := make(map[uint64]struct{})
	for _, token := range tokens {
		if token != nil && token.Owner() != "" {
			pending[token.ID()] = struct{}{}
		}
	}
	return pending
}

func TestEvaluationContextCloseTracksHostLeaseTokenUntilSuccessfulRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	failure := errors.New("injected Host lease release failure")
	attempts := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		attempts++
		if attempts <= 2 {
			return failure
		}
		return nil
	})

	initialTokens := ctx.cleanupDependencies.PendingTokens()
	if len(initialTokens) != 1 || initialTokens[0].Owner != cleanupOwnerHostLease {
		t.Fatalf("registered Host lease token snapshot=%#v, want one Host lease token", initialTokens)
	}
	stableTokenID := initialTokens[0].ID
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("registered Host lease tokens=%d, want 1", got)
	}
	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) || !errors.Is(err, failure) {
		t.Fatalf("first Close error=%v, want Host cleanup pending and injected failure", err)
	}
	afterFailure := ctx.cleanupDependencies.PendingTokens()
	if len(afterFailure) != 1 || afterFailure[0].ID != stableTokenID || afterFailure[0].Owner != cleanupOwnerHostLease {
		t.Fatalf("failed release changed token identity or owner: before=%#v after=%#v", initialTokens, afterFailure)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("failed release must retain its token, pending=%d", got)
	}
	failureEvents := ctx.cleanupDependencies.Events()
	if len(failureEvents) < 2 || failureEvents[1].Action != "cleanup-failed" ||
		failureEvents[1].TokenID != stableTokenID || failureEvents[1].FromOwner != cleanupOwnerHostLease ||
		failureEvents[1].Error != failure.Error() {
		t.Fatalf("failed cleanup event=%#v, want callback failure for token %d", failureEvents, stableTokenID)
	}
	if ctx.closed {
		t.Fatal("context closed while Host lease token remained outstanding")
	}

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) || !errors.Is(err, failure) {
		t.Fatalf("second Close error=%v, want another pending cleanup failure", err)
	}
	secondFailureEvents := ctx.cleanupDependencies.Events()
	if len(secondFailureEvents) != 3 || secondFailureEvents[2].Action != "cleanup-failed" ||
		secondFailureEvents[2].TokenID != stableTokenID {
		t.Fatalf("second cleanup failure event=%#v, want repeated failure for token %d", secondFailureEvents, stableTokenID)
	}
	if ctx.closed || ctx.cleanupDependencies.Pending() != 1 {
		t.Fatalf("context closed or token lost after second failure: closed=%v pending=%d", ctx.closed, ctx.cleanupDependencies.Pending())
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close should complete after Host lease retry: %v", err)
	}
	if attempts != 3 || ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: attempts=%d pending=%d closed=%v, want 3/0/true", attempts, ctx.cleanupDependencies.Pending(), ctx.closed)
	}
	finalEvents := ctx.cleanupDependencies.Events()
	completed := false
	for _, event := range finalEvents {
		if event.Action == "completed" && event.TokenID == stableTokenID && event.FromOwner == cleanupOwnerHostLease {
			completed = true
			break
		}
	}
	if !completed {
		t.Fatalf("successful retry completion event=%#v, want completed token %d", finalEvents, stableTokenID)
	}
}

func TestEvaluationContextTracksEnumeratorAndTransactionCleanupTokens(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.retainPendingEnumeratorCleanup(func() error { return errors.New("enumerator pending") })
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error { return errors.New("transaction pending") }); err != nil {
		t.Fatal(err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnumerator); got != 1 {
		t.Fatalf("enumerator token count=%d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 1 {
		t.Fatalf("transaction token count=%d, want 1", got)
	}
	if !ctx.hasPendingExternalCleanup() {
		t.Fatal("external cleanup scheduler ignored outstanding dependency tokens")
	}
}

func TestCleanupDependencyRegistryPendingOwnersReturnsDetachedSnapshot(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	first, err := registry.Register("context:variant")
	if err != nil {
		t.Fatal(err)
	}
	second, err := registry.Register("context:variant")
	if err != nil {
		t.Fatal(err)
	}
	third, err := registry.Register("context:frame")
	if err != nil {
		t.Fatal(err)
	}

	snapshot := registry.PendingOwners()
	if len(snapshot) != 2 || snapshot["context:variant"] != 2 || snapshot["context:frame"] != 1 {
		t.Fatalf("unexpected owner snapshot: %#v", snapshot)
	}

	// Mutating the diagnostic snapshot must not mutate registry state.
	snapshot["context:variant"] = 99
	delete(snapshot, "context:frame")
	snapshot["caller:invented"] = 1
	if got := registry.PendingFor("context:variant"); got != 2 {
		t.Fatalf("mutated snapshot changed registry count: %d", got)
	}
	if got := registry.PendingFor("context:frame"); got != 1 {
		t.Fatalf("mutated snapshot changed frame count: %d", got)
	}

	if !first.Complete() || !second.Complete() || !third.Complete() {
		t.Fatal("failed to complete registered obligations")
	}
	if got := registry.PendingOwners(); len(got) != 0 {
		t.Fatalf("completed obligations remain in owner snapshot: %#v", got)
	}
	if got := (*CleanupDependencyRegistry)(nil).PendingOwners(); len(got) != 0 {
		t.Fatalf("nil registry should return an empty snapshot, got %#v", got)
	}
}

func TestCleanupDependencyTokenTransferFromRequiresCurrentOwner(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("environment:lvalue-snapshot")
	if err != nil {
		t.Fatal(err)
	}

	if err := token.TransferFrom("stale:environment", "context:retry"); !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
		t.Fatalf("stale TransferFrom error=%v, want ErrCleanupDependencyOwnerMismatch", err)
	}
	if token.Owner() != "environment:lvalue-snapshot" ||
		registry.PendingFor("environment:lvalue-snapshot") != 1 ||
		registry.PendingFor("context:retry") != 0 {
		t.Fatalf("rejected stale handoff changed ownership: owner=%q owners=%#v", token.Owner(), registry.PendingOwners())
	}

	if err := token.TransferFrom("environment:lvalue-snapshot", "context:retry"); err != nil {
		t.Fatalf("valid TransferFrom: %v", err)
	}
	if token.Owner() != "context:retry" ||
		registry.PendingFor("environment:lvalue-snapshot") != 0 ||
		registry.PendingFor("context:retry") != 1 {
		t.Fatalf("valid handoff did not update owner: owner=%q owners=%#v", token.Owner(), registry.PendingOwners())
	}

	if err := token.TransferFrom("environment:lvalue-snapshot", "context:late-retry"); !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
		t.Fatalf("late stale handoff error=%v, want owner mismatch", err)
	}
	if token.Owner() != "context:retry" || registry.Pending() != 1 {
		t.Fatalf("late stale handoff overwrote current owner: owner=%q pending=%d", token.Owner(), registry.Pending())
	}
	if !token.Complete() || registry.Pending() != 0 {
		t.Fatal("token should remain completable after rejected stale handoffs")
	}
}

func TestCleanupDependencyTokenConcurrentTransferFromHasSingleOwnerWinner(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("owner:source")
	if err != nil {
		t.Fatal(err)
	}

	const workers = 32
	var wg sync.WaitGroup
	var mu sync.Mutex
	winners := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			owner := fmt.Sprintf("owner:destination:%d", i)
			if err := token.TransferFrom("owner:source", owner); err == nil {
				mu.Lock()
				winners++
				mu.Unlock()
			} else if !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
				t.Errorf("TransferFrom error=%v, want owner mismatch or success", err)
			}
		}(i)
	}
	wg.Wait()
	if winners != 1 || registry.Pending() != 1 || token.Owner() == "owner:source" {
		t.Fatalf("conditional handoff winners=%d owner=%q pending=%d, want 1/non-source/1", winners, token.Owner(), registry.Pending())
	}
	if !token.Complete() || registry.Pending() != 0 {
		t.Fatal("token did not complete after concurrent conditional handoff")
	}
}


func TestCleanupDependencyRegistryConcurrentRegistrationPreservesUniqueIDsAndOwnerCounts(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	const workers = 256
	tokens := make(chan *CleanupDependencyToken, workers)
	errorsSeen := make(chan error, workers)
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			owner := fmt.Sprintf("owner:%d", i%4)
			token, err := registry.Register(owner)
			if err != nil {
				errorsSeen <- err
				return
			}
			tokens <- token
		}(i)
	}
	wg.Wait()
	close(tokens)
	close(errorsSeen)

	for err := range errorsSeen {
		t.Fatalf("concurrent Register failed: %v", err)
	}

	seenIDs := make(map[uint64]struct{}, workers)
	seenOwners := make(map[string]int, 4)
	registered := make([]*CleanupDependencyToken, 0, workers)
	for token := range tokens {
		if token == nil || token.ID() == 0 {
			t.Fatal("concurrent registration returned a nil token or zero ID")
		}
		if _, duplicate := seenIDs[token.ID()]; duplicate {
			t.Fatalf("concurrent registration reused token ID %d", token.ID())
		}
		seenIDs[token.ID()] = struct{}{}
		owner := token.Owner()
		if owner == "" {
			t.Fatalf("new token %d has no owner", token.ID())
		}
		seenOwners[owner]++
		registered = append(registered, token)
	}

	if len(registered) != workers || registry.Pending() != workers {
		t.Fatalf("registered=%d pending=%d, want %d/%d", len(registered), registry.Pending(), workers, workers)
	}
	for owner, want := range map[string]int{
		"owner:0": workers / 4,
		"owner:1": workers / 4,
		"owner:2": workers / 4,
		"owner:3": workers / 4,
	} {
		if got := registry.PendingFor(owner); got != want || seenOwners[owner] != want {
			t.Fatalf("owner %q registry count=%d observed=%d, want %d", owner, got, seenOwners[owner], want)
		}
	}

	var completionWG sync.WaitGroup
	for _, token := range registered {
		completionWG.Add(1)
		go func(token *CleanupDependencyToken) {
			defer completionWG.Done()
			token.Complete()
		}(token)
	}
	completionWG.Wait()
	if registry.Pending() != 0 || len(registry.PendingOwners()) != 0 {
		t.Fatalf("registry retained obligations after concurrent completion: pending=%d owners=%#v", registry.Pending(), registry.PendingOwners())
	}
}


func TestCleanupDependencyPendingTokensPreservesIdentityAcrossTransfer(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	first, err := registry.Register("environment:module")
	if err != nil {
		t.Fatal(err)
	}
	second, err := registry.Register("context:host-lease")
	if err != nil {
		t.Fatal(err)
	}

	before := registry.PendingTokens()
	if len(before) != 2 || before[0].ID != first.ID() || before[0].Owner != "environment:module" ||
		before[1].ID != second.ID() || before[1].Owner != "context:host-lease" {
		t.Fatalf("initial token snapshot = %#v, want stable ID order and owners", before)
	}

	if err := first.TransferFrom("environment:module", "context:environment-retry"); err != nil {
		t.Fatal(err)
	}
	after := registry.PendingTokens()
	if len(after) != 2 || after[0].ID != first.ID() || after[0].Owner != "context:environment-retry" ||
		after[1].ID != second.ID() || after[1].Owner != "context:host-lease" {
		t.Fatalf("transferred token snapshot = %#v, want same IDs with updated owner", after)
	}

	// A diagnostic snapshot is detached in both directions.
	after[0].ID = 0
	after[0].Owner = "caller:modified"
	after = append(after, CleanupDependencyInfo{ID: 999, Owner: "caller:invented"})
	current := registry.PendingTokens()
	if len(current) != 2 || current[0].ID != first.ID() || current[0].Owner != "context:environment-retry" {
		t.Fatalf("mutating snapshot changed registry ledger: %#v", current)
	}

	if !first.Complete() || !second.Complete() {
		t.Fatal("failed to complete tokens after snapshot assertions")
	}
	if got := registry.PendingTokens(); len(got) != 0 {
		t.Fatalf("completed tokens remain in diagnostic snapshot: %#v", got)
	}
}


func TestEvaluationContextPendingCleanupDetectsEveryRegistryOwner(t *testing.T) {
	owners := []string{
		cleanupOwnerHostLease,
		cleanupOwnerEnumerator,
		cleanupOwnerTransaction,
		cleanupOwnerEnvironment,
		cleanupOwnerEnvironmentRetry,
		cleanupOwnerProcedureFrame,
		cleanupOwnerCloneRollback,
		cleanupOwnerVariant,
		cleanupOwnerLValue,
		cleanupOwnerEnvironmentLValue,
	}
	for _, owner := range owners {
		t.Run(owner, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			token, err := ctx.cleanupDependencies.Register(owner)
			if err != nil {
				t.Fatalf("register %q dependency: %v", owner, err)
			}
			if !ctx.hasPendingCleanupObligations() {
				t.Fatalf("pending token for owner %q was not detected without a queue entry", owner)
			}
			if !token.Complete() {
				t.Fatalf("complete %q token: completion returned false", owner)
			}
			if ctx.hasPendingCleanupObligations() {
				t.Fatalf("completed token for owner %q still reported as pending", owner)
			}
		})
	}
}


func TestEnvironmentCleanupPhaseReportsUntransferredEnvironmentToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerEnvironment)
	if err != nil {
		t.Fatal(err)
	}
	blockers := ctx.cleanupPhaseBlockers(cleanupPhaseEnvironment)
	found := false
	for _, blocker := range blockers {
		if blocker.Owner == cleanupOwnerEnvironment && blocker.Pending == 1 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("environment phase blockers = %#v, want the outstanding Environment token", blockers)
	}
	if !token.Complete() {
		t.Fatal("failed to complete Environment token")
	}
	for _, blocker := range ctx.cleanupPhaseBlockers(cleanupPhaseEnvironment) {
		if blocker.Owner == cleanupOwnerEnvironment {
			t.Fatalf("completed Environment token still blocks teardown: %#v", blocker)
		}
	}
}


func TestCleanupPhaseBlockersCoverEveryPrerequisiteOwner(t *testing.T) {
	tests := []struct {
		name  string
		phase cleanupPhase
		owner string
	}{
		{"class termination host lease", cleanupPhaseClassTermination, cleanupOwnerHostLease},
		{"clone rollback enumerator", cleanupPhaseCloneRollback, cleanupOwnerEnumerator},
		{"variant transaction", cleanupPhaseVariant, cleanupOwnerTransaction},
		{"variant clone rollback", cleanupPhaseVariant, cleanupOwnerCloneRollback},
		{"procedure frame variant", cleanupPhaseProcedureFrame, cleanupOwnerVariant},
		{"persistent lvalue procedure frame", cleanupPhasePersistentLValue, cleanupOwnerProcedureFrame},
		{"environment persistent lvalue", cleanupPhaseEnvironment, cleanupOwnerLValue},
		{"environment owner", cleanupPhaseEnvironment, cleanupOwnerEnvironment},
		{"environment retry owner", cleanupPhaseEnvironment, cleanupOwnerEnvironmentRetry},
		{"environment lvalue owner", cleanupPhaseEnvironment, cleanupOwnerEnvironmentLValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			token, err := ctx.cleanupDependencies.Register(tt.owner)
			if err != nil {
				t.Fatal(err)
			}
			blockers := ctx.cleanupPhaseBlockers(tt.phase)
			found := false
			for _, blocker := range blockers {
				if blocker.Owner == tt.owner && blocker.Pending == 1 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("phase %d blockers = %#v, want %q=1", tt.phase, blockers, tt.owner)
			}
			if !token.Complete() {
				t.Fatal("failed to complete prerequisite token")
			}
			for _, blocker := range ctx.cleanupPhaseBlockers(tt.phase) {
				if blocker.Owner == tt.owner {
					t.Fatalf("completed owner %q still blocks phase %d: %#v", tt.owner, tt.phase, blocker)
				}
			}
		})
	}
}

func TestCleanupPhaseBlockersSeparateTrackedTokensFromLegacyQueueRemainder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	for i := 0; i < 2; i++ {
		if _, err := ctx.cleanupDependencies.Register(cleanupOwnerVariant); err != nil {
			t.Fatal(err)
		}
	}
	// One queued entry is already represented by the two-token ledger count;
	// the third entry is a legacy queue-only obligation.
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
		trackedVariantCleanup{}, trackedVariantCleanup{}, trackedVariantCleanup{})

	blockers := ctx.cleanupPhaseBlockers(cleanupPhaseProcedureFrame)
	counts := make(map[string]int, len(blockers))
	for _, blocker := range blockers {
		counts[blocker.Owner] += blocker.Pending
	}
	if counts[cleanupOwnerVariant] != 2 || counts["queue:variant"] != 1 {
		t.Fatalf("variant phase blockers = %#v, want tracked=2 and queue-only remainder=1", blockers)
	}
}

func TestCleanupPhaseStatusesReturnDetachedOrderedSnapshots(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerEnvironment)
	if err != nil {
		t.Fatal(err)
	}
	first := ctx.cleanupPhaseStatuses()
	if len(first) != 6 {
		t.Fatalf("phase status count=%d, want 6", len(first))
	}
	for i, status := range first {
		if int(status.Phase) != i {
			t.Fatalf("status[%d].Phase=%d, want %d", i, status.Phase, i)
		}
	}
	if !first[len(first)-1].Blocked || len(first[len(first)-1].Blockers) == 0 {
		t.Fatal("Environment phase should expose its pending token")
	}
	first[len(first)-1].Blockers[0].Owner = "caller:mutated"
	first[len(first)-1].Blockers = append(first[len(first)-1].Blockers, cleanupPhaseBlocker{Owner: "caller:invented", Pending: 99})

	second := ctx.cleanupPhaseStatuses()
	last := second[len(second)-1]
	if len(last.Blockers) != 1 || last.Blockers[0].Owner != cleanupOwnerEnvironment || last.Blockers[0].Pending != 1 {
		t.Fatalf("caller mutation leaked into subsequent phase snapshot: %#v", last)
	}
	if !token.Complete() {
		t.Fatal("failed to complete Environment token")
	}
	if statuses := ctx.cleanupPhaseStatuses(); statuses[len(statuses)-1].Blocked {
		t.Fatal("Environment phase remained blocked after token completion")
	}
}


func TestEvaluationContextReportsCleanupTokenRegistrationDegradation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	ctx.cleanupDependencies.markExhaustedForTest()

	ctx.retainPendingHostLeaseCleanup(func() error { return nil })
	ctx.retainPendingEnumeratorCleanup(func() error { return nil })
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	variant := ctx.trackVariantCleanup(runtime.Empty())
	lvalue := ctx.trackLValueCleanup(runtime.Empty())
	// A zero-value handle reports complete and is legitimately dropped by
	// retainPendingCloneCleanup, so the degraded-registration contract needs a
	// handle that really still owns an unreleased reference.
	cloneLease := &completedVariableCloneLease{}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&partialVariableCloneOwner{lease: cloneLease}))
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	ctx.retainPendingCloneCleanup(pending)

	if variant.token != nil || lvalue.token != nil {
		t.Fatal("degraded registration unexpectedly returned a dependency token")
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 || ctx.pendingHostLeaseCleanup[0].token != nil ||
		len(ctx.pendingEnumeratorCleanup) != 1 || ctx.pendingEnumeratorCleanup[0].token != nil ||
		len(ctx.pendingTransactionCleanup) != 1 || ctx.pendingTransactionCleanup[0].token != nil ||
		len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].token != nil {
		t.Fatalf("token registration failure must preserve queue-backed cleanup ownership: host=%d enu=%d tx=%d clone=%d", len(ctx.pendingHostLeaseCleanup), len(ctx.pendingEnumeratorCleanup), len(ctx.pendingTransactionCleanup), len(ctx.pendingCloneCleanup))
	}
	if len(ctx.CleanupRegistrationErrors()) != 6 {
		t.Fatalf("registration error count=%d, want 6", len(ctx.CleanupRegistrationErrors()))
	}
	for i, err := range ctx.CleanupRegistrationErrors() {
		if !errors.Is(err, ErrCleanupDependencyIDExhausted) {
			t.Fatalf("registration error[%d]=%v, want ErrCleanupDependencyIDExhausted", i, err)
		}
	}

	snapshot := ctx.CleanupRegistrationErrors()
	snapshot[0] = errors.New("caller mutation")
	if !errors.Is(ctx.CleanupRegistrationErrors()[0], ErrCleanupDependencyIDExhausted) {
		t.Fatal("mutating diagnostic snapshot changed context history")
	}
}

func TestEnvironmentCleanupTokenRegistrationFailureIsDiagnosed(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	ctx.cleanupDependencies.markExhaustedForTest()
	env := NewEnvironment()

	_, err := ctx.ensureEnvironmentCleanupToken(env, cleanupOwnerEnvironment)
	if !errors.Is(err, ErrCleanupDependencyIDExhausted) {
		t.Fatalf("ensureEnvironmentCleanupToken error=%v, want exhausted registry", err)
	}
	if got := ctx.CleanupRegistrationErrors(); len(got) != 1 || !errors.Is(got[0], ErrCleanupDependencyIDExhausted) {
		t.Fatalf("registration diagnostics=%v, want one exhaustion error", got)
	}
	if env.contextCleanupToken != nil || env.contextCleanupRegistry != nil {
		t.Fatal("failed token registration must not publish partial Environment ownership metadata")
	}
}


func TestEvaluationContextCloseRetriesQueueOwnedCleanupWithoutTokens(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	ctx.cleanupDependencies.markExhaustedForTest()
	failure := errors.New("first Host lease release attempt failed")
	hostAttempts, enumeratorAttempts, transactionAttempts := 0, 0, 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		hostAttempts++
		if hostAttempts == 1 { return failure }
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error { enumeratorAttempts++; return nil })
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error { transactionAttempts++; return nil }); err != nil { t.Fatal(err) }
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, ctx.trackVariantCleanup(runtime.Empty()))
	ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, ctx.trackLValueCleanup(runtime.Empty()))

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrHostCleanupPending) || !errors.Is(firstErr, failure) {
		t.Fatalf("first Close error=%v, want Host cleanup pending and injected failure", firstErr)
	}
	if ctx.closed { t.Fatal("context closed while tokenless Host lease cleanup remained queued") }
	if len(ctx.pendingHostLeaseCleanup) != 1 || len(ctx.pendingEnumeratorCleanup) != 0 || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("unexpected retained queues after first Close: host=%d enumerator=%d transaction=%d", len(ctx.pendingHostLeaseCleanup), len(ctx.pendingEnumeratorCleanup), len(ctx.pendingTransactionCleanup))
	}
	if hostAttempts != 1 || enumeratorAttempts != 1 || transactionAttempts != 1 {
		t.Fatalf("first-pass attempts host=%d enumerator=%d transaction=%d", hostAttempts, enumeratorAttempts, transactionAttempts)
	}
	if got := ctx.cleanupPhaseBlockers(cleanupPhaseClassTermination); len(got) != 1 || got[0].Owner != "queue:host-lease" {
		t.Fatalf("tokenless retry blocker=%#v, want queue:host-lease", got)
	}

	if err := ctx.Close(); err != nil { t.Fatalf("second Close should finish tokenless retries: %v", err) }
	if !ctx.closed || hostAttempts != 2 || enumeratorAttempts != 1 || transactionAttempts != 1 {
		t.Fatalf("final state closed=%v attempts host=%d enumerator=%d transaction=%d", ctx.closed, hostAttempts, enumeratorAttempts, transactionAttempts)
	}
	if len(ctx.pendingVariantCleanup) != 0 || len(ctx.pendingLValueCleanup) != 0 || len(ctx.CleanupRegistrationErrors()) != 5 {
		t.Fatalf("final queues or diagnostics unexpected: variant=%d lvalue=%d registrationErrors=%d", len(ctx.pendingVariantCleanup), len(ctx.pendingLValueCleanup), len(ctx.CleanupRegistrationErrors()))
	}
}

func TestEvaluationContextCloseDefersFreshTokenlessCleanupToNextPass(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	ctx.cleanupDependencies.markExhaustedForTest()
	firstAttempts, transferredAttempts := 0, 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		firstAttempts++
		ctx.retainPendingHostLeaseCleanup(func() error { transferredAttempts++; return nil })
		return nil
	})

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error=%v, want pending cleanup transferred during teardown", err)
	}
	if ctx.closed || firstAttempts != 1 || transferredAttempts != 0 || len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("first pass state closed=%v first=%d transferred=%d queue=%d", ctx.closed, firstAttempts, transferredAttempts, len(ctx.pendingHostLeaseCleanup))
	}
	if err := ctx.Close(); err != nil { t.Fatalf("second Close after handoff: %v", err) }
	if !ctx.closed || firstAttempts != 1 || transferredAttempts != 1 || len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("final state closed=%v first=%d transferred=%d queue=%d", ctx.closed, firstAttempts, transferredAttempts, len(ctx.pendingHostLeaseCleanup))
	}
}


func TestEvaluationContextCloseConvergesAcrossMultipleTokenlessFailureRounds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	ctx.cleanupDependencies.markExhaustedForTest()
	hostAttempts, enumeratorAttempts, transactionAttempts := 0, 0, 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		hostAttempts++
		if hostAttempts < 3 { return fmt.Errorf("Host lease release attempt %d failed", hostAttempts) }
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		enumeratorAttempts++
		if enumeratorAttempts == 1 { return errors.New("enumerator release attempt 1 failed") }
		return nil
	})
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error { transactionAttempts++; return nil }); err != nil { t.Fatal(err) }

	for pass := 1; pass <= 2; pass++ {
		err := ctx.Close()
		if !errors.Is(err, ErrHostCleanupPending) {
			t.Fatalf("Close pass %d error=%v, want retryable Host cleanup", pass, err)
		}
		if ctx.closed { t.Fatalf("context closed after failed pass %d", pass) }
		blockers := ctx.cleanupPhaseBlockers(cleanupPhaseClassTermination)
		if len(blockers) == 0 { t.Fatalf("pass %d lost external cleanup blockers", pass) }
		if hostAttempts != pass { t.Fatalf("pass %d Host attempts=%d", pass, hostAttempts) }
		wantEnumeratorAttempts := pass
		if enumeratorAttempts != wantEnumeratorAttempts { t.Fatalf("pass %d Enumerator attempts=%d, want %d", pass, enumeratorAttempts, wantEnumeratorAttempts) }
	}
	if err := ctx.Close(); err != nil { t.Fatalf("third Close should converge: %v", err) }
	if !ctx.closed || hostAttempts != 3 || enumeratorAttempts != 2 || transactionAttempts != 1 {
		t.Fatalf("final state closed=%v attempts host=%d enumerator=%d transaction=%d", ctx.closed, hostAttempts, enumeratorAttempts, transactionAttempts)
	}
	if len(ctx.CleanupRegistrationErrors()) != 3 {
		t.Fatalf("registration diagnostic count=%d, want 3", len(ctx.CleanupRegistrationErrors()))
	}
}


func TestEvaluationContextClosePreservesMixedTrackedAndTokenlessQueueOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	trackedAttempts, tokenlessAttempts := 0, 0
	trackedFailure := errors.New("tracked Host lease release failed")
	tracked := ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
		trackedAttempts++
		if trackedAttempts == 1 { return trackedFailure }
		return nil
	})
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, tracked)
	ctx.cleanupDependencies.markExhaustedForTest()
	ctx.retainPendingHostLeaseCleanup(func() error { tokenlessAttempts++; return nil })
	if len(ctx.pendingHostLeaseCleanup) != 2 || ctx.pendingHostLeaseCleanup[0].token == nil || ctx.pendingHostLeaseCleanup[1].token != nil {
		t.Fatal("fixture must contain one tracked and one tokenless Host lease obligation")
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, trackedFailure) || !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Close error=%v, want tracked release failure and pending sentinel", firstErr)
	}
	if trackedAttempts != 1 || tokenlessAttempts != 1 {
		t.Fatalf("first pass attempts tracked=%d tokenless=%d", trackedAttempts, tokenlessAttempts)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("tracked Host lease tokens=%d, want 1 retained token", got)
	}
	blockers := ctx.cleanupPhaseBlockers(cleanupPhaseClassTermination)
	if len(blockers) != 1 || blockers[0].Owner != cleanupOwnerHostLease || blockers[0].Pending != 1 {
		t.Fatalf("mixed queue blockers=%#v, want one tracked Host lease blocker", blockers)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("second Close: %v", err) }
	if !ctx.closed || trackedAttempts != 2 || tokenlessAttempts != 1 {
		t.Fatalf("final state closed=%v tracked=%d tokenless=%d", ctx.closed, trackedAttempts, tokenlessAttempts)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 0 {
		t.Fatalf("Host lease tokens after Close=%d, want 0", got)
	}
}

func TestEvaluationContextCloseDoesNotRepeatSuccessfulMixedQueueEntries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	first, second := 0, 0
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup,
		ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error { first++; return nil }))
	ctx.cleanupDependencies.markExhaustedForTest()
	ctx.retainPendingHostLeaseCleanup(func() error { second++; return errors.New("persistent tokenless failure") })

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) { t.Fatalf("first Close error=%v", err) }
	if first != 1 || second != 1 { t.Fatalf("first pass first=%d second=%d", first, second) }
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 0 {
		t.Fatalf("completed token count=%d, want 0", got)
	}
	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) { t.Fatalf("second Close error=%v", err) }
	if first != 1 || second != 2 { t.Fatalf("successful callback repeated: first=%d second=%d", first, second) }
}


func TestEvaluationContextCloseRetriesTrackedExternalQueuesAsOneDependencyMatrix(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	attempts := map[string]int{"host": 0, "enumerator": 0, "transaction": 0}
	makeCleanup := func(key string) func() error {
		return func() error {
			attempts[key]++
			if attempts[key] == 1 { return fmt.Errorf("%s first attempt failed", key) }
			return nil
		}
	}
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, makeCleanup("host")))
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, makeCleanup("enumerator")))
	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, makeCleanup("transaction")))
	ctx.cleanupDependencies.markExhaustedForTest()

	firstErr := ctx.Close()
	for _, key := range []string{"host", "enumerator", "transaction"} {
		if attempts[key] != 1 { t.Fatalf("first pass %s attempts=%d, want 1", key, attempts[key]) }
	}
	if !errors.Is(firstErr, ErrHostCleanupPending) { t.Fatalf("first Close error=%v, want pending sentinel", firstErr) }
	for _, owner := range []string{cleanupOwnerHostLease, cleanupOwnerEnumerator, cleanupOwnerTransaction} {
		if got := ctx.cleanupDependencies.PendingFor(owner); got != 1 { t.Fatalf("owner %q pending=%d, want 1", owner, got) }
	}
	if !ctx.cleanupPhaseBlocked(cleanupPhaseClassTermination) { t.Fatal("class termination advanced while external prerequisites remained") }

	if err := ctx.Close(); err != nil { t.Fatalf("second Close: %v", err) }
	if !ctx.closed { t.Fatal("context did not close after all external prerequisites succeeded") }
	for _, key := range []string{"host", "enumerator", "transaction"} {
		if attempts[key] != 2 { t.Fatalf("final %s attempts=%d, want 2", key, attempts[key]) }
	}
	if ctx.cleanupDependencies.Pending() != 0 { t.Fatalf("pending dependency tokens=%d, want 0", ctx.cleanupDependencies.Pending()) }
}


func TestEvaluationContextCleanupDiagnosticsSeparatesHistoryFromLiveOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	tracked := ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error { return errors.New("pending release") })
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, tracked)
	ctx.cleanupDependencies.markExhaustedForTest()
	ctx.retainPendingHostLeaseCleanup(func() error { return errors.New("tokenless pending release") })

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.RegistrationErrors) != 1 || !errors.Is(diagnostics.RegistrationErrors[0], ErrCleanupDependencyIDExhausted) {
		t.Fatalf("registration history=%v, want one exhaustion diagnostic", diagnostics.RegistrationErrors)
	}
	if len(diagnostics.PendingDependencies) != 1 || diagnostics.PendingDependencies[0].Owner != cleanupOwnerHostLease {
		t.Fatalf("live dependency snapshot=%#v, want one tracked Host Lease", diagnostics.PendingDependencies)
	}
	if diagnostics.QueueEntries["host-lease"] != 2 || len(diagnostics.QueueEntries) != 1 {
		t.Fatalf("queue snapshot=%v, want two Host Lease entries only", diagnostics.QueueEntries)
	}
	// Token-backed queue entries appear in both views. The API documents this
	// overlap rather than presenting a misleading additive outstanding count.
	delete(diagnostics.QueueEntries, "host-lease")
	diagnostics.PendingDependencies[0].Owner = "caller mutation"
	diagnostics.RegistrationErrors[0] = errors.New("caller mutation")
	next := ctx.CleanupDiagnostics()
	if next.QueueEntries["host-lease"] != 2 || next.PendingDependencies[0].Owner != cleanupOwnerHostLease ||
		!errors.Is(next.RegistrationErrors[0], ErrCleanupDependencyIDExhausted) {
		t.Fatalf("diagnostic snapshot mutation leaked into context: %#v", next)
	}
}


func TestEvaluationContextCleanupDiagnosticsReportsBlockedTeardownPhases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	attempts := 0
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup,
		ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
			attempts++
			return errors.New("Host lease remains locked")
		}))
	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) { t.Fatalf("Close error=%v, want pending sentinel", err) }
	if attempts != 1 { t.Fatalf("cleanup attempts=%d, want 1", attempts) }

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.Phases) != 6 { t.Fatalf("phase diagnostics=%d, want 6", len(diagnostics.Phases)) }
	first := diagnostics.Phases[0]
	if first.Phase != "class-termination" || !first.Blocked || len(first.Blockers) != 1 {
		t.Fatalf("class termination diagnostic=%#v", first)
	}
	if first.Blockers[0].Owner != cleanupOwnerHostLease || first.Blockers[0].Pending != 1 {
		t.Fatalf("class termination blockers=%#v", first.Blockers)
	}
	for _, phase := range diagnostics.Phases[1:] {
		if !phase.Blocked { t.Fatalf("phase %q should inherit the Host lease prerequisite", phase.Phase) }
	}
	first.Blockers[0].Owner = "mutated"
	if got := ctx.CleanupDiagnostics().Phases[0].Blockers[0].Owner; got != cleanupOwnerHostLease {
		t.Fatalf("phase snapshot mutation leaked into context: %q", got)
	}
}


func TestEvaluationContextRejectsStaticResetWhileCloseIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.closeActive.Store(true)
	if err := ctx.ResetAllModuleStaticLocals(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("ResetAllModuleStaticLocals error=%v, want close-reentrant sentinel", err)
	}
	if ctx.moduleStaticResetActive { t.Fatal("rejected reset left moduleStaticResetActive set") }
}

func TestEvaluationContextRejectsCloseWhileModuleStaticResetIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.moduleStaticResetActive = true
	if err := ctx.Close(); !errors.Is(err, ErrModuleStaticResetInProgress) {
		t.Fatalf("Close error=%v, want module-static-reset-in-progress sentinel", err)
	}
	if ctx.closed { t.Fatal("rejected Close marked context closed") }
}


func TestCleanupDependencyRegistryValidateTracksTransfersAndCompletion(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	first, err := registry.Register("owner:a")
	if err != nil {
		t.Fatal(err)
	}
	second, err := registry.Register("owner:b")
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("Validate after registration: %v", err)
	}
	if err := first.TransferFrom("owner:a", "owner:b"); err != nil {
		t.Fatalf("transfer first token: %v", err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("Validate after transfer: %v", err)
	}
	if !second.Complete() || !first.Complete() {
		t.Fatal("failed to complete registered tokens")
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("Validate after completion: %v", err)
	}
	if err := (*CleanupDependencyRegistry)(nil).Validate(); err != nil {
		t.Fatalf("Validate on nil registry: %v", err)
	}
}

func TestCleanupDependencyRegistryValidateDetectsOwnerIndexDrift(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	if _, err := registry.Register("owner:actual"); err != nil {
		t.Fatal(err)
	}
	registry.mu.Lock()
	delete(registry.pendingByOwner, "owner:actual")
	registry.pendingByOwner["owner:stale"] = 1
	registry.mu.Unlock()

	if err := registry.Validate(); !errors.Is(err, ErrCleanupDependencyInvariant) {
		t.Fatalf("Validate error = %v, want ErrCleanupDependencyInvariant", err)
	}
}


func TestEvaluationContextCleanupDiagnosticsExposesDependencyRegistryInvariantFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	registry := NewCleanupDependencyRegistry()
	if _, err := registry.Register("owner:valid"); err != nil {
		t.Fatal(err)
	}
	registry.mu.Lock()
	delete(registry.pendingByOwner, "owner:valid")
	registry.pendingByOwner["owner:stale"] = 1
	registry.mu.Unlock()
	ctx.cleanupDependencies = registry

	diagnostics := ctx.CleanupDiagnostics()
	if !errors.Is(diagnostics.DependencyInvariantError, ErrCleanupDependencyInvariant) {
		t.Fatalf("DependencyInvariantError = %v, want ErrCleanupDependencyInvariant", diagnostics.DependencyInvariantError)
	}
	if len(diagnostics.PendingDependencies) != 1 || diagnostics.PendingDependencies[0].Owner != "owner:valid" {
		t.Fatalf("pending dependency snapshot = %#v, want intact token ledger", diagnostics.PendingDependencies)
	}
}


func TestCleanupDependencyRegistryValidateRequiresConsistentExhaustionWatermark(t *testing.T) {
	tests := []struct {
		name      string
		nextID    uint64
		exhausted bool
	}{
		{name: "flag set before maximum ID", nextID: 1, exhausted: true},
		{name: "maximum ID without sticky flag", nextID: ^uint64(0), exhausted: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry := NewCleanupDependencyRegistry()
			registry.mu.Lock()
			registry.nextID = tt.nextID
			registry.exhausted = tt.exhausted
			registry.mu.Unlock()
			if err := registry.Validate(); !errors.Is(err, ErrCleanupDependencyInvariant) {
				t.Fatalf("Validate error = %v, want ErrCleanupDependencyInvariant", err)
			}
		})
	}
}


func TestCleanupDependencyRegistrySnapshotIsConsistentDuringConcurrentTransfers(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	const tokenCount = 32
	tokens := make([]*CleanupDependencyToken, 0, tokenCount)
	for i := 0; i < tokenCount; i++ {
		token, err := registry.Register("owner:a")
		if err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, token)
	}

	var wg sync.WaitGroup
	for _, token := range tokens {
		token := token
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				from, to := "owner:a", "owner:b"
				if i%2 != 0 {
					from, to = to, from
				}
				if err := token.TransferFrom(from, to); err != nil {
					t.Errorf("transfer token %d: %v", token.ID(), err)
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			snapshot, err := registry.Snapshot()
			if err != nil {
				t.Errorf("Snapshot during transfers: %v", err)
				return
			}
			if len(snapshot) != tokenCount {
				t.Errorf("snapshot contains %d tokens, want %d", len(snapshot), tokenCount)
				return
			}
			for j := 1; j < len(snapshot); j++ {
				if snapshot[j-1].ID >= snapshot[j].ID {
					t.Errorf("snapshot IDs are not strictly ordered: %#v", snapshot)
					return
				}
			}
		}
	}()
	wg.Wait()

	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invalid after concurrent transfers: %v", err)
	}
	for _, token := range tokens {
		if !token.Complete() {
			t.Fatalf("failed to complete token %d", token.ID())
		}
	}
	if snapshot, err := registry.Snapshot(); err != nil || len(snapshot) != 0 {
		t.Fatalf("final snapshot=%#v, error=%v; want empty valid snapshot", snapshot, err)
	}
}

func TestCleanupDependencyRegistrySnapshotReturnsDataWithInvariantError(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	if _, err := registry.Register("owner:live"); err != nil {
		t.Fatal(err)
	}
	registry.mu.Lock()
	delete(registry.pendingByOwner, "owner:live")
	registry.mu.Unlock()

	snapshot, err := registry.Snapshot()
	if !errors.Is(err, ErrCleanupDependencyInvariant) {
		t.Fatalf("Snapshot error=%v, want ErrCleanupDependencyInvariant", err)
	}
	if len(snapshot) != 1 || snapshot[0].Owner != "owner:live" {
		t.Fatalf("Snapshot=%#v, want best-effort live token snapshot", snapshot)
	}
}


func TestEvaluationContextCleanupDiagnosticsReportsQueueTokenMismatches(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil },
	})
	if ctx.cleanupDependencies == nil {
		ctx.cleanupDependencies = NewCleanupDependencyRegistry()
	}
	if _, err := ctx.cleanupDependencies.Register(cleanupOwnerEnumerator); err != nil {
		t.Fatal(err)
	}

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueMismatches) != 2 {
		t.Fatalf("QueueMismatches = %#v, want missing host-lease token and orphan enumerator token", diagnostics.QueueMismatches)
	}
	if diagnostics.QueueUntrackedEntries["host-lease"] != 1 {
		t.Fatalf("QueueUntrackedEntries = %#v, want one untracked Host lease", diagnostics.QueueUntrackedEntries)
	}
	if len(diagnostics.QueueTokenIDs["host-lease"]) != 0 {
		t.Fatalf("QueueTokenIDs[host-lease] = %#v, want no token IDs", diagnostics.QueueTokenIDs["host-lease"])
	}
	want := []CleanupQueueMismatch{
		{Queue: "host-lease", Owner: cleanupOwnerHostLease, QueueEntries: 1, DependencyTokens: 0},
		{Queue: "enumerator", Owner: cleanupOwnerEnumerator, QueueEntries: 0, DependencyTokens: 1},
	}
	for i := range want {
		if diagnostics.QueueMismatches[i] != want[i] {
			t.Fatalf("QueueMismatches[%d] = %#v, want %#v", i, diagnostics.QueueMismatches[i], want[i])
		}
	}

	// Diagnostics are detached; callers cannot mutate a later snapshot.
	diagnostics.QueueMismatches[0].QueueEntries = 99
	next := ctx.CleanupDiagnostics()
	if next.QueueMismatches[0].QueueEntries != 1 {
		t.Fatalf("mutating prior mismatch snapshot affected context: %#v", next.QueueMismatches)
	}
}


func TestEvaluationContextCleanupDiagnosticsIdentifiesTrackedQueueTokens(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.retainPendingHostLeaseCleanup(func() error { return nil })
	if got := ctx.CleanupDiagnostics(); len(got.QueueTokenIDs["host-lease"]) != 1 {
		t.Fatalf("QueueTokenIDs = %#v, want one Host lease token", got.QueueTokenIDs)
	} else if got.QueueTokenIDs["host-lease"][0] != got.PendingDependencies[0].ID {
		t.Fatalf("queue token ID %d does not match pending dependency %#v",
			got.QueueTokenIDs["host-lease"][0], got.PendingDependencies)
	}

	// Queue token ID slices are detached just like the outer diagnostic maps.
	first := ctx.CleanupDiagnostics()
	first.QueueTokenIDs["host-lease"][0] = 0
	second := ctx.CleanupDiagnostics()
	if second.QueueTokenIDs["host-lease"][0] == 0 {
		t.Fatal("mutating a returned token ID slice affected later diagnostics")
	}
}


func TestCleanupDependencyRegistryRecordsLifecycleEvents(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("owner:initial")
	if err != nil { t.Fatal(err) }
	if err := token.TransferFrom("owner:stale", "owner:wrong"); !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
		t.Fatalf("stale transfer error=%v, want owner mismatch", err)
	}
	if err := token.Transfer("owner:host"); err != nil { t.Fatal(err) }
	if !token.Complete() { t.Fatal("token completion failed") }
	if token.Complete() { t.Fatal("duplicate completion unexpectedly succeeded") }

	events := registry.Events()
	wantActions := []string{"registered", "transfer-rejected", "transferred", "completed", "completion-rejected"}
	if len(events) != len(wantActions) {
		t.Fatalf("events=%#v, want %d lifecycle events", events, len(wantActions))
	}
	for i, action := range wantActions {
		if events[i].Sequence != uint64(i+1) || events[i].TokenID != token.ID() || events[i].Action != action {
			t.Fatalf("events[%d]=%#v, want sequence=%d token=%d action=%q", i, events[i], i+1, token.ID(), action)
		}
	}
	if events[0].ToOwner != "owner:initial" || events[2].FromOwner != "owner:initial" || events[2].ToOwner != "owner:host" || events[3].FromOwner != "owner:host" {
		t.Fatalf("owner transition history incomplete: %#v", events)
	}
	if !strings.Contains(events[1].Error, ErrCleanupDependencyOwnerMismatch.Error()) {
		t.Fatalf("rejected transfer event error=%q, want owner mismatch", events[1].Error)
	}

	events[0].Action = "corrupted"
	if registry.Events()[0].Action != "registered" {
		t.Fatal("mutating returned event snapshot changed registry history")
	}
}

func TestCleanupDependencyRegistryBoundsLifecycleEventHistory(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	for i := 0; i < cleanupDependencyEventLimit+20; i++ {
		token, err := registry.Register("owner:bounded")
		if err != nil { t.Fatal(err) }
		if !token.Complete() { t.Fatalf("complete token %d", i) }
	}
	events := registry.Events()
	if len(events) != cleanupDependencyEventLimit {
		t.Fatalf("retained %d events, want bounded limit %d", len(events), cleanupDependencyEventLimit)
	}
	wantFirst := uint64((cleanupDependencyEventLimit+20)*2 - cleanupDependencyEventLimit + 1)
	wantLast := uint64((cleanupDependencyEventLimit + 20) * 2)
	if events[0].Sequence != wantFirst || events[len(events)-1].Sequence != wantLast {
		t.Fatalf("unexpected retained event sequence window: first=%d last=%d, want %d..%d", events[0].Sequence, events[len(events)-1].Sequence, wantFirst, wantLast)
	}
}

func TestEvaluationContextCleanupDiagnosticsIncludesLifecycleEvents(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.retainPendingHostLeaseCleanup(func() error { return nil })
	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.DependencyEvents) != 1 || diagnostics.DependencyEvents[0].Action != "registered" {
		t.Fatalf("DependencyEvents=%#v, want registration event", diagnostics.DependencyEvents)
	}
	diagnostics.DependencyEvents[0].Action = "changed"
	if next := ctx.CleanupDiagnostics(); next.DependencyEvents[0].Action != "registered" {
		t.Fatal("mutating diagnostics event snapshot affected registry history")
	}
}


func TestCleanupDependencySnapshotWithEventsIsAtomicDuringTransfers(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("owner:a")
	if err != nil { t.Fatal(err) }

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			next := "owner:a"
			if i%2 == 0 { next = "owner:b" }
			if err := token.Transfer(next); err != nil {
				t.Errorf("transfer %d: %v", i, err)
				return
			}
		}
	}()
	for i := 0; i < 500; i++ {
		tokens, events, snapshotErr := registry.SnapshotWithEvents()
		if snapshotErr != nil { t.Fatal(snapshotErr) }
		if len(tokens) != 1 || len(events) == 0 {
			t.Fatalf("snapshot tokens=%#v events=%#v", tokens, events)
		}
		if got := events[len(events)-1].ToOwner; got != tokens[0].Owner {
			t.Fatalf("snapshot mixed registry moments: latest event owner=%q token owner=%q", got, tokens[0].Owner)
		}
	}
	wg.Wait()
}


type panicFormattingCleanupError struct{}

func (panicFormattingCleanupError) Error() string {
	panic("injected Error formatter panic")
}

func TestCleanupDependencyRecordFailureContainsPanickingErrorFormatter(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("host:cleanup")
	if err != nil {
		t.Fatal(err)
	}

	// RecordFailure is diagnostic bookkeeping and must not let a hostile or
	// defective Host error formatter interrupt retention of the token.
	token.RecordFailure(panicFormattingCleanupError{})

	if registry.Pending() != 1 || token.Owner() != "host:cleanup" {
		t.Fatalf("panicking error formatter changed obligation: pending=%d owner=%q",
			registry.Pending(), token.Owner())
	}
	events := registry.Events()
	if len(events) != 2 {
		t.Fatalf("event count=%d, want registration plus failure: %#v", len(events), events)
	}
	failure := events[1]
	if failure.Action != "cleanup-failed" || failure.TokenID != token.ID() ||
		failure.FromOwner != "host:cleanup" || failure.Error != "cleanup error formatter panicked" {
		t.Fatalf("failure event=%#v, want stable fallback diagnostic for token %d", failure, token.ID())
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after formatter panic: %v", err)
	}
	if !token.Complete() || registry.Pending() != 0 {
		t.Fatal("token should remain completable after diagnostic formatter panic")
	}
}


func TestCleanupDependencyTransferFromRacesCompletionWithoutLeakingObligation(t *testing.T) {
	const iterations = 300
	for iteration := 0; iteration < iterations; iteration++ {
		registry := NewCleanupDependencyRegistry()
		token, err := registry.Register("owner:initial")
		if err != nil {
			t.Fatalf("iteration %d register: %v", iteration, err)
		}

		start := make(chan struct{})
		transferResult := make(chan error, 1)
		completeResult := make(chan bool, 1)
		go func() {
			<-start
			transferResult <- token.TransferFrom("owner:initial", "owner:host")
		}()
		go func() {
			<-start
			completeResult <- token.Complete()
		}()
		close(start)

		transferErr := <-transferResult
		completed := <-completeResult
		if transferErr != nil && !errors.Is(transferErr, ErrCleanupDependencyCompleted) {
			t.Fatalf("iteration %d transfer error = %v", iteration, transferErr)
		}
		if !completed {
			t.Fatalf("iteration %d completion did not discharge token", iteration)
		}
		if registry.Pending() != 0 || token.Owner() != "" {
			t.Fatalf("iteration %d leaked obligation: pending=%d owner=%q",
				iteration, registry.Pending(), token.Owner())
		}
		if err := registry.Validate(); err != nil {
			t.Fatalf("iteration %d registry invariant: %v", iteration, err)
		}

		events := registry.Events()
		if len(events) != 3 || events[0].Action != "registered" {
			t.Fatalf("iteration %d event history = %#v, want registration, race outcome, completion", iteration, events)
		}
		if transferErr == nil {
			if events[1].Action != "transferred" || events[1].FromOwner != "owner:initial" ||
				events[1].ToOwner != "owner:host" || events[2].Action != "completed" || events[2].FromOwner != "owner:host" {
				t.Fatalf("iteration %d successful handoff history = %#v", iteration, events)
			}
		} else {
			// Completion may win the race, in which case the transfer rejection
			// is recorded after the completion event rather than before it.
			completedFirst := events[1].Action == "completed" && events[2].Action == "transfer-rejected"
			rejectedFirst := events[1].Action == "transfer-rejected" && events[2].Action == "completed"
			completionOwner := events[1].FromOwner
			if completionOwner == "" {
				completionOwner = events[2].FromOwner
			}
			if (!completedFirst && !rejectedFirst) || completionOwner != "owner:initial" {
				t.Fatalf("iteration %d rejected handoff history = %#v", iteration, events)
			}
		}
	}
}


type reentrantCleanupError struct {
	inspect func()
}

func (e reentrantCleanupError) Error() string {
	if e.inspect != nil {
		e.inspect()
	}
	return "reentrant cleanup error"
}

func TestCleanupDependencyRecordFailureFormatsReentrantErrorOutsideLock(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("owner:host")
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		token.RecordFailure(reentrantCleanupError{inspect: func() {
			if got := token.Owner(); got != "owner:host" {
				t.Errorf("owner during error formatting = %q, want owner:host", got)
			}
		}})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RecordFailure deadlocked while formatting a reentrant error")
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after reentrant formatting: %v", err)
	}
	events := registry.Events()
	if len(events) != 2 || events[1].Action != "cleanup-failed" ||
		events[1].Error != "reentrant cleanup error" {
		t.Fatalf("events after reentrant formatting = %#v", events)
	}
}


func TestCleanupDependencyEventSequenceSaturatesWithoutWrapping(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	registry.nextEventSequence = ^uint64(0) - 1

	last, err := registry.Register("owner:last-sequence")
	if err != nil {
		t.Fatal(err)
	}
	events := registry.Events()
	if len(events) != 1 || events[0].Sequence != ^uint64(0) || events[0].Action != "registered" {
		t.Fatalf("last representable event = %#v, want registration at MaxUint64", events)
	}

	// Further lifecycle changes must still update ownership even though the
	// diagnostic sequence space is exhausted.
	if !last.Complete() {
		t.Fatal("token completion failed after diagnostic sequence exhaustion")
	}
	if registry.Pending() != 0 {
		t.Fatalf("pending obligations=%d, want 0", registry.Pending())
	}
	after := registry.Events()
	if len(after) != 1 || after[0].Sequence != ^uint64(0) {
		t.Fatalf("event history wrapped or changed after exhaustion: %#v", after)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after event sequence exhaustion: %v", err)
	}
}


func TestCleanupDependencyBlocksSharedLeaseUntilEveryEnumeratorCompletes(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	lease, err := registry.Register("host:lease")
	if err != nil { t.Fatal(err) }
	first, err := registry.Register("host:enumerator:first")
	if err != nil { t.Fatal(err) }
	second, err := registry.Register("host:enumerator:second")
	if err != nil { t.Fatal(err) }

	if err := registry.AddCleanupDependency(first, lease); err != nil { t.Fatal(err) }
	if err := registry.AddCleanupDependency(second, lease); err != nil { t.Fatal(err) }
	if lease.CanComplete() { t.Fatal("shared lease became completable while enumerators are pending") }
	if lease.Complete() { t.Fatal("shared lease completed before dependent enumerators") }
	if !first.Complete() { t.Fatal("first enumerator completion failed") }
	if lease.CanComplete() { t.Fatal("lease became completable while second enumerator remains") }
	if !second.Complete() { t.Fatal("second enumerator completion failed") }
	if !lease.CanComplete() || !lease.Complete() { t.Fatal("lease did not become completable after all enumerators completed") }
	if err := registry.Validate(); err != nil { t.Fatalf("registry invariant after dependency drain: %v", err) }
	if registry.Pending() != 0 { t.Fatalf("pending tokens = %d, want 0", registry.Pending()) }
}

func TestCleanupDependencySupportsMultiplePrerequisitesAndRejectsCycles(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	enumerator, err := registry.Register("enumerator")
	if err != nil { t.Fatal(err) }
	leaseA, err := registry.Register("lease:a")
	if err != nil { t.Fatal(err) }
	leaseB, err := registry.Register("lease:b")
	if err != nil { t.Fatal(err) }

	if err := registry.AddCleanupDependency(enumerator, leaseA); err != nil { t.Fatal(err) }
	if err := registry.AddCleanupDependency(enumerator, leaseB); err != nil { t.Fatal(err) }
	if err := registry.AddCleanupDependency(leaseA, enumerator); !errors.Is(err, ErrCleanupDependencyCycle) {
		t.Fatalf("cycle error = %v, want ErrCleanupDependencyCycle", err)
	}
	if leaseA.CanComplete() || leaseB.CanComplete() { t.Fatal("prerequisite lease became completable before enumerator") }
	if !enumerator.Complete() { t.Fatal("enumerator completion failed") }
	if !leaseA.Complete() || !leaseB.Complete() { t.Fatal("leases did not complete after enumerator") }
	if err := registry.Validate(); err != nil { t.Fatalf("registry invariant after cycle rejection and drain: %v", err) }
}


func TestCleanupDependencyEdgeSnapshotIsStableSortedAndTracksOwnerTransfer(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	lease, err := registry.Register("host:lease")
	if err != nil { t.Fatal(err) }
	enumB, err := registry.Register("host:enumerator:b")
	if err != nil { t.Fatal(err) }
	enumA, err := registry.Register("host:enumerator:a")
	if err != nil { t.Fatal(err) }
	if err := registry.AddCleanupDependency(enumB, lease); err != nil { t.Fatal(err) }
	if err := registry.AddCleanupDependency(enumA, lease); err != nil { t.Fatal(err) }

	_, edges, _, snapshotErr := registry.SnapshotWithDependencies()
	if snapshotErr != nil {
		t.Fatal(snapshotErr)
	}
	if len(edges) != 2 { t.Fatalf("edge count=%d, want 2", len(edges)) }
	if edges[0].DependentID != enumB.ID() || edges[1].DependentID != enumA.ID() {
		t.Fatalf("edges are not ordered by dependent ID: %+v", edges)
	}
	if edges[0].PrerequisiteID != lease.ID() || edges[0].PrerequisiteOwner != "host:lease" {
		t.Fatalf("unexpected lease edge: %+v", edges[0])
	}
	if err := enumA.Transfer("context:enumerator-retry"); err != nil { t.Fatal(err) }
	_, updated, _, updatedSnapshotErr := registry.SnapshotWithDependencies()
	if updatedSnapshotErr != nil {
		t.Fatal(updatedSnapshotErr)
	}
	if len(updated) != 2 || updated[1].DependentOwner != "context:enumerator-retry" {
		t.Fatalf("edge snapshot did not reflect transferred owner: %+v", updated)
	}
	// The snapshot is detached from registry state.
	updated[0].DependentOwner = "mutated"
	_, finalEdges, _, finalSnapshotErr := registry.SnapshotWithDependencies()
	if finalSnapshotErr != nil {
		t.Fatal(finalSnapshotErr)
	}
	if got := finalEdges[0].DependentOwner; got == "mutated" {
		t.Fatal("mutating returned edge snapshot changed registry state")
	}
	if err := registry.Validate(); err != nil { t.Fatal(err) }
}


func TestRequireCleanupTokenReadyBlocksPrerequisiteBeforeCallback(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	dependent, err := registry.Register("context:dependent-resource")
	if err != nil { t.Fatal(err) }
	prerequisite, err := registry.Register("context:prerequisite-resource")
	if err != nil { t.Fatal(err) }
	if err := registry.AddCleanupDependency(dependent, prerequisite); err != nil { t.Fatal(err) }

	err = requireCleanupTokenReady(prerequisite, "test prerequisite")
	if !errors.Is(err, ErrCleanupDependencyBlocked) {
		t.Fatalf("readiness error=%v, want ErrCleanupDependencyBlocked", err)
	}
	if prerequisite.CanComplete() {
		t.Fatal("prerequisite unexpectedly became completable")
	}
	if err := requireCleanupTokenReady(dependent, "test dependent"); err != nil {
		t.Fatalf("dependent should be ready: %v", err)
	}
	if err := requireCleanupTokenReady(nil, "untracked"); err != nil {
		t.Fatalf("untracked cleanup should retain legacy behavior: %v", err)
	}
	if !dependent.Complete() { t.Fatal("dependent completion failed") }
	if err := requireCleanupTokenReady(prerequisite, "test prerequisite"); err != nil {
		t.Fatalf("prerequisite remained blocked after dependent completion: %v", err)
	}
	if !prerequisite.Complete() { t.Fatal("prerequisite completion failed") }
	if err := registry.Validate(); err != nil { t.Fatal(err) }
}


func TestCleanupDependencyTransferFromConcurrentStaleHandoffsHasSingleWinner(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("environment:source")
	if err != nil {
		t.Fatal(err)
	}

	const contenders = 64
	start := make(chan struct{})
	errs := make([]error, contenders)
	var workers sync.WaitGroup
	workers.Add(contenders)
	for i := 0; i < contenders; i++ {
		i := i
		go func() {
			defer workers.Done()
			<-start
			errs[i] = token.TransferFrom("environment:source", fmt.Sprintf("context:retry:%02d", i))
		}()
	}
	close(start)
	workers.Wait()

	winners := 0
	for i, transferErr := range errs {
		if transferErr == nil {
			winners++
			continue
		}
		if !errors.Is(transferErr, ErrCleanupDependencyOwnerMismatch) {
			t.Errorf("contender %d transfer error = %v, want owner mismatch", i, transferErr)
		}
	}
	if winners != 1 {
		t.Fatalf("successful stale-owner transfers = %d, want exactly one", winners)
	}
	if got := token.Owner(); !strings.HasPrefix(got, "context:retry:") {
		t.Fatalf("token owner after competing transfers = %q, want winning retry owner", got)
	}
	if got := registry.PendingFor("environment:source"); got != 0 {
		t.Fatalf("source owner count after transfer = %d, want 0", got)
	}
	if got := registry.Pending(); got != 1 {
		t.Fatalf("pending token count after transfer = %d, want 1", got)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after concurrent transfers: %v", err)
	}

	if err := token.TransferFrom("environment:source", "context:stale"); !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
		t.Fatalf("stale second handoff error = %v, want owner mismatch", err)
	}
	if !token.Complete() {
		t.Fatal("complete token after handoff")
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after completion: %v", err)
	}
}


func TestCleanupDependencyTransferFromRacesWithCompletionAtomically(t *testing.T) {
	const rounds = 64
	for round := 0; round < rounds; round++ {
		registry := NewCleanupDependencyRegistry()
		token, err := registry.Register("environment:pending")
		if err != nil {
			t.Fatalf("round %d register: %v", round, err)
		}

		start := make(chan struct{})
		var transferErr error
		var completed bool
		var workers sync.WaitGroup
		workers.Add(2)
		go func() {
			defer workers.Done()
			<-start
			transferErr = token.TransferFrom("environment:pending", "context:retry")
		}()
		go func() {
			defer workers.Done()
			<-start
			completed = token.Complete()
		}()
		close(start)
		workers.Wait()

		if !completed {
			t.Fatalf("round %d: completion did not succeed", round)
		}
		if transferErr != nil && !errors.Is(transferErr, ErrCleanupDependencyCompleted) {
			t.Fatalf("round %d: transfer error = %v, want nil or completed", round, transferErr)
		}
		if got := token.Owner(); got != "" {
			t.Fatalf("round %d: completed token owner = %q, want empty", round, got)
		}
		if got := registry.Pending(); got != 0 {
			t.Fatalf("round %d: pending token count = %d, want 0", round, got)
		}
		if got := registry.PendingFor("environment:pending"); got != 0 {
			t.Fatalf("round %d: source owner count = %d, want 0", round, got)
		}
		if got := registry.PendingFor("context:retry"); got != 0 {
			t.Fatalf("round %d: destination owner count = %d, want 0", round, got)
		}
		if err := registry.Validate(); err != nil {
			t.Fatalf("round %d: registry invariant: %v", round, err)
		}

		events := registry.Events()
		var transferIndex, completeIndex = -1, -1
		for i, event := range events {
			if event.TokenID != token.ID() {
				continue
			}
			switch event.Action {
			case "transferred":
				transferIndex = i
			case "completed":
				completeIndex = i
			}
		}
		if completeIndex < 0 {
			t.Fatalf("round %d: missing completion event: %+v", round, events)
		}
		if transferErr == nil {
			if transferIndex < 0 || transferIndex >= completeIndex {
				t.Fatalf("round %d: successful transfer must precede completion: %+v", round, events)
			}
		} else if transferIndex >= 0 {
			t.Fatalf("round %d: rejected transfer unexpectedly emitted transfer event: %+v", round, events)
		}
	}
}


func TestCleanupDependencySnapshotWithDependenciesIsAtomicDetachedAndOrdered(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	dependentB, err := registry.Register("stage:b")
	if err != nil { t.Fatalf("register dependent B: %v", err) }
	prerequisite, err := registry.Register("clone:rollback")
	if err != nil { t.Fatalf("register prerequisite: %v", err) }
	dependentA, err := registry.Register("stage:a")
	if err != nil { t.Fatalf("register dependent A: %v", err) }
	if err := registry.AddCleanupDependency(dependentB, prerequisite); err != nil {
		t.Fatalf("add dependency B: %v", err)
	}
	if err := registry.AddCleanupDependency(dependentA, prerequisite); err != nil {
		t.Fatalf("add dependency A: %v", err)
	}

	tokens, edges, events, err := registry.SnapshotWithDependencies()
	if err != nil { t.Fatalf("snapshot registry: %v", err) }
	if len(tokens) != 3 || len(edges) != 2 || len(events) < 5 {
		t.Fatalf("snapshot sizes tokens=%d edges=%d events=%d, want 3/2/at least 5", len(tokens), len(edges), len(events))
	}
	if tokens[0].ID != dependentB.ID() || tokens[1].ID != prerequisite.ID() || tokens[2].ID != dependentA.ID() {
		t.Fatalf("tokens are not ID ordered: %+v", tokens)
	}
	if edges[0].DependentID != dependentB.ID() || edges[0].PrerequisiteID != prerequisite.ID() ||
		edges[1].DependentID != dependentA.ID() || edges[1].PrerequisiteID != prerequisite.ID() {
		t.Fatalf("edges are not deterministically ordered: %+v", edges)
	}
	if edges[0].DependentOwner != "stage:b" || edges[0].PrerequisiteOwner != "clone:rollback" {
		t.Fatalf("edge owners were not captured: %+v", edges[0])
	}
	if !tokens[0].Ready || tokens[1].Ready || !tokens[2].Ready {
		t.Fatalf("readiness projection incorrect: dependent tokens should be ready, prerequisite blocked: %+v", tokens)
	}

	// Returned diagnostic slices are detached from the registry's state.
	tokens[0].Owner = "corrupted"
	edges[0].DependentOwner = "corrupted"
	events[0].Action = "corrupted"
	nextTokens, nextEdges, nextEvents, err := registry.SnapshotWithDependencies()
	if err != nil { t.Fatalf("second snapshot: %v", err) }
	if nextTokens[0].Owner != "stage:b" || nextEdges[0].DependentOwner != "stage:b" || nextEvents[0].Action == "corrupted" {
		t.Fatalf("mutating snapshot changed registry state: tokens=%+v edges=%+v events=%+v", nextTokens, nextEdges, nextEvents)
	}
	if err := registry.Validate(); err != nil { t.Fatalf("registry invariant: %v", err) }
}


func TestCleanupDependencyConcurrentAddAndCompletePreservesAtomicOrdering(t *testing.T) {
	for iteration := 0; iteration < 250; iteration++ {
		registry := NewCleanupDependencyRegistry()
		dependent, err := registry.Register("dependent")
		if err != nil {
			t.Fatalf("iteration %d: register dependent: %v", iteration, err)
		}
		prerequisite, err := registry.Register("prerequisite")
		if err != nil {
			t.Fatalf("iteration %d: register prerequisite: %v", iteration, err)
		}

		start := make(chan struct{})
		addResult := make(chan error, 1)
		completeResult := make(chan bool, 1)
		go func() {
			<-start
			addResult <- registry.AddCleanupDependency(dependent, prerequisite)
		}()
		go func() {
			<-start
			completeResult <- prerequisite.Complete()
		}()
		close(start)

		addErr := <-addResult
		prerequisiteCompleted := <-completeResult
		switch {
		case addErr == nil:
			if prerequisiteCompleted {
				t.Fatalf("iteration %d: prerequisite completed despite an admitted dependent edge", iteration)
			}
			if !dependent.Complete() {
				t.Fatalf("iteration %d: dependent did not complete", iteration)
			}
			if !prerequisite.Complete() {
				t.Fatalf("iteration %d: prerequisite did not complete after dependent", iteration)
			}
		case errors.Is(addErr, ErrCleanupDependencyUnknown):
			if !prerequisiteCompleted {
				t.Fatalf("iteration %d: edge rejected as unknown but prerequisite remained pending", iteration)
			}
			if !dependent.Complete() {
				t.Fatalf("iteration %d: independent dependent token did not complete", iteration)
			}
		default:
			t.Fatalf("iteration %d: AddCleanupDependency error = %v, want nil or ErrCleanupDependencyUnknown", iteration, addErr)
		}
		if err := registry.Validate(); err != nil {
			t.Fatalf("iteration %d: registry invariant: %v", iteration, err)
		}
		if got := registry.Pending(); got != 0 {
			t.Fatalf("iteration %d: pending tokens = %d, want 0", iteration, got)
		}
	}
}

func TestCleanupDependencyConcurrentOppositeEdgesRejectsExactlyOneCycle(t *testing.T) {
	for iteration := 0; iteration < 250; iteration++ {
		registry := NewCleanupDependencyRegistry()
		first, err := registry.Register("first")
		if err != nil {
			t.Fatal(err)
		}
		second, err := registry.Register("second")
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		results := make(chan error, 2)
		go func() {
			<-start
			results <- registry.AddCleanupDependency(first, second)
		}()
		go func() {
			<-start
			results <- registry.AddCleanupDependency(second, first)
		}()
		close(start)

		firstErr, secondErr := <-results, <-results
		successes, cycles := 0, 0
		for _, err := range []error{firstErr, secondErr} {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, ErrCleanupDependencyCycle):
				cycles++
			default:
				t.Fatalf("iteration %d: dependency insertion error = %v, want nil or cycle", iteration, err)
			}
		}
		if successes != 1 || cycles != 1 {
			t.Fatalf("iteration %d: opposite edge results = (%v, %v), want exactly one accepted and one cycle rejection", iteration, firstErr, secondErr)
		}
		if err := registry.Validate(); err != nil {
			t.Fatalf("iteration %d: registry invariant: %v", iteration, err)
		}
		// Exactly one edge survives, so the surviving prerequisite must be
		// released after its dependent. Retry to honor that ordering without
		// needing to know which insertion won.
		if !first.Complete() {
			if !second.Complete() {
				t.Fatalf("iteration %d: prerequisite blocked by surviving dependent edge", iteration)
			}
			if !first.Complete() {
				t.Fatalf("iteration %d: prerequisite failed after dependent", iteration)
			}
		} else if !second.Complete() {
			t.Fatalf("iteration %d: independent token failed completion", iteration)
		}
		if got := registry.Pending(); got != 0 {
			t.Fatalf("iteration %d: pending tokens = %d, want 0", iteration, got)
		}
	}
}


func TestCleanupDependencyTransferFromRacesCompletionWithoutLosingOwnership(t *testing.T) {
	for iteration := 0; iteration < 250; iteration++ {
		registry := NewCleanupDependencyRegistry()
		token, err := registry.Register("owner:source")
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		transferResult := make(chan error, 1)
		completeResult := make(chan bool, 1)
		go func() {
			<-start
			transferResult <- token.TransferFrom("owner:source", "owner:receiver")
		}()
		go func() {
			<-start
			completeResult <- token.Complete()
		}()
		close(start)

		transferErr := <-transferResult
		completed := <-completeResult
		switch {
		case transferErr == nil:
			if !completed {
				t.Fatalf("iteration %d: completion failed after successful transfer", iteration)
			}
			if token.Owner() != "" || registry.Pending() != 0 {
				t.Fatalf("iteration %d: completed transferred token remains owned: owner=%q pending=%d", iteration, token.Owner(), registry.Pending())
			}
		case errors.Is(transferErr, ErrCleanupDependencyCompleted):
			if !completed {
				t.Fatalf("iteration %d: transfer observed completion but completion result was false", iteration)
			}
			if token.Owner() != "" || registry.Pending() != 0 {
				t.Fatalf("iteration %d: completed token retained: owner=%q pending=%d", iteration, token.Owner(), registry.Pending())
			}
		default:
			t.Fatalf("iteration %d: TransferFrom error = %v, want success or completed", iteration, transferErr)
		}
		if err := registry.Validate(); err != nil {
			t.Fatalf("iteration %d: registry invariant: %v", iteration, err)
		}
	}
}

func TestCleanupDependencyConcurrentTransferFromHasSingleWinningOwner(t *testing.T) {
	for iteration := 0; iteration < 250; iteration++ {
		registry := NewCleanupDependencyRegistry()
		token, err := registry.Register("owner:source")
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		results := make(chan error, 2)
		for _, destination := range []string{"owner:left", "owner:right"} {
			destination := destination
			go func() {
				<-start
				results <- token.TransferFrom("owner:source", destination)
			}()
		}
		close(start)
		firstErr, secondErr := <-results, <-results
		successes, mismatches := 0, 0
		for _, err := range []error{firstErr, secondErr} {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, ErrCleanupDependencyOwnerMismatch):
				mismatches++
			default:
				t.Fatalf("iteration %d: transfer error = %v, want success or owner mismatch", iteration, err)
			}
		}
		if successes != 1 || mismatches != 1 {
			t.Fatalf("iteration %d: transfer results=(%v, %v), want one winner and one stale-owner rejection", iteration, firstErr, secondErr)
		}
		owner := token.Owner()
		if owner != "owner:left" && owner != "owner:right" {
			t.Fatalf("iteration %d: final token owner=%q, want one destination", iteration, owner)
		}
		if registry.Pending() != 1 || registry.PendingFor(owner) != 1 {
			t.Fatalf("iteration %d: ownership ledger inconsistent: pending=%d ownerCount=%d", iteration, registry.Pending(), registry.PendingFor(owner))
		}
		if err := registry.Validate(); err != nil {
			t.Fatalf("iteration %d: registry invariant: %v", iteration, err)
		}
		if !token.Complete() || registry.Pending() != 0 {
			t.Fatalf("iteration %d: failed to complete winning owner token", iteration)
		}
	}
}


func TestCleanupDependencyConcurrentMultiDependentAdmissionRacesPrerequisiteCompletion(t *testing.T) {
	for iteration := 0; iteration < 100; iteration++ {
		registry := NewCleanupDependencyRegistry()
		prerequisite, err := registry.Register("shared-parent")
		if err != nil { t.Fatalf("iteration %d: register prerequisite: %v", iteration, err) }

		const dependents = 48
		tokens := make([]*CleanupDependencyToken, dependents)
		for i := range tokens {
			tokens[i], err = registry.Register(fmt.Sprintf("child:%02d", i))
			if err != nil { t.Fatalf("iteration %d: register dependent %d: %v", iteration, i, err) }
		}

		type admissionResult struct {
			token *CleanupDependencyToken
			err error
		}
		start := make(chan struct{})
		results := make(chan admissionResult, dependents)
		var wg sync.WaitGroup
		wg.Add(dependents)
		for i, token := range tokens {
			go func(i int, token *CleanupDependencyToken) {
				defer wg.Done()
				<-start
				results <- admissionResult{token: token, err: registry.AddCleanupDependency(token, prerequisite)}
			}(i, token)
		}
		completion := make(chan bool, 1)
		go func() { <-start; completion <- prerequisite.Complete() }()
		close(start)
		wg.Wait()
		close(results)

		accepted := make([]*CleanupDependencyToken, 0, dependents)
		rejected := 0
		for result := range results {
			switch {
			case result.err == nil:
				accepted = append(accepted, result.token)
			case errors.Is(result.err, ErrCleanupDependencyUnknown):
				rejected++
			default:
				t.Fatalf("iteration %d: AddCleanupDependency error = %v, want nil or unknown", iteration, result.err)
			}
		}
		completed := <-completion
		if len(accepted)+rejected != dependents {
			t.Fatalf("iteration %d: admitted dependents=%d rejected=%d, want %d total", iteration, len(accepted), rejected, dependents)
		}
		if len(accepted) > 0 {
			if completed { t.Fatalf("iteration %d: prerequisite completed with %d admitted dependents", iteration, len(accepted)) }
		} else if !completed {
			t.Fatalf("iteration %d: prerequisite remained pending without admitted dependents", iteration)
		}

		for _, token := range tokens {
			// Rejected admissions do not create an edge, so every dependent is
			// independently releasable once the prerequisite decision is final.
			if !token.Complete() {
				t.Fatalf("iteration %d: dependent token %d failed completion", iteration, token.ID())
			}
		}
		if len(accepted) > 0 && !prerequisite.Complete() {
			t.Fatalf("iteration %d: prerequisite failed after all %d children completed", iteration, len(accepted))
		}
		if err := registry.Validate(); err != nil { t.Fatalf("iteration %d: dependency registry invariant: %v", iteration, err) }
		if pending := registry.Pending(); pending != 0 { t.Fatalf("iteration %d: pending tokens after drain = %d, want 0", iteration, pending) }
	}
}


func TestCleanupDependencyCycleDetectionHandlesDeepChains(t *testing.T) {
	const depth = 12000
	registry := NewCleanupDependencyRegistry()
	tokens := make([]*CleanupDependencyToken, depth)
	for i := range tokens {
		token, err := registry.Register(fmt.Sprintf("deep-owner:%d", i))
		if err != nil {
			t.Fatalf("register token %d: %v", i, err)
		}
		tokens[i] = token
	}
	// Build a long acyclic chain in an order that makes each insertion cheap;
	// the final edge would close a cycle and requires traversing the full chain.
	for i := 0; i < len(tokens)-1; i++ {
		if err := registry.AddCleanupDependency(tokens[i], tokens[i+1]); err != nil {
			t.Fatalf("add chain edge %d -> %d: %v", i, i+1, err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("valid deep dependency chain rejected: %v", err)
	}
	if err := registry.AddCleanupDependency(tokens[len(tokens)-1], tokens[0]); !errors.Is(err, ErrCleanupDependencyCycle) {
		t.Fatalf("closing deep chain cycle error = %v, want ErrCleanupDependencyCycle", err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("rejected cycle corrupted dependency registry: %v", err)
	}
	for i, token := range tokens {
		if !token.Complete() {
			t.Fatalf("complete token %d in dependency order", i)
		}
	}
	if got := registry.Pending(); got != 0 {
		t.Fatalf("pending tokens after ordered completion = %d, want 0", got)
	}
}


func TestCleanupDependencyValidateRejectsConsistentCycle(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	first, err := registry.Register("owner:first")
	if err != nil { t.Fatal(err) }
	second, err := registry.Register("owner:second")
	if err != nil { t.Fatal(err) }
	third, err := registry.Register("owner:third")
	if err != nil { t.Fatal(err) }

	if err := registry.AddCleanupDependency(first, second); err != nil { t.Fatal(err) }
	if err := registry.AddCleanupDependency(second, third); err != nil { t.Fatal(err) }

	// Simulate an internal bookkeeping defect that bypassed AddCleanupDependency:
	// both indexes agree, but the graph is cyclic.
	registry.mustCompleteBefore[third.id] = map[uint64]struct{}{first.id: {}}
	registry.dependentsByPrerequisite[first.id] = map[uint64]struct{}{third.id: {}}

	if err := registry.Validate(); !errors.Is(err, ErrCleanupDependencyInvariant) || !strings.Contains(err.Error(), "contains a cycle") {
		t.Fatalf("Validate error = %v, want cycle invariant violation", err)
	}
	tokens, edges, _, snapshotErr := registry.SnapshotWithDependencies()
	if !errors.Is(snapshotErr, ErrCleanupDependencyInvariant) || len(tokens) != 3 || len(edges) != 3 {
		t.Fatalf("cycle snapshot tokens=%d edges=%d error=%v, want 3/3/invariant error", len(tokens), len(edges), snapshotErr)
	}

	// Repair the deliberately corrupted fixture so all registered obligations
	// are discharged and no test-owned dependency remains pending.
	registry.mustCompleteBefore = nil
	registry.dependentsByPrerequisite = nil
	if !first.Complete() || !second.Complete() || !third.Complete() {
		t.Fatal("complete tokens after removing injected cycle")
	}
	if err := registry.Validate(); err != nil { t.Fatalf("Validate after fixture repair: %v", err) }
}


func TestCleanupDependencyValidateRejectsEmptyIndexBuckets(t *testing.T) {
	tests := []struct {
		name string
		inject func(*CleanupDependencyRegistry, *CleanupDependencyToken, *CleanupDependencyToken)
		remove func(*CleanupDependencyRegistry, uint64)
	}{
		{
			name: "nil forward bucket",
			inject: func(r *CleanupDependencyRegistry, dependent, _ *CleanupDependencyToken) {
				r.mustCompleteBefore[dependent.id] = nil
			},
			remove: func(r *CleanupDependencyRegistry, id uint64) { delete(r.mustCompleteBefore, id) },
		},
		{
			name: "empty forward bucket",
			inject: func(r *CleanupDependencyRegistry, dependent, _ *CleanupDependencyToken) {
				r.mustCompleteBefore[dependent.id] = map[uint64]struct{}{}
			},
			remove: func(r *CleanupDependencyRegistry, id uint64) { delete(r.mustCompleteBefore, id) },
		},
		{
			name: "nil reverse bucket",
			inject: func(r *CleanupDependencyRegistry, _, prerequisite *CleanupDependencyToken) {
				r.dependentsByPrerequisite[prerequisite.id] = nil
			},
			remove: func(r *CleanupDependencyRegistry, id uint64) { delete(r.dependentsByPrerequisite, id) },
		},
		{
			name: "empty reverse bucket",
			inject: func(r *CleanupDependencyRegistry, _, prerequisite *CleanupDependencyToken) {
				r.dependentsByPrerequisite[prerequisite.id] = map[uint64]struct{}{}
			},
			remove: func(r *CleanupDependencyRegistry, id uint64) { delete(r.dependentsByPrerequisite, id) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry := NewCleanupDependencyRegistry()
			dependent, err := registry.Register("owner:dependent")
			if err != nil { t.Fatal(err) }
			prerequisite, err := registry.Register("owner:prerequisite")
			if err != nil { t.Fatal(err) }

			tt.inject(registry, dependent, prerequisite)
			if err := registry.Validate(); !errors.Is(err, ErrCleanupDependencyInvariant) {
				t.Fatalf("Validate() error = %v, want ErrCleanupDependencyInvariant", err)
			}
			_, _, _, snapshotErr := registry.SnapshotWithDependencies()
			if !errors.Is(snapshotErr, ErrCleanupDependencyInvariant) {
				t.Fatalf("SnapshotWithDependencies() error = %v, want ErrCleanupDependencyInvariant", snapshotErr)
			}

			tt.remove(registry, dependent.id)
			tt.remove(registry, prerequisite.id)
			if err := registry.Validate(); err != nil {
				t.Fatalf("Validate() after removing injected empty bucket: %v", err)
			}
			if !dependent.Complete() || !prerequisite.Complete() {
				t.Fatal("failed to complete tokens after fixture repair")
			}
			if err := registry.Validate(); err != nil {
				t.Fatalf("final Validate(): %v", err)
			}
		})
	}
}


func TestCleanupDependencyValidateHandlesLargeSparseGraph(t *testing.T) {
	const tokenCount = 20000
	registry := NewCleanupDependencyRegistry()
	tokens := make([]*CleanupDependencyToken, tokenCount)
	for i := range tokens {
		token, err := registry.Register(fmt.Sprintf("sparse-owner:%d", i))
		if err != nil {
			t.Fatalf("register token %d: %v", i, err)
		}
		tokens[i] = token
	}

	// Keep most vertices isolated and add a small set of disjoint edges.
	// Validation must cover the complete vertex set without assuming every
	// pending token has an adjacency bucket.
	for i := 0; i+1 < tokenCount; i += 10 {
		if err := registry.AddCleanupDependency(tokens[i], tokens[i+1]); err != nil {
			t.Fatalf("add sparse edge %d -> %d: %v", i, i+1, err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("Validate() rejected large sparse graph: %v", err)
	}

	// Complete each dependent before its prerequisite, then drain isolated
	// vertices. This also verifies the sparse adjacency indexes are removed.
	for i := 0; i+1 < tokenCount; i += 10 {
		if !tokens[i].Complete() {
			t.Fatalf("complete dependent token %d", i)
		}
		if !tokens[i+1].Complete() {
			t.Fatalf("complete prerequisite token %d", i+1)
		}
	}
	for i := 0; i < tokenCount; i++ {
		if i%10 == 0 || i%10 == 1 {
			continue
		}
		if !tokens[i].Complete() {
			t.Fatalf("complete isolated token %d", i)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("final Validate() after sparse graph drain: %v", err)
	}
	if pending := registry.Pending(); pending != 0 {
		t.Fatalf("pending tokens after sparse graph drain = %d, want 0", pending)
	}
}


func TestCleanupDependencyValidateRejectsOneSidedEdges(t *testing.T) {
	tests := []struct {
		name string
		inject func(*CleanupDependencyRegistry, uint64, uint64)
		repair func(*CleanupDependencyRegistry, uint64)
		expectedSnapshotEdges int
	}{
		{
			name: "forward edge missing reverse index",
			expectedSnapshotEdges: 1,
			inject: func(r *CleanupDependencyRegistry, dependent, prerequisite uint64) {
				r.mustCompleteBefore[dependent] = map[uint64]struct{}{prerequisite: {}}
			},
			repair: func(r *CleanupDependencyRegistry, dependent uint64) {
				delete(r.mustCompleteBefore, dependent)
			},
		},
		{
			name: "reverse edge missing forward index",
			inject: func(r *CleanupDependencyRegistry, dependent, prerequisite uint64) {
				r.dependentsByPrerequisite[prerequisite] = map[uint64]struct{}{dependent: {}}
			},
			repair: func(r *CleanupDependencyRegistry, prerequisite uint64) {
				delete(r.dependentsByPrerequisite, prerequisite)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry := NewCleanupDependencyRegistry()
			dependent, err := registry.Register("owner:dependent")
			if err != nil { t.Fatal(err) }
			prerequisite, err := registry.Register("owner:prerequisite")
			if err != nil { t.Fatal(err) }

			tt.inject(registry, dependent.id, prerequisite.id)
			if err := registry.Validate(); !errors.Is(err, ErrCleanupDependencyInvariant) {
				t.Fatalf("Validate() error = %v, want ErrCleanupDependencyInvariant", err)
			}
			_, edges, _, snapshotErr := registry.SnapshotWithDependencies()
			if !errors.Is(snapshotErr, ErrCleanupDependencyInvariant) || len(edges) != tt.expectedSnapshotEdges {
				t.Fatalf("snapshot edges=%d error=%v, want %d diagnostic edge(s) and invariant error", len(edges), snapshotErr, tt.expectedSnapshotEdges)
			}

			tt.repair(registry, dependent.id)
			tt.repair(registry, prerequisite.id)
			if err := registry.Validate(); err != nil {
				t.Fatalf("Validate() after repair: %v", err)
			}
			if !dependent.Complete() || !prerequisite.Complete() {
				t.Fatal("failed to complete tokens after fixture repair")
			}
		})
	}
}


// TestCleanupDependencyCycleDetectionBoundsDenseGraphFrontier builds a dense
// acyclic graph where many paths converge on the same vertices. Cycle
// detection must visit each vertex at most once before rejecting the back edge.
func TestCleanupDependencyCycleDetectionBoundsDenseGraphFrontier(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	const vertices = 72
	tokens := make([]*CleanupDependencyToken, vertices)
	for i := range tokens {
		token, err := registry.Register(fmt.Sprintf("dense:%03d", i))
		if err != nil {
			t.Fatal(err)
		}
		tokens[i] = token
	}
	for dependent := 0; dependent < vertices; dependent++ {
		for prerequisite := dependent + 1; prerequisite < vertices; prerequisite++ {
			if err := registry.AddCleanupDependency(tokens[dependent], tokens[prerequisite]); err != nil {
				t.Fatalf("add edge %d -> %d: %v", dependent, prerequisite, err)
			}
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("Validate dense DAG: %v", err)
	}
	if err := registry.AddCleanupDependency(tokens[vertices-1], tokens[0]); !errors.Is(err, ErrCleanupDependencyCycle) {
		t.Fatalf("reverse edge error = %v, want ErrCleanupDependencyCycle", err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("Validate after rejected cycle: %v", err)
	}
}
