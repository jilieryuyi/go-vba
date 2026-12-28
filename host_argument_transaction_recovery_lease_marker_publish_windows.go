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
// publishRecoveryLeaseMarkerAtRoot creates and syncs a private marker file,
// then links it into the final name without replacement. Once that link
// succeeds, the final marker is authoritative: failure to unlink the private
// temp name is cleanup residue and must not make Acquire abandon a live lease.
// All namespace operations are relative to one verified directory handle.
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
	cleanupUnpublished := func(cause error) error {
		unlinkErr := unlinkHostArgumentTransactionStoreEntryAt(tmp)
		closeErr := tmp.Close()
		if unlinkErr != nil && !errors.Is(unlinkErr, os.ErrNotExist) {
			cause = errors.Join(cause, fmt.Errorf("govba: remove unpublished recovery lease temp: %w", unlinkErr))
		}
		if closeErr != nil {
			cause = errors.Join(cause, fmt.Errorf("govba: close unpublished recovery lease temp: %w", closeErr))
		}
		return cause
	}
	if err := writeAll(tmp, data); err != nil {
		return cleanupUnpublished(fmt.Errorf("govba: write recovery lease temp: %w", err))
	}
	if err := tmp.Sync(); err != nil {
		return cleanupUnpublished(fmt.Errorf("govba: sync recovery lease temp: %w", err))
	}
	if err := linkHostArgumentTransactionStoreEntryAt(tmp, dir, finalName); err != nil {
		return cleanupUnpublished(fmt.Errorf("govba: publish recovery lease marker without replacement: %w", err))
	}

	// The active marker is now published. An unlink failure leaves only the
	// operation-scoped private temp name; gated orphan cleanup reaps it later.
	unlinkErr := unlinkHostArgumentTransactionStoreEntryAt(tmp)
	closeErr := tmp.Close()
	if closeErr != nil {
		retErr = fmt.Errorf("govba: close published recovery lease temp handle: %w", closeErr)
	}
	// Deliberately do not return unlinkErr after publication. Acquire must
	// construct the lease object so its owner can release the authoritative
	// marker; the next gated cleanup can safely remove the leftover temp.
	_ = unlinkErr
	return retErr
}
