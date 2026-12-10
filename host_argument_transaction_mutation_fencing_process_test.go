package govba

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const (
	fencingProcessChildEnv = "GOVBA_FENCING_PROCESS_CHILD"
	fencingProcessRootEnv = "GOVBA_FENCING_PROCESS_ROOT"
	fencingProcessHostEnv = "GOVBA_FENCING_PROCESS_HOST"
	fencingProcessObservedEnv = "GOVBA_FENCING_PROCESS_OBSERVED"
	fencingProcessResumeEnv = "GOVBA_FENCING_PROCESS_RESUME"
	fencingProcessResultEnv = "GOVBA_FENCING_PROCESS_RESULT"
)

type fencingProcessHostRecord struct {
	Token string `json:"token"`
	Epoch uint64 `json:"epoch"`
	State HostArgumentTransactionStateCondition `json:"state"`
	Applied int `json:"applied"`
}

type fencingProcessHostStore struct { path string }

func (s fencingProcessHostStore) withLock(ctx context.Context, fn func(*fencingProcessHostRecord) error) error {
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGate(ctx, s.path+".gate")
	if err != nil { return err }
	defer gate.Close()
	data, err := os.ReadFile(s.path)
	if err != nil { return err }
	var record fencingProcessHostRecord
	if err := json.Unmarshal(data, &record); err != nil { return err }
	if err := fn(&record); err != nil { return err }
	encoded, err := json.Marshal(record)
	if err != nil { return err }
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".fenced-host-*.tmp")
	if err != nil { return err }
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil { _ = tmp.Close(); return err }
	if _, err := tmp.Write(encoded); err != nil { _ = tmp.Close(); return err }
	if err := tmp.Sync(); err != nil { _ = tmp.Close(); return err }
	if err := tmp.Close(); err != nil { return err }
	if err := os.Rename(tmpName, s.path); err != nil { return err }
	return syncWALSnapshotDirectory(filepath.Dir(s.path))
}

func (s fencingProcessHostStore) ObserveMutation(ctx context.Context, _ HostArgumentTransactionOperationRequest, _ HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	var state HostArgumentTransactionStateCondition
	err := s.withLock(ctx, func(record *fencingProcessHostRecord) error { state = record.State; return nil })
	return state, err
}

func (s fencingProcessHostStore) ApplyMutationWithLease(ctx context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation, token string, epoch uint64) error {
	return s.withLock(ctx, func(record *fencingProcessHostRecord) error {
		if token == "" || epoch == 0 || token != record.Token || epoch != record.Epoch {
			return ErrHostArgumentTransactionMutationStaleFencingEpoch
		}
		if record.State == *mutation.ExpectedAfter { return nil }
		if record.State != *mutation.ExpectedBefore { return ErrHostArgumentTransactionMutationReceiptConflict }
		record.State = *mutation.ExpectedAfter
		record.Applied++
		return nil
	})
}

func waitForFencingProcessFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil { return }
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for process marker %s", path)
}

func TestFencingProcessChild(t *testing.T) {
	if os.Getenv(fencingProcessChildEnv) != "1" { return }
	ctx := context.Background()
	root := os.Getenv(fencingProcessRootEnv)
	hostPath := os.Getenv(fencingProcessHostEnv)
	observedPath := os.Getenv(fencingProcessObservedEnv)
	resumePath := os.Getenv(fencingProcessResumeEnv)
	resultPath := os.Getenv(fencingProcessResultEnv)
	fail := func(code int) { os.Exit(code) }
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { fail(81) }
	request := newCoordinatorTestRequest(t, "fencing-cross-process-host-boundary")
	lease, err := leases.Acquire(ctx, request)
	if err != nil { fail(82) }
	fence, err := NewHostArgumentTransactionMutationFence(lease)
	if err != nil { fail(83) }
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	host := fencingProcessHostStore{path:hostPath}
	record := fencingProcessHostRecord{Token:fence.OwnershipToken, Epoch:fence.FencingEpoch, State:before}
	encoded, err := json.Marshal(record)
	if err != nil { fail(84) }
	if err := os.WriteFile(hostPath, encoded, 0600); err != nil { fail(85) }
	file, err := os.OpenFile(hostPath, os.O_WRONLY, 0)
	if err != nil { fail(86) }
	if err := file.Sync(); err != nil { _ = file.Close(); fail(87) }
	if err := file.Close(); err != nil { fail(88) }
	mutation := newBatchMutation(1, "before", "after")
	if _, err := host.ObserveMutation(ctx, request, mutation); err != nil { fail(89) }
	if err := os.WriteFile(observedPath, []byte("observed"), 0600); err != nil { fail(90) }
	waitForFencingProcessFile(t, resumePath)
	err = host.ApplyMutationWithLease(ctx, request, mutation, fence.OwnershipToken, fence.FencingEpoch)
	result := "success"
	if errors.Is(err, ErrHostArgumentTransactionMutationStaleFencingEpoch) { result = "stale-rejected" } else if err != nil { result = "unexpected:" + err.Error() }
	if err := os.WriteFile(resultPath, []byte(result), 0600); err != nil { fail(91) }
	_ = lease.Release()
	os.Exit(0)
}

func TestFencingRejectsResumedOldProcessAtHostWriteBoundary(t *testing.T) {
	if os.Getenv(fencingProcessChildEnv) == "1" { return }
	root := t.TempDir()
	hostPath := filepath.Join(root, "host-state.json")
	observedPath := filepath.Join(root, "observed")
	resumePath := filepath.Join(root, "resume")
	resultPath := filepath.Join(root, "result")
	cmd := exec.Command(os.Args[0], "-test.run=^TestFencingProcessChild$")
	cmd.Env = append(os.Environ(),
		fencingProcessChildEnv+"=1",
		fencingProcessRootEnv+"="+root,
		fencingProcessHostEnv+"="+hostPath,
		fencingProcessObservedEnv+"="+observedPath,
		fencingProcessResumeEnv+"="+resumePath,
		fencingProcessResultEnv+"="+resultPath,
	)
	if err := cmd.Start(); err != nil { t.Fatal(err) }
	childDone := make(chan error, 1)
	go func() { childDone <- cmd.Wait() }()
	waitForFencingProcessFile(t, observedPath)

	request := newCoordinatorTestRequest(t, "fencing-cross-process-host-boundary")
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
		leases, request, "test simulates lease reclamation while a delayed stale Host request is still pending",
	); err != nil { t.Fatal(err) }
	successor, err := leases.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	defer func() { if err := successor.Release(); err != nil { t.Errorf("release successor lease: %v", err) } }()
	fence, err := NewHostArgumentTransactionMutationFence(successor)
	if err != nil { t.Fatal(err) }
	external, _ := NewHostArgumentTransactionStateCondition(true, []byte("successor-state"))
	host := fencingProcessHostStore{path:hostPath}
	if err := host.withLock(context.Background(), func(record *fencingProcessHostRecord) error {
		record.Token, record.Epoch, record.State = fence.OwnershipToken, fence.FencingEpoch, external
		return nil
	}); err != nil { t.Fatal(err) }

	if err := os.WriteFile(resumePath, []byte("resume"), 0600); err != nil { t.Fatal(err) }
	select {
	case err := <-childDone:
		if err != nil { t.Fatalf("old worker process: %v", err) }
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("old worker process did not finish")
	}
	result, err := os.ReadFile(resultPath)
	if err != nil { t.Fatal(err) }
	if string(result) != "stale-rejected" { t.Fatalf("old worker result=%q; want stale-rejected", result) }
	var final fencingProcessHostRecord
	data, err := os.ReadFile(hostPath)
	if err != nil { t.Fatal(err) }
	if err := json.Unmarshal(data, &final); err != nil { t.Fatal(err) }
	if final.Token != fence.OwnershipToken || final.Epoch != fence.FencingEpoch || final.State != external || final.Applied != 0 {
		t.Fatalf("final Host record=%+v; successor state and fence must remain unchanged", final)
	}
}
