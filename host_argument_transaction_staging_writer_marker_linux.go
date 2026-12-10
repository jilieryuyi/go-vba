//go:build linux

package govba

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// removeHostArgumentTransactionStagingMarkerAtRoot anchors marker access to an
// opened directory descriptor. Renaming/replacing the root pathname after the
// open cannot redirect the read or unlink into a different directory.
func removeHostArgumentTransactionStagingMarkerAtRoot(root, name string, expectedRoot os.FileInfo, expectedData []byte) error {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return fmt.Errorf("govba: invalid staging marker name %q", name)
	}
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return fmt.Errorf("govba: open staging root handle: %w", err)
	}
	dir := os.NewFile(uintptr(fd), root)
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect opened staging root: %w", err)
	}
	if expectedRoot == nil || !info.IsDir() || !os.SameFile(expectedRoot, info) {
		return fmt.Errorf("govba: opened staging root identity changed; refusing marker removal")
	}

	markerFD, err := syscall.Openat(fd, name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	marker := os.NewFile(uintptr(markerFD), name)
	markerInfo, statErr := marker.Stat()
	if statErr != nil {
		_ = marker.Close()
		return fmt.Errorf("govba: inspect opened staging marker: %w", statErr)
	}
	if !markerInfo.Mode().IsRegular() {
		_ = marker.Close()
		return fmt.Errorf("govba: staging writer marker is not a regular file; refusing to remove %s", name)
	}
	current, readErr := io.ReadAll(marker)
	closeErr := marker.Close()
	if readErr != nil {
		return fmt.Errorf("govba: read marker through staging root handle: %w", readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("govba: close marker handle: %w", closeErr)
	}
	if !bytes.Equal(current, expectedData) {
		return fmt.Errorf("govba: staging writer marker changed; refusing to remove %s", name)
	}
	// Re-check the directory entry against the opened file immediately before
	// unlinkat. This detects replacement that occurred during the read phase.
	entryInfo, err := os.Lstat(filepath.Join(root, name))
	if err != nil {
		return err
	}
	if !os.SameFile(markerInfo, entryInfo) {
		return fmt.Errorf("govba: staging writer marker identity changed; refusing to remove %s", name)
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, expectedRoot); err != nil {
		return err
	}
	if err := syscall.Unlinkat(fd, name); err != nil {
		return err
	}
	if err := syscall.Fsync(fd); err != nil {
		return fmt.Errorf("govba: sync opened staging root after marker removal: %w", err)
	}
	return nil
}

// createHostArgumentTransactionStagingMarkerAtRoot creates the lease marker
// relative to a verified directory descriptor, preventing a root-path swap
// from redirecting O_EXCL creation into another directory.
func createHostArgumentTransactionStagingMarkerAtRoot(root, name string, expectedRoot os.FileInfo, perm os.FileMode) (*os.File, error) {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return nil, fmt.Errorf("govba: invalid staging marker name %q", name)
	}
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("govba: open staging root handle: %w", err)
	}
	dir := os.NewFile(uintptr(fd), root)
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect opened staging root: %w", err)
	}
	if expectedRoot == nil || !info.IsDir() || !os.SameFile(expectedRoot, info) {
		return nil, fmt.Errorf("govba: opened staging root identity changed; refusing marker creation")
	}
	markerFD, err := syscall.Openat(fd, name, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, uint32(perm.Perm()))
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(markerFD), filepath.Join(root, name)), nil
}

