//go:build !linux && !windows

package govba

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func readRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, name string) ([]byte, error) {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil { return nil, err }
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil { return nil, err }
	return readHostArgumentTransactionRecoveryLeaseMarkerFile(filepath.Join(root, name))
}

// removeRecoveryEntryAtRoot performs best-effort identity and content checks
// before pathname removal. Portable APIs do not provide a descriptor-relative
// unlink primitive here, so a final check-to-remove race remains on this
// fallback; callers must keep the recovery directory trusted.
func removeRecoveryEntryAtRoot(root string, expected os.FileInfo, name string, expectedData []byte) error {
	return removeRecoveryEntryAtRootWithOpenHook(root, expected, name, expectedData, nil)
}

func removeRecoveryEntryAtRootWithOpenHook(root string, expected os.FileInfo, name string, expectedData []byte, afterLstat func() error) error {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil { return err }
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil { return err }
	path := filepath.Join(root, name)
	before, err := os.Lstat(path)
	if err != nil { return err }
	if !before.Mode().IsRegular() { return fmt.Errorf("govba: recovery entry is not a regular file") }
	if afterLstat != nil {
		if err := afterLstat(); err != nil { return fmt.Errorf("govba: after recovery entry lstat: %w", err) }
	}
	file, err := os.OpenFile(path, os.O_RDONLY|recoveryTempOpenNonblockFlag, 0)
	if err != nil { return err }
	opened, statErr := file.Stat()
	data, readErr := io.ReadAll(io.LimitReader(file, 64*1024+1))
	closeErr := file.Close()
	if statErr != nil || readErr != nil || closeErr != nil {
		return fmt.Errorf("govba: inspect recovery entry before removal: %w", errors.Join(statErr, readErr, closeErr))
	}
	if !opened.Mode().IsRegular() || !os.SameFile(before, opened) || len(data) > 64*1024 || !bytes.Equal(data, expectedData) {
		return fmt.Errorf("govba: recovery entry changed before removal")
	}
	current, err := os.Lstat(path)
	if err != nil { return err }
	if !os.SameFile(opened, current) { return fmt.Errorf("govba: recovery entry identity changed before removal") }
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil { return err }
	return os.Remove(path)
}
