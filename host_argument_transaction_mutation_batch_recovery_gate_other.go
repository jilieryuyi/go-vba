//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly && !windows

package govba

import (
	"fmt"
	"os"
)

func tryLockHostArgumentTransactionMutationBatchRecoveryGate(*os.File) (bool, error) {
	return false, fmt.Errorf("govba: cross-process recovery lease gates are unsupported on this platform")
}
