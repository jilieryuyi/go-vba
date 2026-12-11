//go:build windows

package govba

import (
	"errors"
	"fmt"
	"os"
)

// Windows currently advertises directory-entry sync as unsupported. Still
// open and verify the directory handle so this path never treats a replacement
// root as the store's original root. No durability claim is made here.
func syncHostArgumentTransactionRecoveryLeaseDirectory(root string, expected os.FileInfo) error {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return err
	}
	if closeErr := dir.Close(); closeErr != nil {
		return errors.Join(fmt.Errorf("govba: Windows recovery directory-entry sync is unsupported"), closeErr)
	}
	return nil
}
