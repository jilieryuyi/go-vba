//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package govba

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// publishRecoveryLeaseMarkerAtRoot creates and syncs a private marker inode,
// then links it into place without replacement. Both names are resolved
// relative to one verified directory descriptor, so replacing the configured
// root pathname cannot redirect publication into another directory.
func publishRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, tempName, finalName string, data []byte) (retErr error) {
	for _, name := range []string{tempName, finalName} {
		if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
			return err
		}
	}
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return err
	}

	dir, err := os.Open(root)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery marker root directory after publication: %w", closeErr))
		}
	}()
	dirInfo, err := dir.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect opened recovery marker root before publication: %w", err)
	}
	if !dirInfo.IsDir() || !os.SameFile(expected, dirInfo) {
		return fmt.Errorf("govba: recovery marker root changed before publication")
	}

	fd, err := unix.Openat(int(dir.Fd()), tempName, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return fmt.Errorf("govba: create recovery lease temp file relative to pinned root: %w", err)
	}
	tmp := os.NewFile(uintptr(fd), tempName)
	if tmp == nil {
		_ = unix.Close(fd)
		_ = unix.Unlinkat(int(dir.Fd()), tempName, 0)
		return fmt.Errorf("govba: wrap recovery lease temp file")
	}
	published := false
	defer func() {
		_ = tmp.Close()
		if !published {
			_ = unix.Unlinkat(int(dir.Fd()), tempName, 0)
		}
	}()

	if err := writeAll(tmp, data); err != nil {
		return fmt.Errorf("govba: write recovery lease temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("govba: sync recovery lease temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("govba: close recovery lease temp file: %w", err)
	}

	if err := unix.Linkat(int(dir.Fd()), tempName, int(dir.Fd()), finalName, 0); err != nil {
		return fmt.Errorf("govba: publish recovery lease marker without replacement: %w", err)
	}
	published = true

	// Once the final hard link exists, it is authoritative. A failure to remove
	// the private temp name is cleanup residue and must not invalidate the lease.
	_ = unix.Unlinkat(int(dir.Fd()), tempName, 0)
	if walSnapshotDirectorySyncSupported() {
		if err := dir.Sync(); err != nil {
			return fmt.Errorf("govba: persist recovery lease publication: %w", err)
		}
	}
	return nil
}
