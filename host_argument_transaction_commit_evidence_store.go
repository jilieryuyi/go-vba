package govba

import (
	"bytes"
	"sync"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrHostArgumentTransactionCommitEvidenceNotFound indicates that no durable
// Host commit evidence has been published for the requested operation.
var ErrHostArgumentTransactionCommitEvidenceNotFound = errors.New("govba: Host commit evidence not found")

// ErrHostArgumentTransactionCommitEvidenceConflict indicates that an immutable
// evidence slot already contains a different Host outcome.
var ErrHostArgumentTransactionCommitEvidenceConflict = errors.New("govba: Host commit evidence conflicts with existing evidence")

const hostArgumentTransactionCommitEvidenceEnvelopeVersion uint32 = 1

type hostArgumentTransactionCommitEvidenceEnvelope struct {
	Version  uint32                               `json:"version"`
	Evidence HostArgumentTransactionCommitEvidence `json:"evidence"`
	Checksum string                               `json:"checksum"`
}

// HostArgumentTransactionCommitEvidenceStore durably stores one immutable Host
// outcome per logical operation and fencing epoch. It is deliberately separate
// from the registry WAL: publishing evidence does not itself change Registry
// state or claim atomicity with Host publication.
type HostArgumentTransactionCommitEvidenceStore interface {
	SaveHostArgumentTransactionCommitEvidence(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutationBatchManifest, HostArgumentTransactionCommitEvidence) error
	LoadHostArgumentTransactionCommitEvidence(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutationBatchManifest, uint64) (HostArgumentTransactionCommitEvidence, error)
}

type FileHostArgumentTransactionCommitEvidenceStore struct {
	closeMu       sync.Mutex
	root          string
	rootIdentity  os.FileInfo
	rootHandle    *os.File
	publishLink   func(string, string) error
	syncDirectory func(string) error
}

func OpenFileHostArgumentTransactionCommitEvidenceStore(root string) (*FileHostArgumentTransactionCommitEvidenceStore, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("%w: commit evidence directory is required", ErrInvalidHostArgumentTransaction)
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absolute, 0700); err != nil {
		return nil, err
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil { return nil, fmt.Errorf("govba: canonicalize commit evidence directory: %w", err) }
	rootInfo, err := os.Stat(absolute)
	if err != nil { return nil, fmt.Errorf("govba: inspect commit evidence directory after open: %w", err) }
	if !rootInfo.IsDir() { return nil, fmt.Errorf("govba: commit evidence path %q is not a directory", absolute) }
	// Keep the directory itself open for the lifetime of the store. FileInfo
	// alone does not pin an inode/file ID: after RemoveAll + Mkdir a filesystem
	// may immediately recycle the old directory identity, making SameFile
	// incorrectly accept the replacement.
	rootHandle, err := openHostArgumentTransactionStoreDirectoryPlatform(absolute, rootInfo)
	if err != nil { return nil, fmt.Errorf("govba: pin commit evidence directory: %w", err) }
	handleInfo, err := rootHandle.Stat()
	if err != nil {
		_ = rootHandle.Close()
		return nil, fmt.Errorf("govba: inspect pinned commit evidence directory: %w", err)
	}
	if !handleInfo.IsDir() || !os.SameFile(rootInfo, handleInfo) {
		_ = rootHandle.Close()
		return nil, fmt.Errorf("%w: commit evidence directory changed while opening", ErrHostArgumentTransactionStoreRootReplaced)
	}
	return &FileHostArgumentTransactionCommitEvidenceStore{root: absolute, rootIdentity: handleInfo, rootHandle: rootHandle}, nil
}

// Close releases the pinned directory handle. Callers must stop concurrent
// store operations before closing; capability inspection remains available.
func (s *FileHostArgumentTransactionCommitEvidenceStore) Close() error {
	if s == nil {
		return nil
	}
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	if s.rootHandle == nil {
		return nil
	}
	handle := s.rootHandle
	s.rootHandle = nil
	return handle.Close()
}

// HostArgumentTransactionCommitEvidenceDurability reports implementation-level
// persistence capabilities of the immutable commit-evidence store.
type HostArgumentTransactionCommitEvidenceDurability struct {
	AtomicNoReplacePublication bool
	FileContentSync bool
	DirectoryEntrySync bool
	DirectorySyncMode HostArgumentTransactionDirectorySyncMode
}

// DurabilityCapabilities reports implementation capabilities, not a
// filesystem-independent power-loss guarantee.
func (s *FileHostArgumentTransactionCommitEvidenceStore) DurabilityCapabilities() HostArgumentTransactionCommitEvidenceDurability {
	if s == nil || s.root == "" {
		return HostArgumentTransactionCommitEvidenceDurability{}
	}
	return HostArgumentTransactionCommitEvidenceDurability{
		AtomicNoReplacePublication: true,
		FileContentSync: true,
		DirectoryEntrySync: hostArgumentTransactionReceiptDirectorySyncSupported(),
		DirectorySyncMode: hostArgumentTransactionDirectorySyncMode(hostArgumentTransactionReceiptDirectorySyncSupported()),
	}
}

func (s *FileHostArgumentTransactionCommitEvidenceStore) path(request HostArgumentTransactionOperationRequest, epoch uint64) (string, error) {
	if s == nil || s.root == "" || epoch == 0 {
		return "", fmt.Errorf("%w: evidence store and positive epoch are required", ErrInvalidHostArgumentTransaction)
	}
	if _, err := s.pathRootIdentity(); err != nil { return "", err }
	if err := request.Validate(); err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(request.DomainIdentity + "\x00" + string(request.OperationID) + "\x00" + fmt.Sprint(epoch)))
	return filepath.Join(s.root, hex.EncodeToString(key[:])+".evidence"), nil
}

func encodeHostArgumentTransactionCommitEvidence(evidence HostArgumentTransactionCommitEvidence) ([]byte, error) {
	body, err := json.Marshal(evidence)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	envelope := hostArgumentTransactionCommitEvidenceEnvelope{
		Version:  hostArgumentTransactionCommitEvidenceEnvelopeVersion,
		Evidence: evidence,
		Checksum: hex.EncodeToString(sum[:]),
	}
	return json.Marshal(envelope)
}

func decodeHostArgumentTransactionCommitEvidence(data []byte) (HostArgumentTransactionCommitEvidence, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var envelope hostArgumentTransactionCommitEvidenceEnvelope
	if err := decoder.Decode(&envelope); err != nil {
		return HostArgumentTransactionCommitEvidence{}, fmt.Errorf("%w: decode evidence: %v", ErrHostArgumentTransactionWALCorrupt, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return HostArgumentTransactionCommitEvidence{}, fmt.Errorf("%w: trailing evidence data", ErrHostArgumentTransactionWALCorrupt)
	}
	if envelope.Version != hostArgumentTransactionCommitEvidenceEnvelopeVersion {
		return HostArgumentTransactionCommitEvidence{}, fmt.Errorf("%w: unsupported evidence version", ErrHostArgumentTransactionWALCorrupt)
	}
	body, err := json.Marshal(envelope.Evidence)
	if err != nil {
		return HostArgumentTransactionCommitEvidence{}, err
	}
	sum := sha256.Sum256(body)
	if envelope.Checksum != hex.EncodeToString(sum[:]) {
		return HostArgumentTransactionCommitEvidence{}, fmt.Errorf("%w: evidence checksum mismatch", ErrHostArgumentTransactionWALCorrupt)
	}
	return envelope.Evidence, nil
}

func (s *FileHostArgumentTransactionCommitEvidenceStore) SaveHostArgumentTransactionCommitEvidence(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	manifest HostArgumentTransactionMutationBatchManifest,
	evidence HostArgumentTransactionCommitEvidence,
) error {
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateHostArgumentTransactionCommitEvidence(request, manifest, evidence, evidence.RecoveryFencingEpoch); err != nil {
		return err
	}
	path, err := s.path(request, evidence.RecoveryFencingEpoch)
	if err != nil {
		return err
	}
	encoded, err := encodeHostArgumentTransactionCommitEvidence(evidence)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil { return err }
	var publishErr error
	if s.publishLink == nil {
		publishErr = publishHostArgumentTransactionStoreFile(s.root, s.rootIdentity, filepath.Base(path), encoded)
	} else {
		temp, createErr := os.CreateTemp(s.root, ".govba-commit-evidence-*.tmp")
		if createErr != nil { return createErr }
		tempName := temp.Name()
		defer os.Remove(tempName)
		if err := temp.Chmod(0600); err != nil { _ = temp.Close(); return err }
		if _, err := temp.Write(encoded); err != nil { _ = temp.Close(); return err }
		if err := temp.Sync(); err != nil { _ = temp.Close(); return err }
		if err := temp.Close(); err != nil { return err }
		publishErr = s.publishLink(tempName, path)
	}
	if publishErr != nil {
		if errors.Is(publishErr, os.ErrExist) {
			existing, loadErr := s.LoadHostArgumentTransactionCommitEvidence(ctx, request, manifest, evidence.RecoveryFencingEpoch)
			if loadErr != nil {
				return loadErr
			}
			if existing == evidence {
				return s.syncRoot(ctx)
			}
			return ErrHostArgumentTransactionCommitEvidenceConflict
		}
		return publishErr
	}
	return s.syncRoot(ctx)
}

func (s *FileHostArgumentTransactionCommitEvidenceStore) LoadHostArgumentTransactionCommitEvidence(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	manifest HostArgumentTransactionMutationBatchManifest,
	epoch uint64,
) (HostArgumentTransactionCommitEvidence, error) {
	if ctx == nil {
		return HostArgumentTransactionCommitEvidence{}, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionCommitEvidence{}, err
	}
	path, err := s.path(request, epoch)
	if err != nil {
		return HostArgumentTransactionCommitEvidence{}, err
	}
	data, err := readHostArgumentTransactionStoreFile(s.root, s.rootIdentity, filepath.Base(path))
	if errors.Is(err, os.ErrNotExist) {
		return HostArgumentTransactionCommitEvidence{}, ErrHostArgumentTransactionCommitEvidenceNotFound
	}
	if err != nil {
		return HostArgumentTransactionCommitEvidence{}, err
	}
	evidence, err := decodeHostArgumentTransactionCommitEvidence(data)
	if err != nil {
		return HostArgumentTransactionCommitEvidence{}, err
	}
	if err := ValidateHostArgumentTransactionCommitEvidence(request, manifest, evidence, epoch); err != nil {
		return HostArgumentTransactionCommitEvidence{}, fmt.Errorf("%w: stored evidence binding invalid: %v", ErrHostArgumentTransactionWALCorrupt, err)
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionCommitEvidence{}, err
	}
	return evidence, nil
}

func (s *FileHostArgumentTransactionCommitEvidenceStore) pathRootIdentity() (os.FileInfo, error) {
	if s == nil || s.root == "" { return nil, fmt.Errorf("%w: evidence store is required", ErrInvalidHostArgumentTransaction) }
	if s.rootHandle == nil {
		return nil, fmt.Errorf("%w: commit evidence directory identity handle is unavailable", ErrHostArgumentTransactionStoreRootUnavailable)
	}
	pinned, err := s.rootHandle.Stat()
	if err != nil { return nil, fmt.Errorf("%w: inspect pinned commit evidence directory: %w", ErrHostArgumentTransactionStoreRootUnavailable, err) }
	current, err := os.Stat(s.root)
	if err != nil { return nil, fmt.Errorf("%w: inspect commit evidence directory %q: %w", ErrHostArgumentTransactionStoreRootUnavailable, s.root, err) }
	if !pinned.IsDir() || !current.IsDir() || !os.SameFile(pinned, current) {
		return nil, fmt.Errorf("%w: commit evidence directory %q no longer identifies the directory opened by this store", ErrHostArgumentTransactionStoreRootReplaced, s.root)
	}
	return current, nil
}

func (s *FileHostArgumentTransactionCommitEvidenceStore) syncRoot(ctx context.Context) error {
	if s.syncDirectory == nil {
		if err := syncHostArgumentTransactionStoreDirectory(s.root, s.rootIdentity); err != nil { return err }
		return ctx.Err()
	}
	if _, err := s.pathRootIdentity(); err != nil { return err }
	if err := s.syncDirectory(s.root); err != nil {
		return err
	}
	return ctx.Err()
}
