package govba

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	idempotencyChildEnv = "GOVBA_IDEMPOTENCY_CHILD"
	idempotencyHostEnv = "GOVBA_IDEMPOTENCY_HOST"
	idempotencyStartEnv = "GOVBA_IDEMPOTENCY_START"
	idempotencyTokenEnv = "GOVBA_IDEMPOTENCY_TOKEN"
	idempotencyEpochEnv = "GOVBA_IDEMPOTENCY_EPOCH"
	idempotencyResultEnv = "GOVBA_IDEMPOTENCY_RESULT"
)

type idempotencyProcessHostRecord struct {
	Token string `json:"token"`
	Epoch uint64 `json:"epoch"`
	State HostArgumentTransactionStateCondition `json:"state"`
	Applied int `json:"applied"`
	Calls int `json:"calls"`
	Keys map[string]bool `json:"keys"`
}

type idempotencyProcessHostStore struct { path string }

func (s idempotencyProcessHostStore) withLock(ctx context.Context, fn func(*idempotencyProcessHostRecord) error) error {
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGate(ctx, s.path+".gate")
	if err != nil { return err }
	defer gate.Close()
	data, err := os.ReadFile(s.path)
	if err != nil { return err }
	var record idempotencyProcessHostRecord
	if err := json.Unmarshal(data, &record); err != nil { return err }
	if record.Keys == nil { record.Keys = make(map[string]bool) }
	if err := fn(&record); err != nil { return err }
	encoded, err := json.Marshal(record)
	if err != nil { return err }
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".idempotent-host-*.tmp")
	if err != nil { return err }
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil { _ = tmp.Close(); return err }
	if _, err := tmp.Write(encoded); err != nil { _ = tmp.Close(); return err }
	if err := tmp.Sync(); err != nil { _ = tmp.Close(); return err }
	if err := tmp.Close(); err != nil { return err }
	if err := os.Rename(tmpPath, s.path); err != nil { return err }
	return syncWALSnapshotDirectory(filepath.Dir(s.path))
}

func (s idempotencyProcessHostStore) ObserveMutation(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	_ HostArgumentTransactionMutation,
) (HostArgumentTransactionStateCondition, error) {
	if err := request.Validate(); err != nil { return HostArgumentTransactionStateCondition{}, err }
	var observed HostArgumentTransactionStateCondition
	err := s.withLock(ctx, func(record *idempotencyProcessHostRecord) error {
		observed = record.State
		return nil
	})
	return observed, err
}

func (s idempotencyProcessHostStore) ApplyMutationAtomically(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	key string,
	fence HostArgumentTransactionMutationFence,
) error {
	if err := request.Validate(); err != nil { return err }
	if err := validateReconciliationMutation(mutation); err != nil { return err }
	if key == "" { return errors.New("empty idempotency key") }
	if err := fence.Validate(); err != nil { return err }
	return s.withLock(ctx, func(record *idempotencyProcessHostRecord) error {
		record.Calls++
		if record.Token != fence.OwnershipToken || record.Epoch != fence.FencingEpoch {
			return ErrHostArgumentTransactionMutationStaleFencingEpoch
		}
		if record.Keys[key] { return nil }
		if record.State == *mutation.ExpectedAfter {
			record.Keys[key] = true
			return nil
		}
		if record.State != *mutation.ExpectedBefore {
			return ErrHostArgumentTransactionMutationReceiptConflict
		}
		record.State = *mutation.ExpectedAfter
		record.Applied++
		record.Keys[key] = true
		return nil
	})
}

func waitForIdempotencyProcessFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil { return }
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
}

func TestIdempotencyProcessChild(t *testing.T) {
	if os.Getenv(idempotencyChildEnv) != "1" { return }
	hostPath := os.Getenv(idempotencyHostEnv)
	startPath := os.Getenv(idempotencyStartEnv)
	resultPath := os.Getenv(idempotencyResultEnv)
	epoch, err := strconv.ParseUint(os.Getenv(idempotencyEpochEnv), 10, 64)
	if err != nil { os.Exit(101) }
	token := os.Getenv(idempotencyTokenEnv)
	waitForIdempotencyProcessFile(t, startPath)
	request := newCoordinatorTestRequest(t, "cross-process-idempotency")
	mutation := newBatchMutation(1, "before", "after")
	key, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil { os.Exit(102) }
	adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(idempotencyProcessHostStore{path:hostPath})
	if err != nil { os.Exit(103) }
	err = adapter.ApplyMutationWithLease(context.Background(), request, mutation, token, epoch)
	result := "success"
	if err != nil { result = "error:" + err.Error() }
	if err := os.WriteFile(resultPath, []byte(result+"\n"+key), 0600); err != nil { os.Exit(104) }
	if err != nil { os.Exit(105) }
	os.Exit(0)
}

func TestConcurrentCrossProcessDuplicateMutationAppliesExactlyOnce(t *testing.T) {
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "cross-process-idempotency")
	leases, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil { t.Fatal(err) }
	lease, err := leases.Acquire(context.Background(), request)
	if err != nil { t.Fatal(err) }
	defer func() { if err := lease.Release(); err != nil { t.Errorf("release lease: %v", err) } }()
	fence, err := NewHostArgumentTransactionMutationFence(lease)
	if err != nil { t.Fatal(err) }

	mutation := newBatchMutation(1, "before", "after")
	before := *mutation.ExpectedBefore
	hostPath := filepath.Join(root, "host-state.json")
	initial := idempotencyProcessHostRecord{
		Token:fence.OwnershipToken, Epoch:fence.FencingEpoch, State:before,
		Keys:make(map[string]bool),
	}
	data, err := json.Marshal(initial)
	if err != nil { t.Fatal(err) }
	if err := os.WriteFile(hostPath, data, 0600); err != nil { t.Fatal(err) }
	file, err := os.OpenFile(hostPath, os.O_WRONLY, 0)
	if err != nil { t.Fatal(err) }
	if err := file.Sync(); err != nil { _ = file.Close(); t.Fatal(err) }
	if err := file.Close(); err != nil { t.Fatal(err) }

	startPath := filepath.Join(root, "start")
	resultPaths := []string{filepath.Join(root, "result-1"), filepath.Join(root, "result-2")}
	commands := make([]*exec.Cmd, 0, 2)
	done := make([]chan error, 0, 2)
	for _, resultPath := range resultPaths {
		cmd := exec.Command(os.Args[0], "-test.run=^TestIdempotencyProcessChild$")
		cmd.Env = append(os.Environ(),
			idempotencyChildEnv+"=1",
			idempotencyHostEnv+"="+hostPath,
			idempotencyStartEnv+"="+startPath,
			idempotencyTokenEnv+"="+fence.OwnershipToken,
			idempotencyEpochEnv+"="+strconv.FormatUint(fence.FencingEpoch, 10),
			idempotencyResultEnv+"="+resultPath,
		)
		if err := cmd.Start(); err != nil { t.Fatal(err) }
		commands = append(commands, cmd)
		ch := make(chan error, 1)
		done = append(done, ch)
		go func(command *exec.Cmd, result chan error) { result <- command.Wait() }(cmd, ch)
	}
	if err := os.WriteFile(startPath, []byte("go"), 0600); err != nil { t.Fatal(err) }
	for i, ch := range done {
		select {
		case err := <-ch:
			if err != nil { t.Fatalf("child %d: %v", i+1, err) }
		case <-time.After(15 * time.Second):
			for _, cmd := range commands { _ = cmd.Process.Kill() }
			t.Fatalf("child %d did not finish", i+1)
		}
	}
	var commonKey string
	for i, resultPath := range resultPaths {
		result, err := os.ReadFile(resultPath)
		if err != nil { t.Fatal(err) }
		lines := strings.Split(strings.TrimSpace(string(result)), "\n")
		if len(lines) != 2 || lines[0] != "success" {
			t.Fatalf("child %d result=%q; want success and idempotency key", i+1, result)
		}
		if i == 0 { commonKey = lines[1] } else if lines[1] != commonKey {
			t.Fatalf("children used different idempotency keys: %q vs %q", commonKey, lines[1])
		}
	}
	var final idempotencyProcessHostRecord
	data, err = os.ReadFile(hostPath)
	if err != nil { t.Fatal(err) }
	if err := json.Unmarshal(data, &final); err != nil { t.Fatal(err) }
	if final.State != *mutation.ExpectedAfter { t.Fatalf("Host state=%+v; want ExpectedAfter", final.State) }
	if final.Applied != 1 { t.Fatalf("Host applied=%d; want exactly one side effect", final.Applied) }
	if final.Calls != 2 { t.Fatalf("Host atomic calls=%d; want both processes to reach the transaction", final.Calls) }
	if len(final.Keys) != 1 || !final.Keys[commonKey] {
		t.Fatalf("durable idempotency keys=%v; want exactly shared key %q", final.Keys, commonKey)
	}
}

