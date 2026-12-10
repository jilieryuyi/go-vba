//go:build !linux

package govba

import (
	"fmt"
	"os"
	"path/filepath"
)

func publishRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, tempName, finalName string, data []byte) error {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil { return err }
	tmpPath := filepath.Join(root, tempName)
	finalPath := filepath.Join(root, finalName)
	tmp, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil { return fmt.Errorf("govba: create recovery lease temp file: %w", err) }
	if err := writeAll(tmp, data); err != nil { _ = tmp.Close(); _ = os.Remove(tmpPath); return err }
	if err := tmp.Sync(); err != nil { _ = tmp.Close(); _ = os.Remove(tmpPath); return err }
	if err := tmp.Close(); err != nil { _ = os.Remove(tmpPath); return err }
	if err := os.Link(tmpPath, finalPath); err != nil { _ = os.Remove(tmpPath); return err }
	if err := os.Remove(tmpPath); err != nil { return err }
	if err := syncWALSnapshotDirectory(root); err != nil { return err }
	return nil
}
