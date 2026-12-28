//go:build !linux && !windows && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris

package govba

import (
	"os"
	"path/filepath"
)

// readRecoveryEpochFileAtRecoveryRoot is the conservative portable fallback.
// Platforms with native directory-relative APIs should provide a platform
// implementation; this fallback retains the existing pathname-based checks.
func readRecoveryEpochFileAtRecoveryRoot(root string, expected os.FileInfo, name string) ([]byte, error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, err
	}
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return nil, err
	}
	return readRecoveryEpochFile(filepath.Join(root, name))
}
