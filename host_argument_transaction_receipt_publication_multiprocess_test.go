package govba

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

const (
	receiptPublicationRootEnv = "GOVBA_RECEIPT_PUBLICATION_ROOT"
	receiptPublicationTokenEnv = "GOVBA_RECEIPT_PUBLICATION_TOKEN"
	receiptPublicationEpochEnv = "GOVBA_RECEIPT_PUBLICATION_EPOCH"
)

// Independent process holds the recovery gate inside the publication callback.
// The parent concurrently attempts lease release and must wait until publication
// completes, proving that the OS-backed gate—not only a process-local mutex—
// serializes publication against takeover.
func TestReceiptPublicationGateSerializesCrossProcessLeaseRelease(t *testing.T) {
	if root := os.Getenv(receiptPublicationRootEnv); root != "" {
		runReceiptPublicationGateChild(t, root)
		return
	}

	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "leases")
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "receipt-publication-cross-process-gate")
	lease, err := store.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()

	cmd := exec.Command(os.Args[0], "-test.run=^TestReceiptPublicationGateSerializesCrossProcessLeaseRelease$")
	cmd.Env = append(os.Environ(),
		receiptPublicationRootEnv+"="+root,
		receiptPublicationTokenEnv+"="+token,
		receiptPublicationEpochEnv+"="+strconv.FormatUint(epoch, 10),
	)
	stdin, err := cmd.StdinPipe()
	if err != nil { t.Fatal(err) }
	stdout, err := cmd.StdoutPipe()
	if err != nil { t.Fatal(err) }
	var output bytes.Buffer
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil { t.Fatal(err) }

	reader := bufio.NewReader(stdout)
	ready, err := reader.ReadString('\n')
	if err != nil { t.Fatalf("child did not enter publication callback: %v; stderr=%s", err, output.String()) }
	if ready != "publication-entered\n" { t.Fatalf("unexpected child handshake %q", ready) }

	releaseDone := make(chan error, 1)
	go func() { releaseDone <- lease.Release() }()
	select {
	case err := <-releaseDone:
		t.Fatalf("parent Release crossed child publication gate: %v", err)
	case <-time.After(60 * time.Millisecond):
	}
	if _, err := stdin.Write([]byte{1}); err != nil { t.Fatal(err) }
	if err := stdin.Close(); err != nil { t.Fatal(err) }
	if err := cmd.Wait(); err != nil { t.Fatalf("child failed: %v; stderr=%s", err, output.String()) }
	if err := <-releaseDone; err != nil { t.Fatalf("parent Release after child publication: %v", err) }

	successor, err := store.Acquire(ctx, request)
	if err != nil { t.Fatal(err) }
	defer successor.Release()
	got := successor.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if got != epoch+1 { t.Fatalf("successor epoch=%d; want %d", got, epoch+1) }
}

func runReceiptPublicationGateChild(t *testing.T, root string) {
	t.Helper()
	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "receipt-publication-cross-process-gate")
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatalf("open child lease store: %v", err) }
	epoch, err := strconv.ParseUint(os.Getenv(receiptPublicationEpochEnv), 10, 64)
	if err != nil { t.Fatalf("parse child epoch: %v", err) }
	token := os.Getenv(receiptPublicationTokenEnv)
	err = store.PublishReceiptWithActiveRecoveryLease(ctx, request, token, epoch, func() error {
		if _, err := fmt.Fprintln(os.Stdout, "publication-entered"); err != nil { return err }
		var release [1]byte
		if _, err := os.Stdin.Read(release[:]); err != nil { return err }
		return nil
	})
	if err != nil { t.Fatalf("child publication: %v", err) }
}
