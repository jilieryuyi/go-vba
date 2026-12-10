//go:build !linux

package govba

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// Non-Linux platforms retain the identity-checked pathname implementation.
// Platform-specific directory-handle operations can replace this fallback
// without changing lease lifecycle code.
func removeHostArgumentTransactionStagingMarkerAtRoot(root, name string, expectedRoot os.FileInfo, expectedData []byte) error {
	if filepath.Base(name) != name || name == "." || name == ".." {
		return fmt.Errorf("govba: invalid staging marker name %q", name)
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, expectedRoot); err != nil {
		return err
	}
	path := filepath.Join(root, name)
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, expectedData) {
		return fmt.Errorf("govba: staging writer marker changed; refusing to remove %s", path)
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, expectedRoot); err != nil {
		return err
	}
	return os.Remove(path)
}

 
// createHostArgumentTransactionStagingMarkerAtRoot is the portable fallback.
// Linux uses openat so marker creation is anchored to an opened root handle.
func createHostArgumentTransactionStagingMarkerAtRoot(root, name string, expectedRoot os.FileInfo, perm os.FileMode) (*os.File, error) {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return nil, fmt.Errorf("govba: invalid staging marker name %q", name)
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, expectedRoot); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(root, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
}
