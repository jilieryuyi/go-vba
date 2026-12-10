//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package govba

import (
	"fmt"
	"os"
)

func openHostArgumentTransactionMutationBatchRecoveryGateFile(path string) (*os.File, error) {
	before, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) { return nil, err }
	if err == nil && !before.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: recovery gate is not a regular file")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil { return nil, err }
	opened, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if !opened.Mode().IsRegular() || (before != nil && !os.SameFile(before, opened)) {
		_ = file.Close()
		return nil, fmt.Errorf("govba: recovery gate changed during open")
	}
	return file, nil
}
