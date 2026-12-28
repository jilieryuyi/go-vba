//go:build !linux && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris

package govba

import (
	"errors"
	"fmt"
	"os"
)

func readHostArgumentTransactionReceiptJournalFile(path string) (data []byte, retErr error) {
	before, err := os.Lstat(path)
	if err != nil { return nil, err }
	if !before.Mode().IsRegular() { return nil, fmt.Errorf("govba: receipt journal is not a regular file") }
	file, err := os.Open(path)
	if err != nil { return nil, err }
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close receipt journal: %w", closeErr))
		}
	}()
	opened, err := file.Stat()
	if err != nil { return nil, err }
	if !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		return nil, fmt.Errorf("govba: receipt journal changed during open")
	}
	data, err = readHostArgumentTransactionMutationReceiptFrame(file)
	if err != nil { return nil, fmt.Errorf("govba: read receipt journal: %w", err) }
	return data, nil
}
