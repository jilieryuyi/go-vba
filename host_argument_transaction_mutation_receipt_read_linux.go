//go:build linux

package govba

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func readHostArgumentTransactionReceiptJournalFile(path string) (data []byte, retErr error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { return nil, fmt.Errorf("govba: open receipt journal without following links: %w", err) }
	file := os.NewFile(uintptr(fd), path)
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close receipt journal: %w", closeErr))
		}
	}()
	info, err := file.Stat()
	if err != nil { return nil, fmt.Errorf("govba: inspect receipt journal: %w", err) }
	if !info.Mode().IsRegular() { return nil, fmt.Errorf("govba: receipt journal is not a regular file") }
	data, err := readHostArgumentTransactionMutationReceiptFrame(file)
	if err != nil { return nil, fmt.Errorf("govba: read receipt journal: %w", err) }
	return data, nil
}
