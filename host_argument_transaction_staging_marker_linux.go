//go:build linux

package govba

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

func readHostArgumentTransactionStagingFileAtRoot(root, name string, expectedRoot os.FileInfo) ([]byte, error) {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return nil, fmt.Errorf("govba: invalid staging payload name %q", name)
	}
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("govba: open staging root handle: %w", err)
	}
	dir := os.NewFile(uintptr(fd), root)
	defer dir.Close()
	rootInfo, err := dir.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect opened staging root: %w", err)
	}
	if expectedRoot == nil || !rootInfo.IsDir() || !os.SameFile(expectedRoot, rootInfo) {
		return nil, fmt.Errorf("govba: staging store root identity changed; refusing read")
	}
	// O_NONBLOCK prevents a malicious FIFO at the deterministic payload name
	// from hanging recovery before we can inspect and reject its file type.
	fileFD, err := syscall.Openat(fd, name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fileFD), name)
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("govba: inspect opened staging payload: %w", err)
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, fmt.Errorf("govba: staging payload is not a regular file")
	}
	data, readErr := io.ReadAll(file)
	closeErr := file.Close()
	if readErr != nil {
		return nil, fmt.Errorf("govba: read staging payload through root handle: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("govba: close staging payload handle: %w", closeErr)
	}
	return data, nil
}

 
// publishHostArgumentTransactionStagingFileAtRoot performs no-replace
// publication relative to a verified directory descriptor. A concurrent
// rename of the root pathname cannot redirect the link into another directory.
func publishHostArgumentTransactionStagingFileAtRoot(root, tempName, payloadName string, expectedRoot os.FileInfo) error {
	if tempName == "" || filepath.Base(tempName) != tempName || tempName == "." || tempName == ".." ||
		payloadName == "" || filepath.Base(payloadName) != payloadName || payloadName == "." || payloadName == ".." {
		return fmt.Errorf("govba: invalid staging publication name")
	}
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return fmt.Errorf("govba: open staging root for publication: %w", err)
	}
	dir := os.NewFile(uintptr(fd), root)
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect staging root for publication: %w", err)
	}
	if expectedRoot == nil || !info.IsDir() || !os.SameFile(expectedRoot, info) {
		return fmt.Errorf("govba: staging store root identity changed; refusing publication")
	}
	oldPath, err := syscall.BytePtrFromString(tempName)
	if err != nil {
		return fmt.Errorf("govba: encode staging temp name: %w", err)
	}
	newPath, err := syscall.BytePtrFromString(payloadName)
	if err != nil {
		return fmt.Errorf("govba: encode staging payload name: %w", err)
	}
	_, _, linkErr := syscall.Syscall6(
		syscall.SYS_LINKAT,
		uintptr(fd), uintptr(unsafe.Pointer(oldPath)),
		uintptr(fd), uintptr(unsafe.Pointer(newPath)), 0, 0,
	)
	runtime.KeepAlive(oldPath)
	runtime.KeepAlive(newPath)
	if linkErr != 0 {
		return linkErr
	}
	if err := syscall.Fsync(fd); err != nil {
		return fmt.Errorf("govba: sync staging root after publication: %w", err)
	}
	return nil
}

func removeHostArgumentTransactionStagingTempAtRoot(root, name string, expectedRoot os.FileInfo) error {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return fmt.Errorf("govba: invalid staging temp name %q", name)
	}
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	dir := os.NewFile(uintptr(fd), root)
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	if expectedRoot == nil || !info.IsDir() || !os.SameFile(expectedRoot, info) {
		return fmt.Errorf("govba: staging store root identity changed; refusing temp cleanup")
	}
	if err := syscall.Unlinkat(fd, name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

 
// createHostArgumentTransactionStagingTempAtRoot creates a private temporary
// file relative to a verified directory descriptor. The returned name is
// always a single path component suitable for linkat/unlinkat.
func createHostArgumentTransactionStagingTempAtRoot(root string, expectedRoot os.FileInfo) (*os.File, string, error) {
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil { return nil, "", fmt.Errorf("govba: open staging root for temp creation: %w", err) }
	dir := os.NewFile(uintptr(fd), root)
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil { return nil, "", err }
	if expectedRoot == nil || !info.IsDir() || !os.SameFile(expectedRoot, info) {
		return nil, "", fmt.Errorf("govba: staging store root identity changed; refusing temp creation")
	}
	for attempt := 0; attempt < 100; attempt++ {
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil { return nil, "", fmt.Errorf("govba: generate staging temp name: %w", err) }
		name := fmt.Sprintf(".govba-stage-%x.tmp", nonce[:])
		fileFD, err := syscall.Openat(fd, name, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
		if err == syscall.EEXIST { continue }
		if err != nil { return nil, "", fmt.Errorf("govba: create staging temp through root handle: %w", err) }
		return os.NewFile(uintptr(fileFD), name), name, nil
	}
	return nil, "", fmt.Errorf("govba: could not allocate unique staging temp name")
}

 
// removeOrphanHostArgumentTransactionStagingTempsAtRoot removes only private
// temp entries left by a writer that has been externally verified dead. The
// caller must retain the writer marker until this function has completed.
func removeOrphanHostArgumentTransactionStagingTempsAtRoot(root string, expectedRoot os.FileInfo) error {
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil { return fmt.Errorf("govba: open staging root for orphan cleanup: %w", err) }
	dir := os.NewFile(uintptr(fd), root)
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil { return err }
	if expectedRoot == nil || !info.IsDir() || !os.SameFile(expectedRoot, info) {
		return fmt.Errorf("govba: staging root identity changed; refusing orphan cleanup")
	}
	names, err := dir.Readdirnames(-1)
	if err != nil { return fmt.Errorf("govba: enumerate staging temp entries: %w", err) }
	removed := false
	for _, name := range names {
		if !strings.HasPrefix(name, ".govba-stage-") || !strings.HasSuffix(name, ".tmp") { continue }
		if filepath.Base(name) != name { return fmt.Errorf("govba: invalid staging temp entry %q", name) }
		fileFD, openErr := syscall.Openat(fd, name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if openErr != nil { return fmt.Errorf("govba: inspect orphan staging temp %q: %w", name, openErr) }
		file := os.NewFile(uintptr(fileFD), name)
		fileInfo, statErr := file.Stat()
		closeErr := file.Close()
		if statErr != nil { return fmt.Errorf("govba: stat orphan staging temp %q: %w", name, statErr) }
		if closeErr != nil { return fmt.Errorf("govba: close orphan staging temp %q: %w", name, closeErr) }
		if !fileInfo.Mode().IsRegular() { return fmt.Errorf("govba: orphan staging temp %q is not a regular file", name) }
		entryInfo, statErr := os.Lstat(filepath.Join(root, name))
		if statErr != nil { return fmt.Errorf("govba: recheck orphan staging temp %q: %w", name, statErr) }
		if !os.SameFile(fileInfo, entryInfo) { return fmt.Errorf("govba: orphan staging temp %q changed during cleanup", name) }
		if err := syscall.Unlinkat(fd, name); err != nil { return fmt.Errorf("govba: remove orphan staging temp %q: %w", name, err) }
		removed = true
	}
	if removed {
		if err := syscall.Fsync(fd); err != nil { return fmt.Errorf("govba: sync staging root after orphan cleanup: %w", err) }
	}
	return nil
}
