package govba

import (
	"fmt"
	"os"
	"path/filepath"
)

// openHostArgumentTransactionStoreDirectory opens the configured store root
// and verifies the opened directory against the identity captured at store
// construction. Callers must perform subsequent operations relative to this
// returned handle rather than resolving the root path again.
func openHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) (*os.File, error) {
	if root == "" { return nil, fmt.Errorf("govba: transaction store directory is required") }
	return openHostArgumentTransactionStoreDirectoryPlatform(root, expected)
}

func validateHostArgumentTransactionStoreEntryName(name string) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return fmt.Errorf("govba: invalid transaction store entry name %q", name)
	}
	return nil
}
