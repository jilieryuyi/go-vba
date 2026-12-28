package govba

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"sort"
	"strconv"
	"strings"
)

var ErrHostArgumentTransactionMutationReceiptCorrupt = errors.New("govba: mutation receipt journal is corrupt")

const hostArgumentTransactionMutationReceiptJournalVersion uint32 = 1

// Receipt frames are bounded before JSON validation to prevent untrusted journal
// files from causing unbounded memory allocation.
const hostArgumentTransactionMutationReceiptMaxFrameBytes int64 = 16 << 20

func readLimitedTransactionStoreFile(reader io.Reader, maxBytes int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil { return nil, err }
	if int64(len(data)) > maxBytes { return nil, fmt.Errorf("transaction store entry exceeds %d bytes", maxBytes) }
	return data, nil
}

func readHostArgumentTransactionMutationReceiptFrame(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, hostArgumentTransactionMutationReceiptMaxFrameBytes+1))
	if err != nil {
		return nil, fmt.Errorf("govba: read receipt journal: %w", err)
	}
	if int64(len(data)) > hostArgumentTransactionMutationReceiptMaxFrameBytes {
		return nil, fmt.Errorf("%w: receipt frame exceeds %d bytes", ErrHostArgumentTransactionMutationReceiptCorrupt, hostArgumentTransactionMutationReceiptMaxFrameBytes)
	}
	return data, nil
}

// classifyHostArgumentTransactionMutationReceiptFrameReadError preserves
// operational failures while treating a missing or oversized immutable journal
// frame as corruption. In particular, root replacement and permission errors
// must remain distinguishable from malformed persisted data.
func classifyHostArgumentTransactionMutationReceiptFrameReadError(version uint64, readErr error) error {
	if errors.Is(readErr, ErrHostArgumentTransactionStoreRootUnavailable) ||
		errors.Is(readErr, ErrHostArgumentTransactionStoreRootReplaced) ||
		errors.Is(readErr, os.ErrPermission) {
		return fmt.Errorf("govba: read receipt journal version %d: %w", version, readErr)
	}
	var pathErr *os.PathError
	if errors.As(readErr, &pathErr) && !errors.Is(pathErr.Err, os.ErrNotExist) {
		return fmt.Errorf("govba: read receipt journal version %d: %w", version, readErr)
	}
	return fmt.Errorf("%w: read journal version %d: %v", ErrHostArgumentTransactionMutationReceiptCorrupt, version, readErr)
}

type FileHostArgumentTransactionMutationReceiptStore struct {
	root string
	rootIdentity os.FileInfo

	// These narrow seams make publication-boundary failures deterministic in
	// tests. Production stores leave them nil and use the OS operations below.
	publishLink   func(oldPath, newPath string) error
	syncDirectory func(root string) error
}

type hostArgumentTransactionMutationReceiptEnvelope struct {
	Version uint32 `json:"version"`
	Receipt HostArgumentTransactionMutationReceipt `json:"receipt"`
	Checksum string `json:"checksum"`
}

// OpenFileHostArgumentTransactionMutationReceiptStore opens an append-only,
// versioned receipt journal. Each transition is published with an atomic
// no-replace hard link, so independent processes cannot overwrite a receipt.
func OpenFileHostArgumentTransactionMutationReceiptStore(root string) (*FileHostArgumentTransactionMutationReceiptStore, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("%w: receipt directory is required", ErrInvalidHostArgumentTransaction)
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("govba: resolve receipt directory: %w", err)
	}
	if err := os.MkdirAll(absolute, 0700); err != nil {
		return nil, fmt.Errorf("govba: create receipt directory: %w", err)
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil { return nil, fmt.Errorf("govba: canonicalize receipt directory: %w", err) }
	rootInfo, err := os.Stat(absolute)
	if err != nil { return nil, fmt.Errorf("govba: inspect receipt directory after open: %w", err) }
	if !rootInfo.IsDir() { return nil, fmt.Errorf("govba: receipt path %q is not a directory", absolute) }
	return &FileHostArgumentTransactionMutationReceiptStore{root: absolute, rootIdentity: rootInfo}, nil
}

func (s *FileHostArgumentTransactionMutationReceiptStore) journalPrefix(request HostArgumentTransactionOperationRequest, sequence uint64) (string, error) {
	if s == nil || s.root == "" {
		return "", fmt.Errorf("%w: receipt store is required", ErrInvalidHostArgumentTransaction)
	}
	if err := s.validateRoot(); err != nil { return "", err }
	if err := request.Validate(); err != nil {
		return "", err
	}
	if sequence == 0 {
		return "", fmt.Errorf("%w: mutation sequence must be positive", ErrInvalidHostArgumentTransaction)
	}
	key := sha256.Sum256([]byte(request.DomainIdentity + "\x00" + string(request.OperationID) + "\x00" + strconv.FormatUint(sequence, 10)))
	return filepath.Join(s.root, hex.EncodeToString(key[:])), nil
}

func receiptJournalPath(prefix string, version uint64) string {
	return prefix + "." + fmt.Sprintf("%020d", version) + ".receipt"
}

func encodeHostArgumentTransactionMutationReceipt(receipt HostArgumentTransactionMutationReceipt) ([]byte, error) {
	body, err := json.Marshal(receipt)
	if err != nil {
		return nil, fmt.Errorf("govba: encode mutation receipt: %w", err)
	}
	sum := sha256.Sum256(body)
	envelope := hostArgumentTransactionMutationReceiptEnvelope{
		Version: hostArgumentTransactionMutationReceiptJournalVersion,
		Receipt: receipt,
		Checksum: hex.EncodeToString(sum[:]),
	}
	encoded, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("govba: encode mutation receipt envelope: %w", err)
	}
	return encoded, nil
}

func decodeHostArgumentTransactionMutationReceipt(data []byte, request HostArgumentTransactionOperationRequest, sequence uint64) (HostArgumentTransactionMutationReceipt, error) {
	var envelope hostArgumentTransactionMutationReceiptEnvelope
	// Match WAL snapshot strictness: duplicate and case-aliased keys are
	// ambiguous because encoding/json otherwise silently keeps the last value.
	if err := validateUniqueWALSnapshotJSONKeys(data); err != nil {
		return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: ambiguous JSON fields: %v", ErrHostArgumentTransactionMutationReceiptCorrupt, err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: decode envelope: %v", ErrHostArgumentTransactionMutationReceiptCorrupt, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: trailing envelope data", ErrHostArgumentTransactionMutationReceiptCorrupt)
	}
	if envelope.Version != hostArgumentTransactionMutationReceiptJournalVersion {
		return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: unsupported journal version %d", ErrHostArgumentTransactionMutationReceiptCorrupt, envelope.Version)
	}
	body, err := json.Marshal(envelope.Receipt)
	if err != nil {
		return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: encode receipt body: %v", ErrHostArgumentTransactionMutationReceiptCorrupt, err)
	}
	sum := sha256.Sum256(body)
	if envelope.Checksum != hex.EncodeToString(sum[:]) {
		return HostArgumentTransactionMutationReceipt{}, ErrHostArgumentTransactionMutationReceiptCorrupt
	}
	if envelope.Receipt.Sequence != sequence {
		return HostArgumentTransactionMutationReceipt{}, ErrHostArgumentTransactionMutationReceiptCorrupt
	}
	if err := ValidateHostArgumentTransactionMutationReceipt(request, envelope.Receipt); err != nil {
		return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: invalid receipt: %v", ErrHostArgumentTransactionMutationReceiptCorrupt, err)
	}
	return envelope.Receipt, nil
}

func (s *FileHostArgumentTransactionMutationReceiptStore) validateRoot() error {
	if s == nil || s.root == "" { return fmt.Errorf("%w: receipt store is required", ErrInvalidHostArgumentTransaction) }
	info, err := os.Lstat(s.root)
	if err != nil { return fmt.Errorf("%w: inspect receipt directory %q: %w", ErrHostArgumentTransactionStoreRootUnavailable, s.root, err) }
	// The store canonicalizes its root at construction. Reject a later
	// symlink/reparse-point substitution rather than following it back to the
	// original directory and treating the path as unchanged.
	if !info.IsDir() || (s.rootIdentity != nil && !os.SameFile(s.rootIdentity, info)) {
		return fmt.Errorf("%w: receipt directory %q no longer identifies the directory opened by this store", ErrHostArgumentTransactionStoreRootReplaced, s.root)
	}
	return nil
}

func (s *FileHostArgumentTransactionMutationReceiptStore) versions(prefix string) ([]uint64, error) {
	if s == nil || strings.TrimSpace(s.root) == "" {
		return nil, fmt.Errorf("%w: receipt store is required", ErrInvalidHostArgumentTransaction)
	}
	if err := s.validateRoot(); err != nil { return nil, err }
	entries, err := listHostArgumentTransactionStoreDirectory(s.root, s.rootIdentity)
	if err != nil { return nil, fmt.Errorf("govba: list receipt journal: %w", err) }
	prefixName := filepath.Base(prefix) + "."
	versions := make([]uint64, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefixName) || !strings.HasSuffix(name, ".receipt") { continue }
		base := strings.TrimSuffix(strings.TrimPrefix(name, prefixName), ".receipt")
		version, parseErr := strconv.ParseUint(base, 10, 64)
		if parseErr != nil || version == 0 {
			return nil, ErrHostArgumentTransactionMutationReceiptCorrupt
		}
		versions = append(versions, version)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i] < versions[j] })
	for i, version := range versions {
		if version != uint64(i+1) {
			return nil, fmt.Errorf("%w: receipt journal version gap", ErrHostArgumentTransactionMutationReceiptCorrupt)
		}
	}
	return versions, nil
}

func (s *FileHostArgumentTransactionMutationReceiptStore) readJournal(prefix string, request HostArgumentTransactionOperationRequest, sequence uint64) (HostArgumentTransactionMutationReceipt, uint64, error) {
	versions, err := s.versions(prefix)
	if err != nil { return HostArgumentTransactionMutationReceipt{}, 0, err }
	if len(versions) == 0 { return HostArgumentTransactionMutationReceipt{}, 0, ErrHostArgumentTransactionMutationReceiptNotFound }
	var previous HostArgumentTransactionMutationReceipt
	for i, version := range versions {
		data, readErr := readHostArgumentTransactionStoreFileLimited(s.root, s.rootIdentity, filepath.Base(receiptJournalPath(prefix, version)), hostArgumentTransactionMutationReceiptMaxFrameBytes)
		if readErr != nil {
			if rootErr := s.validateRoot(); rootErr != nil {
				return HostArgumentTransactionMutationReceipt{}, 0, rootErr
			}
			return HostArgumentTransactionMutationReceipt{}, 0, classifyHostArgumentTransactionMutationReceiptFrameReadError(version, readErr)
		}
		current, decodeErr := decodeHostArgumentTransactionMutationReceipt(data, request, sequence)
		if decodeErr != nil { return HostArgumentTransactionMutationReceipt{}, 0, decodeErr }
		if i == 0 {
			if current.State != HostArgumentTransactionMutationReceiptApplying {
				return HostArgumentTransactionMutationReceipt{}, 0, fmt.Errorf("%w: first journal state must be Applying", ErrHostArgumentTransactionMutationReceiptCorrupt)
			}
		} else if transitionErr := validateHostArgumentTransactionReceiptTransition(previous, current); transitionErr != nil {
			return HostArgumentTransactionMutationReceipt{}, 0, fmt.Errorf("%w: invalid journal transition: %v", ErrHostArgumentTransactionMutationReceiptCorrupt, transitionErr)
		}
		previous = current
	}
	return previous, versions[len(versions)-1], nil
}

func (s *FileHostArgumentTransactionMutationReceiptStore) Load(ctx context.Context, request HostArgumentTransactionOperationRequest, sequence uint64) (HostArgumentTransactionMutationReceipt, error) {
	if ctx == nil {
		return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionMutationReceipt{}, err
	}
	prefix, err := s.journalPrefix(request, sequence)
	if err != nil {
		return HostArgumentTransactionMutationReceipt{}, err
	}
	receipt, _, err := s.readJournal(prefix, request, sequence)
	if err != nil { return HostArgumentTransactionMutationReceipt{}, err }
	if err := ctx.Err(); err != nil { return HostArgumentTransactionMutationReceipt{}, err }
	return receipt, nil
}

func validateHostArgumentTransactionReceiptTransition(current, next HostArgumentTransactionMutationReceipt) error {
	if current.DomainIdentity != next.DomainIdentity || current.OperationID != next.OperationID ||
		current.Fingerprint != next.Fingerprint || current.Sequence != next.Sequence {
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	if next.RecoveryFencingEpoch < current.RecoveryFencingEpoch ||
		(current.RecoveryFencingEpoch > 0 && next.RecoveryFencingEpoch == 0) {
		return fmt.Errorf("%w: receipt fencing epoch cannot regress", ErrHostArgumentTransactionMutationReceiptConflict)
	}
	if current.State == HostArgumentTransactionMutationReceiptApplied || current.State == HostArgumentTransactionMutationReceiptConflictState {
		if sameHostArgumentTransactionMutationReceipt(current, next) {
			return nil
		}
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	if current.State != HostArgumentTransactionMutationReceiptApplying {
		return fmt.Errorf("%w: invalid previous receipt state", ErrInvalidHostArgumentTransactionState)
	}
	switch next.State {
	case HostArgumentTransactionMutationReceiptApplying,
		HostArgumentTransactionMutationReceiptApplied,
		HostArgumentTransactionMutationReceiptConflictState:
		return nil
	default:
		return fmt.Errorf("%w: invalid next receipt state", ErrInvalidHostArgumentTransactionState)
	}
}

func (s *FileHostArgumentTransactionMutationReceiptStore) Save(ctx context.Context, request HostArgumentTransactionOperationRequest, receipt HostArgumentTransactionMutationReceipt) error {
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateHostArgumentTransactionMutationReceipt(request, receipt); err != nil {
		return err
	}
	prefix, err := s.journalPrefix(request, receipt.Sequence)
	if err != nil {
		return err
	}
	current, currentVersion, readErr := s.readJournal(prefix, request, receipt.Sequence)
	var nextVersion uint64 = 1
	if readErr == nil {
		if err := validateHostArgumentTransactionReceiptTransition(current, receipt); err != nil { return err }
		if sameHostArgumentTransactionMutationReceipt(current, receipt) { return s.syncRoot() }
		nextVersion = currentVersion + 1
	} else if errors.Is(readErr, ErrHostArgumentTransactionMutationReceiptNotFound) {
		if receipt.State != HostArgumentTransactionMutationReceiptApplying {
			return fmt.Errorf("%w: first receipt state must be Applying", ErrInvalidHostArgumentTransactionState)
		}
	} else { return readErr }

	if err := ctx.Err(); err != nil {
		return err
	}
	encoded, err := encodeHostArgumentTransactionMutationReceipt(receipt)
	if err != nil {
		return err
	}
	target := receiptJournalPath(prefix, nextVersion)
	var publishErr error
	if s.publishLink == nil {
		publishErr = publishHostArgumentTransactionStoreFile(s.root, s.rootIdentity, filepath.Base(target), encoded)
	} else {
		temp, createErr := os.CreateTemp(s.root, ".govba-receipt-*.tmp")
		if createErr != nil { return fmt.Errorf("govba: create receipt temp file: %w", createErr) }
		tempName := temp.Name()
		defer os.Remove(tempName)
		if err := temp.Chmod(0600); err != nil { _ = temp.Close(); return fmt.Errorf("govba: chmod receipt: %w", err) }
		if err := writeHostArgumentTransactionStagingFile(temp, encoded); err != nil { _ = temp.Close(); return err }
		if err := temp.Sync(); err != nil { _ = temp.Close(); return fmt.Errorf("govba: sync receipt: %w", err) }
		if err := temp.Close(); err != nil { return fmt.Errorf("govba: close receipt: %w", err) }
		publishErr = s.publishLink(tempName, target)
	}
	if publishErr != nil {
		if errors.Is(publishErr, os.ErrExist) {
			existing, readErr := readHostArgumentTransactionStoreFileLimited(s.root, s.rootIdentity, filepath.Base(target), hostArgumentTransactionMutationReceiptMaxFrameBytes)
			if readErr != nil {
				if rootErr := s.validateRoot(); rootErr != nil {
					return rootErr
				}
				return classifyHostArgumentTransactionMutationReceiptFrameReadError(nextVersion, readErr)
			}
			if string(existing) == string(encoded) {
				return s.syncRoot()
			}
			return ErrHostArgumentTransactionMutationReceiptConflict
		}
		return fmt.Errorf("govba: publish mutation receipt: %w", publishErr)
	}
	// Once the link is published, complete the durability step even if the
	// caller's context is cancelled. A cancellation after publication is
	// ambiguous to the caller, so it must reload before retrying.
	if err := s.syncRoot(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

func syncHostArgumentTransactionReceiptDirectory(root string) error {
	// Keep receipt publication aligned with the shared platform-specific
	// directory-sync implementation used by the WAL and recovery lease store.
	// A successful best-effort fallback must not be advertised as directory
	// entry durability on platforms where the build does not issue directory Sync.
	return syncWALSnapshotDirectory(root)
}


// HostArgumentTransactionMutationReceiptDurability describes the guarantees
// the receipt store implementation attempts to provide. These are capability
// indicators, not promises about the behavior of a particular filesystem,
// storage controller, or virtualized environment.
type HostArgumentTransactionMutationReceiptDurability struct {
	// AtomicNoReplacePublication indicates that receipt frames are published
	// with a no-replace hard link, preventing replacement of an existing version.
	AtomicNoReplacePublication bool
	// FileContentSync indicates that staged receipt contents are synced before
	// publication.
	FileContentSync bool
	// DirectoryEntrySync indicates that the implementation attempts to sync
	// the containing directory after publication.
	DirectoryEntrySync bool
	DirectorySyncMode HostArgumentTransactionDirectorySyncMode
}

// DurabilityCapabilities reports the receipt store's implementation-level
// durability capabilities. A nil receiver reports no capabilities.
func (s *FileHostArgumentTransactionMutationReceiptStore) DurabilityCapabilities() HostArgumentTransactionMutationReceiptDurability {
	if s == nil || s.root == "" {
		return HostArgumentTransactionMutationReceiptDurability{}
	}
	return HostArgumentTransactionMutationReceiptDurability{
		AtomicNoReplacePublication: true,
		FileContentSync: true,
		DirectoryEntrySync: s.DirectorySyncSupported(),
		DirectorySyncMode: hostArgumentTransactionDirectorySyncMode(s.DirectorySyncSupported()),
	}
}

// DirectorySyncSupported reports whether this build attempts an actual
// directory fsync after publishing or retrying receipt journal entries.
// A true result means the OS-specific implementation issues a directory Sync;
// the underlying filesystem may still reject it at runtime. A false result
// means this build uses the portable best-effort no-op fallback, so successful
// Save calls do not establish power-loss durability for directory entries.
func hostArgumentTransactionReceiptDirectorySyncSupported() bool {
	return walSnapshotDirectorySyncSupported()
}

func (s *FileHostArgumentTransactionMutationReceiptStore) DirectorySyncSupported() bool {
	return s != nil && s.root != "" && hostArgumentTransactionReceiptDirectorySyncSupported()
}

func (s *FileHostArgumentTransactionMutationReceiptStore) syncRoot() error {
	if s.syncDirectory == nil {
		// Save reaches this point only after readJournal has validated the root,
		// or after the publication path has operated through a verified pinned
		// directory handle. On platforms without directory Sync support there
		// is no durability operation to perform; reopening and immediately
		// closing a Windows directory handle adds a native CloseHandle boundary
		// without strengthening the receipt publication guarantee.
		if !hostArgumentTransactionReceiptDirectorySyncSupported() {
			return nil
		}
		return syncHostArgumentTransactionStoreDirectory(s.root, s.rootIdentity)
	}
	if err := s.validateRoot(); err != nil { return err }
	return s.syncDirectory(s.root)
}
