package govba

import (
	"errors"
	"testing"
)

func TestOpenWALHostArgumentTransactionOperationRegistryRejectsEmptyPath(t *testing.T) {
	for _, path := range []string{"", "  "} {
		if _, err := OpenWALHostArgumentTransactionOperationRegistry(path); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
			t.Fatalf("open path %q error = %v, want invalid transaction error", path, err)
		}
	}
}
