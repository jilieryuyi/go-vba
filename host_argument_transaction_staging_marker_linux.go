//go:build linux

package govba

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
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
