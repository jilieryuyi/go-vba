//go:build linux

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

func readHostArgumentTransactionRecoveryLeaseMarkerFile(path string) (data []byte, retErr error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { return nil, err }
	file := os.NewFile(uintptr(fd), path)
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery lease marker: %w", closeErr))
		}
	}()
	info, err := file.Stat()
	if err != nil { return nil, fmt.Errorf("govba: inspect recovery lease marker: %w", err) }
	if !info.Mode().IsRegular() { return nil, fmt.Errorf("govba: recovery lease marker is not a regular file") }
	data, err := io.ReadAll(io.LimitReader(file, 64*1024+1))
	if err != nil { return nil, fmt.Errorf("govba: read recovery lease marker: %w", err) }
	if len(data) > 64*1024 { return nil, fmt.Errorf("govba: recovery lease marker exceeds 64 KiB") }
	return data, nil
}
