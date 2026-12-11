//go:build !linux && !windows

package govba

import (
	"errors"
	"fmt"
	"os"
)

// Keep the verified directory handle open through Sync. This avoids reopening
// the configured path after identity validation on Unix targets that use the
// portable store-directory implementation.
func syncHostArgumentTransactionRecoveryLeaseDirectory(root string, expected os.FileInfo) (retErr error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return err
	}
	if walSnapshotDirectorySyncSupported() {
		if syncErr := dir.Sync(); syncErr != nil {
			retErr = fmt.Errorf("govba: sync recovery lease directory handle: %w", syncErr)
		}
	}
	if closeErr := dir.Close(); closeErr != nil {
		retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery lease directory handle: %w", closeErr))
	}
	return retErr
}
