//go:build !linux && !windows

package govba

import (
	"fmt"
	"os"
	"path/filepath"
)

func openHostArgumentTransactionWALFiles(path string) (*os.File, *os.File, error) {
	directory, err := os.Open(filepath.Dir(path))
	if err != nil { return nil, nil, err }
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil { _ = directory.Close(); return nil, nil, err }
	return directory, file, nil
}

func verifyHostArgumentTransactionWALAtDirectory(directory *os.File, walPath string, walFile *os.File, knownInfo os.FileInfo) error {
	if directory == nil {
		return fmt.Errorf("%w: WAL directory handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	pinnedDirectoryInfo, err := directory.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect pinned WAL directory: %w", err)
	}
	currentDirectoryInfo, err := os.Stat(filepath.Dir(walPath))
	if err != nil || !currentDirectoryInfo.IsDir() || !os.SameFile(pinnedDirectoryInfo, currentDirectoryInfo) {
		return fmt.Errorf("%w: WAL parent directory was replaced", ErrHostArgumentTransactionWALPathReplaced)
	}

	if walFile == nil { return fmt.Errorf("%w: WAL file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced) }
	if knownInfo == nil {
		var err error
		knownInfo, err = walFile.Stat()
		if err != nil { return err }
	}
	pathInfo, err := os.Stat(walPath)
	if err != nil {
		if os.IsNotExist(err) { return ErrHostArgumentTransactionWALPathReplaced }
		return err
	}
	if !os.SameFile(knownInfo, pathInfo) { return ErrHostArgumentTransactionWALPathReplaced }
	if err := verifyHostArgumentTransactionWALSingleLink(walFile); err != nil { return err }
	return nil
}

func readHostArgumentTransactionWALSnapshot(_ *os.File, walPath string) ([]byte, error) {
	return os.ReadFile(walPath + ".snapshot")
}

func statHostArgumentTransactionWALSnapshot(_ *os.File, walPath string) (os.FileInfo, error) {
	return os.Stat(walPath + ".snapshot")
}
func openHostArgumentTransactionWALSnapshot(_ *os.File, walPath string) (*os.File, error) {
	return os.Open(walPath + ".snapshot")
}

// Platforms without a portable link-count API retain their existing path
// identity checks; platform-specific implementations may strengthen this.
func verifyHostArgumentTransactionWALSingleLink(_ *os.File) error { return nil }
