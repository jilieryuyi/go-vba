//go:build !linux && !windows

package govba

import (
	"os"
	"path/filepath"
)

func openHostArgumentTransactionMutationBatchRecoveryGateAtRoot(root string, expected os.FileInfo, name string) (*os.File, error) {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return nil, err
	}
	return openHostArgumentTransactionMutationBatchRecoveryGateFile(filepath.Join(root, name))
}
