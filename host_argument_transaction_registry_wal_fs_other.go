//go:build !linux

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

func verifyHostArgumentTransactionWALAtDirectory(_ *os.File, walPath string, walFile *os.File, knownInfo os.FileInfo) error {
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
