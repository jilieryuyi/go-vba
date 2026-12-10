package govba

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
)

// durableAtomicMutationTestStore is a restartable contract fixture. Each
// successful transaction persists state and idempotency outcomes before
// returning. Its mutex models one Host transaction boundary in this test;
// it is not a cross-process locking implementation.
type durableAtomicMutationTestStore struct {
	mu sync.Mutex
	path string
	state HostArgumentTransactionStateCondition
	token string
	epoch uint64
	outcomes map[string]bool
	applied int
	persistErr error
	persistFailAt string
	directorySyncErr error
}

type durableAtomicMutationTestSnapshot struct {
	State HostArgumentTransactionStateCondition `json:"state"`
	Token string `json:"token"`
	Epoch uint64 `json:"epoch"`
	Outcomes map[string]bool `json:"outcomes"`
	Applied int `json:"applied"`
}

func openDurableAtomicMutationTestStore(path string, initial HostArgumentTransactionStateCondition) (*durableAtomicMutationTestStore, error) {
	s := &durableAtomicMutationTestStore{path: path, state: initial, outcomes: make(map[string]bool)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var snapshot durableAtomicMutationTestSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	s.state, s.token, s.epoch, s.outcomes, s.applied = snapshot.State, snapshot.Token, snapshot.Epoch, snapshot.Outcomes, snapshot.Applied
	if s.outcomes == nil {
		s.outcomes = make(map[string]bool)
	}
	return s, nil
}

func (s *durableAtomicMutationTestStore) persistLocked() error {
	if s.persistErr != nil { return s.persistErr }
	snapshot := durableAtomicMutationTestSnapshot{State:s.state, Token:s.token, Epoch:s.epoch, Outcomes:s.outcomes, Applied:s.applied}
	data, err := json.Marshal(snapshot)
	if err != nil { return err }
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".host-state-*.tmp")
	if err != nil { return err }
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil { _ = tmp.Close(); return err }
	if s.persistFailAt == "after-write" { _ = tmp.Close(); return errors.New("injected failure after temp write") }
	if err := tmp.Sync(); err != nil { _ = tmp.Close(); return err }
	if s.persistFailAt == "after-file-sync" { _ = tmp.Close(); return errors.New("injected failure after temp file sync") }
	if err := tmp.Close(); err != nil { return err }
	if s.persistFailAt == "after-close" { return errors.New("injected failure after temp close") }
	if s.persistFailAt == "before-rename" { _ = tmp.Close(); return errors.New("injected failure before rename") }
	if err := os.Rename(name, s.path); err != nil { return err }
	if s.persistFailAt == "after-rename" { return errors.New("injected failure after rename before directory sync") }
	if runtime.GOOS == "windows" { return nil }
	dir, err := os.Open(filepath.Dir(s.path))
	if err != nil { return err }
	syncErr := dir.Sync()
	closeErr := dir.Close()
	if syncErr != nil { return syncErr }
	if closeErr != nil { return closeErr }
	if s.directorySyncErr != nil { return s.directorySyncErr }
	return nil
}

// commitLocked models a Host transaction: an unsuccessful durable commit
// restores every in-memory field so a failed transaction cannot leak a
// partially-applied mutation to subsequent observers in this fixture.
func (s *durableAtomicMutationTestStore) commitLocked(previousState HostArgumentTransactionStateCondition, previousToken string, previousEpoch uint64, previousApplied int, previousOutcomes map[string]bool) error {
	if err := s.persistLocked(); err != nil {
		// A post-rename failure is an ambiguous commit: the new snapshot is
		// visible even though directory durability was not confirmed. Re-read
		// the authoritative file before deciding whether memory rolls back.
		if data, readErr := os.ReadFile(s.path); readErr == nil {
			var snapshot durableAtomicMutationTestSnapshot
			intended := durableAtomicMutationTestSnapshot{State: s.state, Token: s.token, Epoch: s.epoch, Outcomes: s.outcomes, Applied: s.applied}
			if json.Unmarshal(data, &snapshot) == nil && reflect.DeepEqual(snapshot, intended) {
				// Only accept the on-disk image as this transaction's publication
				// when every field, including the idempotency ledger, matches.
				s.state, s.token, s.epoch, s.outcomes, s.applied = snapshot.State, snapshot.Token, snapshot.Epoch, snapshot.Outcomes, snapshot.Applied
				if s.outcomes == nil { s.outcomes = make(map[string]bool) }
				return err
			}
		}
		s.state, s.token, s.epoch, s.applied = previousState, previousToken, previousEpoch, previousApplied
		s.outcomes = previousOutcomes
		return err
	}
	return nil
}

func (s *durableAtomicMutationTestStore) ObserveMutation(ctx context.Context, _ HostArgumentTransactionOperationRequest, _ HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	if err := ctx.Err(); err != nil { return HostArgumentTransactionStateCondition{}, err }
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, nil
}

func (s *durableAtomicMutationTestStore) ApplyMutationAtomically(ctx context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation, key string, fence HostArgumentTransactionMutationFence) error {
	if err := ctx.Err(); err != nil { return err }
	if err := fence.Validate(); err != nil { return err }
	s.mu.Lock()
	defer s.mu.Unlock()
	previousState, previousToken, previousEpoch, previousApplied := s.state, s.token, s.epoch, s.applied
	previousOutcomes := make(map[string]bool, len(s.outcomes))
	for key, value := range s.outcomes { previousOutcomes[key] = value }
	if fence.FencingEpoch < s.epoch || (fence.FencingEpoch == s.epoch && s.token != fence.OwnershipToken) {
		return ErrHostArgumentTransactionMutationStaleFencingEpoch
	}
	epochAdvanced := fence.FencingEpoch > s.epoch
	if epochAdvanced {
		s.epoch, s.token = fence.FencingEpoch, fence.OwnershipToken
	}
	if s.outcomes[key] {
		if epochAdvanced {
			return s.commitLocked(previousState, previousToken, previousEpoch, previousApplied, previousOutcomes)
		}
		return nil
	}
	if s.state == *mutation.ExpectedAfter {
		s.outcomes[key] = true
		return s.commitLocked(previousState, previousToken, previousEpoch, previousApplied, previousOutcomes)
	}
	if s.state != *mutation.ExpectedBefore {
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	s.state = *mutation.ExpectedAfter
	s.applied++
	s.outcomes[key] = true
	return s.commitLocked(previousState, previousToken, previousEpoch, previousApplied, previousOutcomes)
}

type durableAtomicMutationTestAdapter struct {
	store *HostArgumentTransactionAtomicMutationAdapter
	token string
	epoch uint64
}

func (a *durableAtomicMutationTestAdapter) ObserveMutation(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	return a.store.ObserveMutation(ctx, request, mutation)
}
func (a *durableAtomicMutationTestAdapter) ApplyMutation(ctx context.Context, request HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) error {
	return a.store.ApplyMutationWithLease(ctx, request, mutation, a.token, a.epoch)
}

func TestAtomicMutationAdapterRestoresIdempotencyLedgerAcrossStoreReopen(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-durable-ledger-reopen")
	mutation := newBatchMutation(1, "before", "after")
	path := filepath.Join(t.TempDir(), "host-state.json")

	firstStore, err := openDurableAtomicMutationTestStore(path, *mutation.ExpectedBefore)
	if err != nil { t.Fatal(err) }
	firstAdapter, err := NewHostArgumentTransactionAtomicMutationAdapter(firstStore)
	if err != nil { t.Fatal(err) }
	if err := firstAdapter.ApplyMutationWithLease(ctx, request, mutation, "owner-one", 1); err != nil {
		t.Fatalf("first owner apply: %v", err)
	}
	if firstStore.applied != 1 { t.Fatalf("first Host side effects=%d; want 1", firstStore.applied) }

	// A fresh store and adapter instance reconstruct their state solely from
	// the Host-owned durable snapshot, rather than sharing the old Go objects.
	reopenedStore, err := openDurableAtomicMutationTestStore(path, *mutation.ExpectedBefore)
	if err != nil { t.Fatal(err) }
	reopenedAdapter, err := NewHostArgumentTransactionAtomicMutationAdapter(reopenedStore)
	if err != nil { t.Fatal(err) }
	if err := reopenedAdapter.ApplyMutationWithLease(ctx, request, mutation, "owner-two", 2); err != nil {
		t.Fatalf("successor idempotent retry after reopen: %v", err)
	}
	if reopenedStore.applied != 1 {
		t.Fatalf("reopened Host side effects=%d; want exactly one", reopenedStore.applied)
	}
	if reopenedStore.epoch != 2 || reopenedStore.token != "owner-two" {
		t.Fatalf("reopened owner=(%q,%d); want (owner-two,2)", reopenedStore.token, reopenedStore.epoch)
	}
	if reopenedStore.state != *mutation.ExpectedAfter {
		t.Fatalf("reopened Host state=%+v; want ExpectedAfter", reopenedStore.state)
	}
	if len(reopenedStore.outcomes) != 1 {
		t.Fatalf("reopened idempotency outcomes=%d; want one durable outcome", len(reopenedStore.outcomes))
	}
}


func TestAtomicMutationTestStoreRollsBackMemoryWhenDurableCommitFails(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-commit-rollback")
	mutation := newBatchMutation(1, "before", "after")
	path := filepath.Join(t.TempDir(), "host-state.json")
	store, err := openDurableAtomicMutationTestStore(path, *mutation.ExpectedBefore)
	if err != nil { t.Fatal(err) }
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
	if err != nil { t.Fatal(err) }

	store.persistErr = errors.New("injected durable commit failure")
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-one", 1); !errors.Is(err, store.persistErr) {
		t.Fatalf("Apply error=%v; want injected commit failure", err)
	}
	if store.state != *mutation.ExpectedBefore || store.token != "" || store.epoch != 0 || store.applied != 0 || len(store.outcomes) != 0 {
		t.Fatalf("failed transaction leaked in-memory changes: state=%+v token=%q epoch=%d applied=%d outcomes=%d",
			store.state, store.token, store.epoch, store.applied, len(store.outcomes))
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed initial commit left durable snapshot: stat err=%v", err)
	}

	store.persistErr = nil
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-one", 1); err != nil {
		t.Fatalf("retry after failed commit: %v", err)
	}
	if store.state != *mutation.ExpectedAfter || store.applied != 1 || len(store.outcomes) != 1 {
		t.Fatalf("successful retry state=%+v applied=%d outcomes=%d; want ExpectedAfter/1/1",
			store.state, store.applied, len(store.outcomes))
	}
	reopened, err := openDurableAtomicMutationTestStore(path, *mutation.ExpectedBefore)
	if err != nil { t.Fatal(err) }
	if reopened.state != *mutation.ExpectedAfter || reopened.applied != 1 || len(reopened.outcomes) != 1 {
		t.Fatalf("reopened snapshot state=%+v applied=%d outcomes=%d; want ExpectedAfter/1/1",
			reopened.state, reopened.applied, len(reopened.outcomes))
	}
}


func TestAtomicMutationTestStoreReconcilesAmbiguousPostRenameCommit(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-post-rename-ambiguous")
	mutation := newBatchMutation(1, "before", "after")
	path := filepath.Join(t.TempDir(), "host-state.json")
	store, err := openDurableAtomicMutationTestStore(path, *mutation.ExpectedBefore)
	if err != nil { t.Fatal(err) }
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
	if err != nil { t.Fatal(err) }

	store.persistFailAt = "after-rename"
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-one", 1); err == nil {
		t.Fatal("Apply succeeded; want directory-durability uncertainty")
	}
	// Rename published the complete snapshot. The adapter reports uncertainty,
	// but the store must reconcile memory from that authoritative snapshot.
	if store.state != *mutation.ExpectedAfter || store.applied != 1 || len(store.outcomes) != 1 {
		t.Fatalf("post-rename reconciliation state=%+v applied=%d outcomes=%d; want committed snapshot",
			store.state, store.applied, len(store.outcomes))
	}
	store.persistFailAt = ""
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-one", 1); err != nil {
		t.Fatalf("idempotent retry after ambiguous commit: %v", err)
	}
	if store.applied != 1 {
		t.Fatalf("post-rename retry duplicated Host side effect: %d", store.applied)
	}
	reopened, err := openDurableAtomicMutationTestStore(path, *mutation.ExpectedBefore)
	if err != nil { t.Fatal(err) }
	if reopened.state != *mutation.ExpectedAfter || reopened.applied != 1 || len(reopened.outcomes) != 1 {
		t.Fatalf("reopened post-rename snapshot state=%+v applied=%d outcomes=%d; want committed outcome",
			reopened.state, reopened.applied, len(reopened.outcomes))
	}
}

func TestAtomicMutationTestStoreRollsBackBeforeRenameFailure(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-pre-rename-failure")
	mutation := newBatchMutation(1, "before", "after")
	path := filepath.Join(t.TempDir(), "host-state.json")
	store, err := openDurableAtomicMutationTestStore(path, *mutation.ExpectedBefore)
	if err != nil { t.Fatal(err) }
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
	if err != nil { t.Fatal(err) }
	store.persistFailAt = "before-rename"
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-one", 1); err == nil {
		t.Fatal("Apply succeeded; wanted pre-rename failure")
	}
	if store.state != *mutation.ExpectedBefore || store.token != "" || store.epoch != 0 || store.applied != 0 || len(store.outcomes) != 0 {
		t.Fatalf("pre-rename failure leaked state: state=%+v token=%q epoch=%d applied=%d outcomes=%d",
			store.state, store.token, store.epoch, store.applied, len(store.outcomes))
	}
	store.persistFailAt = ""
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-one", 1); err != nil {
		t.Fatalf("retry after pre-rename rollback: %v", err)
	}
	if store.applied != 1 { t.Fatalf("retry side effects=%d; want 1", store.applied) }
}


func TestAtomicMutationTestStoreRollsBackBeforePublicationFailures(t *testing.T) {
	for _, stage := range []string{"after-write", "after-file-sync", "after-close", "before-rename"} {
		t.Run(stage, func(t *testing.T) {
			ctx := context.Background()
			request := newCoordinatorTestRequest(t, "atomic-adapter-prepublish-"+stage)
			mutation := newBatchMutation(1, "before", "after")
			path := filepath.Join(t.TempDir(), "host-state.json")
			store, err := openDurableAtomicMutationTestStore(path, *mutation.ExpectedBefore)
			if err != nil { t.Fatal(err) }
			adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
			if err != nil { t.Fatal(err) }
			store.persistFailAt = stage
			if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-one", 1); err == nil {
				t.Fatal("Apply succeeded; want injected pre-publication failure")
			}
			if store.state != *mutation.ExpectedBefore || store.token != "" || store.epoch != 0 || store.applied != 0 || len(store.outcomes) != 0 {
				t.Fatalf("stage %s leaked transaction state: state=%+v token=%q epoch=%d applied=%d outcomes=%d",
					stage, store.state, store.token, store.epoch, store.applied, len(store.outcomes))
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("stage %s unexpectedly published snapshot: stat err=%v", stage, err)
			}
		})
	}
}

func TestAtomicMutationTestStoreReconcilesDirectorySyncError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory sync is not used by this fixture on Windows")
	}
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-directory-sync-error")
	mutation := newBatchMutation(1, "before", "after")
	path := filepath.Join(t.TempDir(), "host-state.json")
	store, err := openDurableAtomicMutationTestStore(path, *mutation.ExpectedBefore)
	if err != nil { t.Fatal(err) }
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
	if err != nil { t.Fatal(err) }
	store.directorySyncErr = errors.New("injected directory sync error")
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-one", 1); !errors.Is(err, store.directorySyncErr) {
		t.Fatalf("Apply error=%v; want directory sync error", err)
	}
	if store.state != *mutation.ExpectedAfter || store.applied != 1 || len(store.outcomes) != 1 {
		t.Fatalf("directory-sync reconciliation state=%+v applied=%d outcomes=%d; want visible committed snapshot",
			store.state, store.applied, len(store.outcomes))
	}
	store.directorySyncErr = nil
	if err := adapter.ApplyMutationWithLease(ctx, request, mutation, "owner-one", 1); err != nil {
		t.Fatalf("retry after directory-sync uncertainty: %v", err)
	}
	if store.applied != 1 { t.Fatalf("directory-sync retry duplicated side effect: %d", store.applied) }
}


func TestAtomicMutationTestStoreDoesNotMistakeOldSnapshotForPublishedMutation(t *testing.T) {
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "atomic-adapter-existing-snapshot-prepublish-failure")
	firstMutation := newBatchMutation(1, "before", "after")
	path := filepath.Join(t.TempDir(), "host-state.json")
	store, err := openDurableAtomicMutationTestStore(path, *firstMutation.ExpectedBefore)
	if err != nil { t.Fatal(err) }
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
	if err != nil { t.Fatal(err) }
	if err := adapter.ApplyMutationWithLease(ctx, request, firstMutation, "owner-one", 1); err != nil {
		t.Fatalf("initial committed mutation: %v", err)
	}

	// Simulate a distinct next transaction whose new snapshot fails before
	// rename. The old, valid snapshot must not be mistaken for this commit.
	previousState, previousToken, previousEpoch, previousApplied := store.state, store.token, store.epoch, store.applied
	previousOutcomes := make(map[string]bool, len(store.outcomes))
	for key, value := range store.outcomes { previousOutcomes[key] = value }
	store.mu.Lock()
	store.state = HostArgumentTransactionStateCondition{}
	store.epoch = 2
	store.token = "owner-two"
	store.applied = 2
	store.outcomes["next-key"] = true
	store.persistFailAt = "before-rename"
	err = store.commitLocked(previousState, previousToken, previousEpoch, previousApplied, previousOutcomes)
	store.mu.Unlock()
	if err == nil { t.Fatal("commit succeeded; want injected pre-rename failure") }
	if store.state != previousState || store.token != previousToken || store.epoch != previousEpoch || store.applied != previousApplied || len(store.outcomes) != len(previousOutcomes) {
		t.Fatalf("old snapshot was mistaken for new publication: state=%+v token=%q epoch=%d applied=%d outcomes=%d",
			store.state, store.token, store.epoch, store.applied, len(store.outcomes))
	}
}
