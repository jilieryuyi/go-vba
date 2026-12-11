//go:build windows

package govba

import (
	"errors"
	"fmt"
	"os"
)

// publishRecoveryLeaseMarkerAtRoot creates and syncs a private marker file,
// links it into the final name without replacement, then removes the temporary
// name. All namespace operations are relative to one verified directory handle.
// Cleanup and close failures are retained by the shared publication protocol.
func publishRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, tempName, finalName string, data []byte) (retErr error) {
	if err := validateHostArgumentTransactionStoreEntryName(tempName); err != nil {
		return err
	}
	if err := validateHostArgumentTransactionStoreEntryName(finalName); err != nil {
		return err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery marker directory after publication: %w", closeErr))
		}
	}()

	tmp, err := createHostArgumentTransactionStoreEntryAt(dir, tempName)
	if err != nil {
		return fmt.Errorf("govba: create recovery lease temp file: %w", err)
	}
	if err := publishHostArgumentTransactionStoreEntry(tmp, dir, finalName, data, nativeWindowsTransactionStorePublicationOps()); err != nil {
		return fmt.Errorf("govba: publish recovery lease marker without replacement: %w", err)
	}
	return nil
}
