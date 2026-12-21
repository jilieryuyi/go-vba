//go:build linux

package govba

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// writeAtomicWALSnapshotRelativeToWAL pins checkpoint publication to the
// directory that contains the currently-open WAL. The WAL entry is reopened
// relative to that directory and compared with the live descriptor before any
// temporary file is created. Renameat and fsync then operate on the same
// directory descriptor, so a later pathname replacement cannot redirect the
// snapshot publication into a different directory.
func writeAtomicWALSnapshotRelativeToWAL(directory *os.File, walPath string, walFile *os.File, snapshotPath string, data []byte) (result error) {
	if directory == nil || walFile == nil || filepath.Dir(walPath) != filepath.Dir(snapshotPath) ||
		filepath.Base(walPath) == "." || filepath.Base(walPath) == string(filepath.Separator) ||
		filepath.Base(snapshotPath) == "." || filepath.Base(snapshotPath) == string(filepath.Separator) {
		return fmt.Errorf("govba: invalid WAL checkpoint paths")
	}
	dirFD := int(directory.Fd())
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}

	var nonce [16]byte
	var tempName string
	var temp *os.File
	for attempt := 0; attempt < 100; attempt++ {
		if _, err := rand.Read(nonce[:]); err != nil {
			return fmt.Errorf("govba: generate WAL snapshot temp name: %w", err)
		}
		tempName = walSnapshotTempPatternPrefix(snapshotPath) + hex.EncodeToString(nonce[:]) + ".tmp"
		tempFD, openErr := syscall.Openat(dirFD, tempName, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
		if errors.Is(openErr, syscall.EEXIST) {
			continue
		}
		if openErr != nil {
			return fmt.Errorf("govba: create WAL snapshot temp relative to directory: %w", openErr)
		}
		temp = os.NewFile(uintptr(tempFD), tempName)
		break
	}
	if temp == nil {
		return fmt.Errorf("govba: could not allocate unique WAL snapshot temp name")
	}
	published := false
	tempClosed := false
	defer func() {
		if published {
			return
		}
		if !tempClosed {
			if err := temp.Close(); err != nil {
				result = errors.Join(result, fmt.Errorf("govba: close unpublished WAL snapshot temp: %w", err))
			}
		}
		if err := syscall.Unlinkat(dirFD, tempName); err != nil && !errors.Is(err, syscall.ENOENT) {
			result = errors.Join(result, fmt.Errorf("govba: remove unpublished WAL snapshot temp: %w", err))
		}
	}()
	if err := temp.Chmod(0600); err != nil {
		return fmt.Errorf("govba: set WAL snapshot permissions: %w", err)
	}
	if err := writeAll(temp, data); err != nil {
		return fmt.Errorf("govba: write WAL snapshot: %w", err)
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("govba: sync WAL snapshot: %w", err)
	}
	closeErr := temp.Close()
	tempClosed = true
	if closeErr != nil {
		return fmt.Errorf("govba: close WAL snapshot: %w", closeErr)
	}
	if err := syscall.Renameat(dirFD, tempName, dirFD, filepath.Base(snapshotPath)); err != nil {
		return fmt.Errorf("govba: publish WAL snapshot relative to directory: %w", err)
	}
	published = true
	if err := directory.Sync(); err != nil {
		return fmt.Errorf("govba: sync WAL checkpoint directory: %w", err)
	}
	return nil
}
