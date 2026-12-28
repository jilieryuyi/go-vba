//go:build !linux && !windows && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris

package govba

import (
	"os"
	"path/filepath"
)

// readRecoveryLeaseMarkerAtRoot is the pathname-based fallback for targets
// without the native Unix directory-relative implementation or Windows
// handle-relative implementation.
func readRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, name string) ([]byte, error) {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return nil, err
	}
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, err
	}
	return readHostArgumentTransactionRecoveryLeaseMarkerFile(filepath.Join(root, name))
}
