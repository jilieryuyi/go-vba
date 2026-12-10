//go:build !linux

package govba

import (
	"fmt"
	"io"
	"os"
)

func readHostArgumentTransactionRecoveryLeaseMarkerFile(path string) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil { return nil, err }
	if !before.Mode().IsRegular() { return nil, fmt.Errorf("govba: recovery lease marker is not a regular file") }
	file, err := os.Open(path)
	if err != nil { return nil, err }
	defer file.Close()
	opened, err := file.Stat()
	if err != nil { return nil, err }
	if !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		return nil, fmt.Errorf("govba: recovery lease marker changed during open")
	}
	data, err := io.ReadAll(file)
	if err != nil { return nil, fmt.Errorf("govba: read recovery lease marker: %w", err) }
	return data, nil
}
