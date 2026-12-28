//go:build linux

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

// readHostArgumentTransactionRecoveryEpochFile opens the counter without
// following a final-component symlink and without blocking on a substituted
// FIFO or device node. The descriptor is validated before any bytes are read.
func readHostArgumentTransactionRecoveryEpochFile(path string) (data []byte, retErr error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { return nil, err }
	file := os.NewFile(uintptr(fd), path)
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery epoch counter: %w", closeErr))
		}
	}()
	info, err := file.Stat()
	if err != nil { return nil, fmt.Errorf("govba: inspect recovery epoch counter: %w", err) }
	if !info.Mode().IsRegular() { return nil, fmt.Errorf("govba: recovery epoch counter is not a regular file") }
	data, err := io.ReadAll(file)
	if err != nil { return nil, fmt.Errorf("govba: read recovery epoch counter: %w", err) }
	return data, nil
}
