//go:build js || wasip1

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"
)

func readHostArgumentTransactionRecoveryLeaseMarkerFile(path string) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: recovery lease marker is not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	opened, statErr := file.Stat()
	data, readErr := io.ReadAll(io.LimitReader(file, 64*1024+1))
	closeErr := file.Close()
	if statErr != nil || readErr != nil || closeErr != nil {
		return nil, fmt.Errorf("govba: inspect recovery lease marker: %w", errors.Join(statErr, readErr, closeErr))
	}
	if !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		return nil, fmt.Errorf("govba: recovery lease marker changed during open")
	}
	if len(data) > 64*1024 {
		return nil, fmt.Errorf("govba: recovery lease marker exceeds 64 KiB")
	}
	return data, nil
}
