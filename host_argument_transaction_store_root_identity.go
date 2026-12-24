package govba

import (
	"errors"
	"fmt"
	"os"
)

var (
	ErrHostArgumentTransactionStoreRootUnavailable = errors.New("govba: transaction store root directory is unavailable")
	ErrHostArgumentTransactionStoreRootReplaced    = errors.New("govba: transaction store root directory identity changed")
)

// verifyHostArgumentTransactionStoreRoot compares the current directory entry
// with the directory identity captured when the store was opened. It performs
// filesystem I/O and is a preflight diagnostic, not a directory-handle sandbox.
func verifyHostArgumentTransactionStoreRoot(path string, opened os.FileInfo) error {
	if path == "" || opened == nil {
		return fmt.Errorf("%w: store root was not initialized", ErrInvalidHostArgumentTransaction)
	}
	current, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%w: inspect store root %q: %w", ErrHostArgumentTransactionStoreRootUnavailable, path, err)
	}
	if !current.IsDir() || !os.SameFile(opened, current) {
		return fmt.Errorf("%w: store root %q no longer names the directory opened by this store", ErrHostArgumentTransactionStoreRootReplaced, path)
	}
	return nil
}

// verifyHostArgumentTransactionStoreRootHandle compares the configured path
// with a still-open directory handle. Keeping the handle alive prevents a
// filesystem from recycling the original directory identity after rename or
// removal, which can make a stale FileInfo snapshot match a replacement.
func verifyHostArgumentTransactionStoreRootHandle(path string, handle *os.File) error {
	if path == "" || handle == nil {
		return fmt.Errorf("%w: store root identity handle is unavailable", ErrHostArgumentTransactionStoreRootUnavailable)
	}
	opened, err := handle.Stat()
	if err != nil {
		return fmt.Errorf("%w: inspect pinned store root %q: %w", ErrHostArgumentTransactionStoreRootUnavailable, path, err)
	}
	current, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%w: inspect store root %q: %w", ErrHostArgumentTransactionStoreRootUnavailable, path, err)
	}
	if !opened.IsDir() || !current.IsDir() || !os.SameFile(opened, current) {
		return fmt.Errorf("%w: store root %q no longer names the directory opened by this store", ErrHostArgumentTransactionStoreRootReplaced, path)
	}
	return nil
}

func (s *FileHostArgumentTransactionMutationReceiptStore) VerifyRootIdentity() error {
	if s == nil {
		return fmt.Errorf("%w: receipt store is required", ErrInvalidHostArgumentTransaction)
	}
	return verifyHostArgumentTransactionStoreRootHandle(s.root, s.rootHandle)
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) VerifyRootIdentity() error {
	if s == nil {
		return fmt.Errorf("%w: recovery lease store is required", ErrInvalidHostArgumentTransaction)
	}
	return verifyHostArgumentTransactionStoreRootHandle(s.root, s.rootHandle)
}

func (s *FileHostArgumentTransactionMutationBatchManifestStore) VerifyRootIdentity() error {
	if s == nil {
		return fmt.Errorf("%w: manifest store is required", ErrInvalidHostArgumentTransaction)
	}
	return verifyHostArgumentTransactionStoreRootHandle(s.root, s.rootHandle)
}

func (s *FileHostArgumentTransactionCommitEvidenceStore) VerifyRootIdentity() error {
	if s == nil {
		return fmt.Errorf("%w: commit evidence store is required", ErrInvalidHostArgumentTransaction)
	}
	return verifyHostArgumentTransactionStoreRootHandle(s.root, s.rootHandle)
}
