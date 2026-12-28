//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// readHostArgumentTransactionReceiptJournalFile opens Unix receipt journals
// without following a final-component symlink or blocking on a substituted
// FIFO. O_NONBLOCK is harmless for regular files; the descriptor is checked
// before any journal bytes are read.
func readHostArgumentTransactionReceiptJournalFile(path string) (data []byte, retErr error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("govba: open receipt journal without following links: %w", err)
	}
	file := os.NewFile(uintptr(fd), path)
	if file == nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("govba: wrap opened receipt journal")
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close receipt journal: %w", closeErr))
		}
	}()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect receipt journal: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: receipt journal is not a regular file")
	}
	data, err := readHostArgumentTransactionMutationReceiptFrame(file)
	if err != nil {
		return nil, fmt.Errorf("govba: read receipt journal: %w", err)
	}
	return data, nil
}
