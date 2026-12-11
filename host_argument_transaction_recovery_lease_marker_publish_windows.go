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
func publishRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, tempName, finalName string, data []byte) error {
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
	defer dir.Close()

	tmp, err := createHostArgumentTransactionStoreEntryAt(dir, tempName)
	if err != nil {
		return fmt.Errorf("govba: create recovery lease temp file: %w", err)
	}
	published := false
	defer func() {
		if !published {
			_ = unlinkHostArgumentTransactionStoreEntryAt(tmp)
		}
		_ = tmp.Close()
	}()
	if err := writeAll(tmp, data); err != nil {
		return fmt.Errorf("govba: write recovery lease marker: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("govba: sync recovery lease marker: %w", err)
	}
	if err := linkHostArgumentTransactionStoreEntryAt(tmp, dir, finalName); err != nil {
		return fmt.Errorf("govba: publish recovery lease marker without replacement: %w", err)
	}
	published = true
	if err := unlinkHostArgumentTransactionStoreEntryAt(tmp); err != nil {
		return fmt.Errorf("govba: remove recovery lease temporary name: %w", err)
	}
	if err := syncWALSnapshotDirectory(root); err != nil {
		return fmt.Errorf("govba: persist recovery lease publication: %w", err)
	}
	if err := tmp.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		return fmt.Errorf("govba: close recovery lease temporary handle: %w", err)
	}
	return nil
}
