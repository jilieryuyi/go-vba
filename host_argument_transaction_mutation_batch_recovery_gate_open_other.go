//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly && !windows

package govba

import (
	"errors"
	"fmt"
	"os"
)

func openHostArgumentTransactionMutationBatchRecoveryGateFile(path string) (*os.File, error) {
	for attempt := 0; attempt < 2; attempt++ {
		before, err := os.Lstat(path)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if os.IsNotExist(err) {
			// O_EXCL makes first creation race-safe: a concurrently inserted
			// symlink or other entry wins the name and is never followed.
			file, createErr := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
			if errors.Is(createErr, os.ErrExist) {
				continue
			}
			if createErr != nil {
				return nil, createErr
			}
			opened, statErr := file.Stat()
			if statErr != nil || !opened.Mode().IsRegular() {
				_ = file.Close()
				if statErr != nil { return nil, statErr }
				return nil, fmt.Errorf("govba: recovery gate is not a regular file")
			}
			return file, nil
		}
		if !before.Mode().IsRegular() {
			return nil, fmt.Errorf("govba: recovery gate is not a regular file")
		}
		file, openErr := os.OpenFile(path, os.O_RDWR, 0600)
		if openErr != nil {
			return nil, openErr
		}
		opened, statErr := file.Stat()
		if statErr != nil {
			_ = file.Close()
			return nil, statErr
		}
		if !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
			_ = file.Close()
			return nil, fmt.Errorf("govba: recovery gate changed during open")
		}
		return file, nil
	}
	return nil, fmt.Errorf("govba: recovery gate changed repeatedly during open")
}
