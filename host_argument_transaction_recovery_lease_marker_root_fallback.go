//go:build !linux

package govba

import (
	"os"
	"path/filepath"
)

func readRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, name string) ([]byte, error) {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil { return nil, err }
	return readHostArgumentTransactionRecoveryLeaseMarkerFile(filepath.Join(root, name))
}

func removeRecoveryEntryAtRoot(root string, expected os.FileInfo, name string) error {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil { return err }
	if err := os.Remove(filepath.Join(root, name)); err != nil { return err }
	return syncWALSnapshotDirectory(root)
}
