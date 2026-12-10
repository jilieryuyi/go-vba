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
func writeAtomicWALSnapshotRelativeToWAL(walPath string, walFile *os.File, snapshotPath string, data []byte) error {
	if walFile == nil || filepath.Dir(walPath) != filepath.Dir(snapshotPath) ||
		filepath.Base(walPath) == "." || filepath.Base(walPath) == string(filepath.Separator) ||
		filepath.Base(snapshotPath) == "." || filepath.Base(snapshotPath) == string(filepath.Separator) {
		return fmt.Errorf("govba: invalid WAL checkpoint paths")
	}
	dirPath := filepath.Dir(walPath)
	dirFD, err := syscall.Open(dirPath, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return fmt.Errorf("govba: open WAL checkpoint directory: %w", err)
	}
	dir := os.NewFile(uintptr(dirFD), dirPath)
	defer dir.Close()

	walFD, err := syscall.Openat(dirFD, filepath.Base(walPath), syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("%w: reopen WAL relative to checkpoint directory: %v", ErrHostArgumentTransactionWALPathReplaced, err)
	}
	openedWAL := os.NewFile(uintptr(walFD), walPath)
	openedInfo, statErr := openedWAL.Stat()
	closeErr := openedWAL.Close()
	if statErr != nil {
		return fmt.Errorf("govba: inspect WAL relative to checkpoint directory: %w", statErr)
	}
	if closeErr != nil {
		return fmt.Errorf("govba: close WAL identity handle: %w", closeErr)
	}
	liveInfo, err := walFile.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect open WAL before checkpoint: %w", err)
	}
	if !openedInfo.Mode().IsRegular() || !os.SameFile(liveInfo, openedInfo) {
		return ErrHostArgumentTransactionWALPathReplaced
	}

	var nonce [16]byte
	var tempName string
	var temp *os.File
	for attempt := 0; attempt < 100; attempt++ {
		if _, err := rand.Read(nonce[:]); err != nil {
			return fmt.Errorf("govba: generate WAL snapshot temp name: %w", err)
		}
		tempName = fmt.Sprintf(".wal-snapshot-%x.tmp", nonce[:])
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
	defer func() {
		if !published {
			_ = temp.Close()
			_ = syscall.Unlinkat(dirFD, tempName)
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
	if err := temp.Close(); err != nil {
		return fmt.Errorf("govba: close WAL snapshot: %w", err)
	}
	if err := syscall.Renameat(dirFD, tempName, dirFD, filepath.Base(snapshotPath)); err != nil {
		return fmt.Errorf("govba: publish WAL snapshot relative to directory: %w", err)
	}
	published = true
	if err := dir.Sync(); err != nil {
		return fmt.Errorf("govba: sync WAL checkpoint directory: %w", err)
	}
	return nil
}
