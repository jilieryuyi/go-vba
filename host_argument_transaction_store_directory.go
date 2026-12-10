package govba

import (
	"fmt"
	"os"
)

// openHostArgumentTransactionStoreDirectory opens the configured store root
// and verifies the opened directory against the identity captured at store
// construction. Callers must perform subsequent operations relative to this
// returned handle rather than resolving the root path again.
func openHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) (*os.File, error) {
	if root == "" { return nil, fmt.Errorf("govba: transaction store directory is required") }
	return openHostArgumentTransactionStoreDirectoryPlatform(root, expected)
}
