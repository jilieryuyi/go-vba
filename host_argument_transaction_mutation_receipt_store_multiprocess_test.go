package govba

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

const (
	mutationReceiptRaceRootEnv = "GOVBA_RECEIPT_RACE_ROOT"
	mutationReceiptRaceStateEnv = "GOVBA_RECEIPT_RACE_STATE"
)

// TestFileMutationReceiptStoreMultiProcessTerminalRace launches independent
// Go test processes. The children are released together after both have
// started, forcing them to compete for the same next journal version.
func TestFileMutationReceiptStoreMultiProcessTerminalRace(t *testing.T) {
	if root := os.Getenv(mutationReceiptRaceRootEnv); root != "" {
		runMutationReceiptRaceChild(t, root, os.Getenv(mutationReceiptRaceStateEnv))
		return
	}

	root := filepath.Join(t.TempDir(), "receipts")
	request := newCoordinatorTestRequest(t, "file-mutation-receipt-multiprocess-race")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	initial := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if err := store.Save(context.Background(), request, initial); err != nil {
		t.Fatal(err)
	}

	type child struct {
		cmd    *exec.Cmd
		stdin  interface{ Write([]byte) (int, error); Close() error }
		output *bytes.Buffer
	}
	children := make([]child, 0, 2)
	for _, state := range []string{"applied", "conflict"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestFileMutationReceiptStoreMultiProcessTerminalRace$")
		cmd.Env = append(os.Environ(), mutationReceiptRaceRootEnv+"="+root, mutationReceiptRaceStateEnv+"="+state)
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		output := &bytes.Buffer{}
		cmd.Stdout = output
		cmd.Stderr = output
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		children = append(children, child{cmd: cmd, stdin: stdin, output: output})
	}

	// Both processes are already running and blocked on stdin before release.
	var release sync.WaitGroup
	release.Add(len(children))
	for i := range children {
		go func(c child) {
			defer release.Done()
			_, _ = c.stdin.Write([]byte{1})
			_ = c.stdin.Close()
		}(children[i])
	}
	release.Wait()

	successes, conflicts := 0, 0
	for _, c := range children {
		err := c.cmd.Wait()
		if err == nil {
			successes++
			continue
		}
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 23 {
			conflicts++
			continue
		}
		t.Fatalf("child process failed unexpectedly: %v; output: %s", err, c.output.String())
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("multi-process terminal race: successes=%d conflicts=%d; want 1/1", successes, conflicts)
	}

	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Load(context.Background(), request, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != HostArgumentTransactionMutationReceiptApplied &&
		got.State != HostArgumentTransactionMutationReceiptConflictState {
		t.Fatalf("journal terminal state = %q; want applied or conflict", got.State)
	}
}

func runMutationReceiptRaceChild(t *testing.T, root, state string) {
	t.Helper()
	var candidateState HostArgumentTransactionMutationReceiptState
	var observed []byte
	switch state {
	case "applied":
		candidateState = HostArgumentTransactionMutationReceiptApplied
		observed = []byte("after")
	case "conflict":
		candidateState = HostArgumentTransactionMutationReceiptConflictState
		observed = []byte("external")
	default:
		os.Exit(24)
	}

	// Wait for the parent to release both independent processes.
	var gate [1]byte
	if _, err := os.Stdin.Read(gate[:]); err != nil {
		t.Fatalf("wait for race gate: %v", err)
	}

	request := newCoordinatorTestRequest(t, "file-mutation-receipt-multiprocess-race")
	condition, err := NewHostArgumentTransactionStateCondition(true, observed)
	if err != nil {
		t.Fatalf("create observed state: %v", err)
	}
	receipt := newFileReceiptForTest(t, request, candidateState, condition)
	store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatalf("open receipt store: %v", err)
	}
	err = store.Save(context.Background(), request, receipt)
	switch {
	case err == nil:
		os.Exit(0)
	case errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict):
		os.Exit(23)
	default:
		t.Fatalf("save competing receipt: %v", err)
	}
}
