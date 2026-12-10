package govba

import (
	"fmt"
	"testing"
	"sync"
)

func TestHostArgumentTransactionStagingLocksAreBoundedAndStable(t *testing.T) {
	if got, want := len(hostArgumentTransactionStagingLocks), hostArgumentTransactionStagingLockStripeCount; got != want {
		t.Fatalf("lock stripe count = %d, want %d", got, want)
	}

	first := hostArgumentTransactionStagingLock("/tmp/staging/operation-a.stage")
	second := hostArgumentTransactionStagingLock("/tmp/staging/operation-a.stage")
	if first != second {
		t.Fatal("same operation path must always resolve to the same lock")
	}

	unique := make(map[*sync.Mutex]struct{})
	for i := 0; i < 4096; i++ {
		lock := hostArgumentTransactionStagingLock(fmt.Sprintf("/tmp/staging/operation-%d.stage", i))
		unique[lock] = struct{}{}
	}
	if got := len(unique); got > hostArgumentTransactionStagingLockStripeCount {
		t.Fatalf("unique locks = %d, exceeds fixed stripe count %d", got, hostArgumentTransactionStagingLockStripeCount)
	}
}
