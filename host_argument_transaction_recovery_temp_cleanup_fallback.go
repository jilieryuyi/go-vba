//go:build !linux && !windows

package govba

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func cleanupRecoveryTempsAtRoot(root string, expected os.FileInfo, prefixes []string) error {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil { return err }
	entries, err := os.ReadDir(root)
	if err != nil { return fmt.Errorf("govba: list recovery lease directory: %w", err) }
	for _, entry := range entries {
		name := entry.Name()
		matched := false
		for _, prefix := range prefixes {
			if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".tmp") { matched = true; break }
		}
		if !matched { continue }
		info, err := os.Lstat(filepath.Join(root, name))
		if err != nil { if os.IsNotExist(err) { continue }; return err }
		if !info.Mode().IsRegular() { return fmt.Errorf("govba: refusing to remove non-regular recovery temp %s", name) }
		if err := os.Remove(filepath.Join(root, name)); err != nil && !os.IsNotExist(err) { return err }
	}
	return nil
}
