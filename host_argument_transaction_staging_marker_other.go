//go:build !linux

package govba

import (
	"errors"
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

 
func publishHostArgumentTransactionStagingFileAtRoot(root, tempName, payloadName string, expectedRoot os.FileInfo) error {
	if tempName == "" || filepath.Base(tempName) != tempName || tempName == "." || tempName == ".." ||
		payloadName == "" || filepath.Base(payloadName) != payloadName || payloadName == "." || payloadName == ".." {
		return fmt.Errorf("govba: invalid staging publication name")
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, expectedRoot); err != nil {
		return err
	}
	if err := os.Link(filepath.Join(root, tempName), filepath.Join(root, payloadName)); err != nil {
		return err
	}
	return syncWALSnapshotDirectory(root)
}

func removeHostArgumentTransactionStagingTempAtRoot(root, name string, expectedRoot os.FileInfo) error {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return fmt.Errorf("govba: invalid staging temp name %q", name)
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, expectedRoot); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(root, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

 
func createHostArgumentTransactionStagingTempAtRoot(root string, expectedRoot os.FileInfo) (*os.File, string, error) {
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, expectedRoot); err != nil {
		return nil, "", err
	}
	file, err := os.CreateTemp(root, ".govba-stage-*.tmp")
	if err != nil {
		return nil, "", err
	}
	name := filepath.Base(file.Name())
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, expectedRoot); err != nil {
		_ = file.Close()
		return nil, "", errors.Join(err, removeHostArgumentTransactionStagingTempAtRoot(root, name, expectedRoot))
	}
	return file, name, nil
}
