//go:build !linux

package govba

import (
	"fmt"
	"os"
	"path/filepath"
)

func readHostArgumentTransactionStagingFileAtRoot(root, name string, expectedRoot os.FileInfo) ([]byte, error) {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return nil, fmt.Errorf("govba: invalid staging payload name %q", name)
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, expectedRoot); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		return nil, err
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, expectedRoot); err != nil {
		return nil, err
	}
	return data, nil
}
