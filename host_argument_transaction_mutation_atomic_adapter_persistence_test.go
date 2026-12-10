package govba

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
	snapshot := durableAtomicMutationTestSnapshot{State:s.state, Token:s.token, Epoch:s.epoch, Outcomes:s.outcomes, Applied:s.applied}
	data, err := json.Marshal(snapshot)
	if err != nil { return err }
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".host-state-*.tmp")
	if err != nil { return err }
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil { _ = tmp.Close(); return err }
	if err := tmp.Sync(); err != nil { _ = tmp.Close(); return err }
	if err := tmp.Close(); err != nil { return err }
	if err := os.Rename(name, s.path); err != nil { return err }
	if runtime.GOOS == "windows" { return nil }
	dir, err := os.Open(filepath.Dir(s.path))
	if err != nil { return err }
	syncErr := dir.Sync()
	closeErr := dir.Close()
	if syncErr != nil { return syncErr }
	return closeErr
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
	if fence.FencingEpoch < s.epoch || (fence.FencingEpoch == s.epoch && s.token != fence.OwnershipToken) {
		return ErrHostArgumentTransactionMutationStaleFencingEpoch
	}
	epochAdvanced := fence.FencingEpoch > s.epoch
	if epochAdvanced {
		s.epoch, s.token = fence.FencingEpoch, fence.OwnershipToken
	}
	if s.outcomes[key] {
		if epochAdvanced {
			return s.persistLocked()
		}
		return nil
	}
	if s.state == *mutation.ExpectedAfter {
		s.outcomes[key] = true
		return s.persistLocked()
	}
	if s.state != *mutation.ExpectedBefore {
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	s.state = *mutation.ExpectedAfter
	s.applied++
	s.outcomes[key] = true
	return s.persistLocked()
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
