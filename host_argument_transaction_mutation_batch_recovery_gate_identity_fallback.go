//go:build !linux && !windows

package govba

import (
	"os"
	"path/filepath"
)

func validateHostArgumentTransactionMutationBatchRecoveryGateIdentityAtRoot(root string, expected os.FileInfo, name string, locked *os.File) error {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return err
	}
	return validateHostArgumentTransactionMutationBatchRecoveryGateIdentity(filepath.Join(root, name), locked)
}
