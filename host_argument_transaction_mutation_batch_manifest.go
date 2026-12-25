package govba

import (
	"context"
	"sync"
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

const hostArgumentTransactionMutationBatchManifestEnvelopeVersion uint32 = 1

type hostArgumentTransactionMutationBatchManifestEnvelope struct {
	Version uint32 `json:"version"`
	Manifest HostArgumentTransactionMutationBatchManifest `json:"manifest"`
	Checksum string `json:"checksum"`
}

type HostArgumentTransactionMutationBatchManifest struct {
	DomainIdentity string
	OperationID string
	Fingerprint string
	MutationDigest string
	Sequences []uint64
}

var (
	ErrHostArgumentTransactionMutationBatchManifestNotFound = errors.New("govba: mutation batch manifest not found")
	ErrHostArgumentTransactionMutationBatchManifestConflict = errors.New("govba: mutation batch manifest conflicts with existing manifest")
	ErrHostArgumentTransactionMutationBatchManifestCorrupt = errors.New("govba: mutation batch manifest is corrupt")
)

type HostArgumentTransactionMutationBatchManifestStore interface {
	LoadBatchManifest(context.Context, HostArgumentTransactionOperationRequest) (HostArgumentTransactionMutationBatchManifest, error)
	SaveBatchManifest(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutationBatchManifest) error
}

func NewHostArgumentTransactionMutationBatchManifest(request HostArgumentTransactionOperationRequest, mutations []HostArgumentTransactionMutation) (HostArgumentTransactionMutationBatchManifest, error) {
	if err := request.Validate(); err != nil { return HostArgumentTransactionMutationBatchManifest{}, err }
	if err := validateHostArgumentTransactionMutationBatch(mutations); err != nil { return HostArgumentTransactionMutationBatchManifest{}, err }
	encoded, err := json.Marshal(mutations)
	if err != nil { return HostArgumentTransactionMutationBatchManifest{}, err }
	digest := sha256.Sum256(encoded)
	sequences := make([]uint64, len(mutations))
	for i := range mutations { sequences[i] = mutations[i].Sequence }
	return HostArgumentTransactionMutationBatchManifest{request.DomainIdentity,string(request.OperationID),request.Fingerprint,hex.EncodeToString(digest[:]),sequences}, nil
}

func (m HostArgumentTransactionMutationBatchManifest) Validate(request HostArgumentTransactionOperationRequest) error {
	if err := request.Validate(); err != nil { return err }
	if m.DomainIdentity != request.DomainIdentity || m.OperationID != string(request.OperationID) || m.Fingerprint != request.Fingerprint || len(m.Sequences) == 0 {
		return fmt.Errorf("%w: manifest identity or sequence list is invalid", ErrHostArgumentTransactionMutationBatchManifestConflict)
	}
	digest, err := hex.DecodeString(m.MutationDigest)
	if err != nil || len(digest) != sha256.Size { return fmt.Errorf("%w: invalid mutation digest", ErrHostArgumentTransactionMutationBatchManifestConflict) }
	for i, sequence := range m.Sequences {
		if sequence == 0 || (i > 0 && sequence <= m.Sequences[i-1]) { return fmt.Errorf("%w: manifest sequences must be positive and strictly increasing", ErrHostArgumentTransactionMutationBatchManifestConflict) }
	}
	return nil
}

func (m HostArgumentTransactionMutationBatchManifest) Verify(request HostArgumentTransactionOperationRequest, mutations []HostArgumentTransactionMutation) error {
	if err := m.Validate(request); err != nil { return err }
	candidate, err := NewHostArgumentTransactionMutationBatchManifest(request, mutations)
	if err != nil { return err }
	if candidate.MutationDigest != m.MutationDigest || len(candidate.Sequences) != len(m.Sequences) { return ErrHostArgumentTransactionMutationBatchManifestConflict }
	for i := range candidate.Sequences { if candidate.Sequences[i] != m.Sequences[i] { return ErrHostArgumentTransactionMutationBatchManifestConflict } }
	return nil
}

type FileHostArgumentTransactionMutationBatchManifestStore struct {
	closeMu sync.Mutex
	root string
	rootIdentity os.FileInfo
	rootHandle *os.File
	publishLink func(oldPath, newPath string) error
	syncDirectory func(root string) error
}

func OpenFileHostArgumentTransactionMutationBatchManifestStore(root string) (*FileHostArgumentTransactionMutationBatchManifestStore, error) {
	root = strings.TrimSpace(root)
	if root == "" { return nil, fmt.Errorf("%w: manifest directory is required", ErrInvalidHostArgumentTransaction) }
	absolute, err := filepath.Abs(root)
	if err != nil { return nil, err }
	if err := os.MkdirAll(absolute, 0700); err != nil { return nil, err }
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil { return nil, fmt.Errorf("govba: canonicalize mutation batch manifest directory: %w", err) }
	rootInfo, err := os.Stat(absolute)
	if err != nil { return nil, fmt.Errorf("govba: inspect mutation batch manifest directory after open: %w", err) }
	if !rootInfo.IsDir() { return nil, fmt.Errorf("govba: mutation batch manifest path %q is not a directory", absolute) }
	// Pin the original directory identity. A FileInfo snapshot alone does not
	// keep the underlying file ID alive; after RemoveAll + Mkdir, some
	// filesystems may recycle that ID and SameFile can accept the replacement.
	rootHandle, err := openHostArgumentTransactionStoreDirectoryPlatform(absolute, rootInfo)
	if err != nil { return nil, fmt.Errorf("govba: pin mutation batch manifest directory: %w", err) }
	handleInfo, err := rootHandle.Stat()
	if err != nil {
		_ = rootHandle.Close()
		return nil, fmt.Errorf("govba: inspect pinned mutation batch manifest directory: %w", err)
	}
	if !handleInfo.IsDir() || !os.SameFile(rootInfo, handleInfo) {
		_ = rootHandle.Close()
		return nil, fmt.Errorf("%w: mutation batch manifest directory changed while opening", ErrHostArgumentTransactionStoreRootReplaced)
	}
	return &FileHostArgumentTransactionMutationBatchManifestStore{root:absolute, rootIdentity:handleInfo, rootHandle:rootHandle}, nil
}

// Close releases the pinned directory handle. Callers must stop concurrent
// store operations before closing; capability inspection remains available.
func (s *FileHostArgumentTransactionMutationBatchManifestStore) Close() error {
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

// HostArgumentTransactionMutationBatchManifestDurability reports
// implementation-level persistence capabilities of the immutable manifest store.
type HostArgumentTransactionMutationBatchManifestDurability struct {
	AtomicNoReplacePublication bool
	FileContentSync bool
	DirectoryEntrySync bool
	DirectorySyncMode HostArgumentTransactionDirectorySyncMode
}

// DurabilityCapabilities reports implementation capabilities, not a
// filesystem-independent power-loss guarantee.
func (s *FileHostArgumentTransactionMutationBatchManifestStore) DurabilityCapabilities() HostArgumentTransactionMutationBatchManifestDurability {
	if s == nil || s.root == "" {
		return HostArgumentTransactionMutationBatchManifestDurability{}
	}
	return HostArgumentTransactionMutationBatchManifestDurability{
		AtomicNoReplacePublication: true,
		FileContentSync: true,
		DirectoryEntrySync: hostArgumentTransactionReceiptDirectorySyncSupported(),
		DirectorySyncMode: hostArgumentTransactionDirectorySyncMode(hostArgumentTransactionReceiptDirectorySyncSupported()),
	}
}

func (s *FileHostArgumentTransactionMutationBatchManifestStore) path(request HostArgumentTransactionOperationRequest) (string,error) {
	if s == nil || s.root == "" { return "", fmt.Errorf("%w: manifest store is required", ErrInvalidHostArgumentTransaction) }
	if err := request.Validate(); err != nil { return "",err }
	if err := s.validateRootIdentity(); err != nil { return "", err }
	key := sha256.Sum256([]byte(request.DomainIdentity + "\x00" + string(request.OperationID)))
	return filepath.Join(s.root, hex.EncodeToString(key[:])+".manifest"),nil
}

func (s *FileHostArgumentTransactionMutationBatchManifestStore) LoadBatchManifest(ctx context.Context, request HostArgumentTransactionOperationRequest) (HostArgumentTransactionMutationBatchManifest,error) {
	if ctx == nil { return HostArgumentTransactionMutationBatchManifest{},fmt.Errorf("%w: context is required",ErrInvalidHostArgumentTransaction) }
	if err := ctx.Err(); err != nil { return HostArgumentTransactionMutationBatchManifest{},err }
	path,err := s.path(request); if err != nil { return HostArgumentTransactionMutationBatchManifest{},err }
	data,err := readHostArgumentTransactionStoreFile(s.root, s.rootIdentity, filepath.Base(path))
	if errors.Is(err,os.ErrNotExist) { return HostArgumentTransactionMutationBatchManifest{},ErrHostArgumentTransactionMutationBatchManifestNotFound }
	if err != nil { return HostArgumentTransactionMutationBatchManifest{},err }
	manifest, decodeErr := decodeHostArgumentTransactionMutationBatchManifest(data, request)
	if decodeErr != nil { return HostArgumentTransactionMutationBatchManifest{}, decodeErr }
	if err:=ctx.Err(); err!=nil { return HostArgumentTransactionMutationBatchManifest{},err }
	return manifest,nil
}

func (s *FileHostArgumentTransactionMutationBatchManifestStore) SaveBatchManifest(ctx context.Context, request HostArgumentTransactionOperationRequest, manifest HostArgumentTransactionMutationBatchManifest) error {
	if ctx == nil { return fmt.Errorf("%w: context is required",ErrInvalidHostArgumentTransaction) }
	if err:=ctx.Err(); err!=nil { return err }
	if err:=manifest.Validate(request); err!=nil { return err }
	path,err:=s.path(request); if err!=nil { return err }
	encoded,err:=encodeHostArgumentTransactionMutationBatchManifest(manifest); if err!=nil { return err }
	if err:=ctx.Err(); err!=nil { return err }
	var publishErr error
	if s.publishLink == nil {
		publishErr = publishHostArgumentTransactionStoreFile(s.root, s.rootIdentity, filepath.Base(path), encoded)
	} else {
		temp,createErr:=os.CreateTemp(s.root,".govba-batch-manifest-*.tmp"); if createErr!=nil { return createErr }
		tempName:=temp.Name()
		defer os.Remove(tempName)
		if err:=temp.Chmod(0600); err!=nil { _=temp.Close(); return err }
		if _,err:=temp.Write(encoded); err!=nil { _=temp.Close(); return err }
		if err:=temp.Sync(); err!=nil { _=temp.Close(); return err }
		if err:=temp.Close(); err!=nil { return err }
		publishErr = s.publishLink(tempName,path)
	}
	if publishErr != nil {
		if errors.Is(publishErr,os.ErrExist) {
			existing,readErr:=s.LoadBatchManifest(ctx,request)
			if readErr!=nil { return readErr }
			if sameHostArgumentTransactionMutationBatchManifest(existing,manifest) { return s.syncRootContext(ctx) }
			return ErrHostArgumentTransactionMutationBatchManifestConflict
		}
		return publishErr
	}
	return s.syncRootContext(ctx)
}

func (s *FileHostArgumentTransactionMutationBatchManifestStore) syncRootContext(ctx context.Context) error {
	if err := s.syncRoot(); err != nil { return err }
	return ctx.Err()
}

func (s *FileHostArgumentTransactionMutationBatchManifestStore) validateRootIdentity() error {
	if s == nil || s.root == "" { return fmt.Errorf("%w: manifest store is required", ErrInvalidHostArgumentTransaction) }
	if s.rootHandle == nil {
		return fmt.Errorf("%w: mutation batch manifest directory identity handle is unavailable", ErrHostArgumentTransactionStoreRootUnavailable)
	}
	pinned, err := s.rootHandle.Stat()
	if err != nil { return fmt.Errorf("%w: inspect pinned mutation batch manifest directory: %w", ErrHostArgumentTransactionStoreRootUnavailable, err) }
	current, err := os.Stat(s.root)
	if err != nil { return fmt.Errorf("%w: inspect mutation batch manifest directory %q: %w", ErrHostArgumentTransactionStoreRootUnavailable, s.root, err) }
	if !pinned.IsDir() || !current.IsDir() || !os.SameFile(pinned, current) {
		return fmt.Errorf("%w: mutation batch manifest directory %q no longer identifies the directory opened by this store", ErrHostArgumentTransactionStoreRootReplaced, s.root)
	}
	return nil
}

func (s *FileHostArgumentTransactionMutationBatchManifestStore) syncRoot() error {
	if s.syncDirectory == nil {
		return syncHostArgumentTransactionStoreDirectory(s.root, s.rootIdentity)
	}
	if err := s.validateRootIdentity(); err != nil { return err }
	return s.syncDirectory(s.root)
}

func sameHostArgumentTransactionMutationBatchManifest(a,b HostArgumentTransactionMutationBatchManifest) bool {
	if a.DomainIdentity!=b.DomainIdentity || a.OperationID!=b.OperationID || a.Fingerprint!=b.Fingerprint || a.MutationDigest!=b.MutationDigest || len(a.Sequences)!=len(b.Sequences) { return false }
	for i:=range a.Sequences { if a.Sequences[i]!=b.Sequences[i] { return false } }
	return true
}


func encodeHostArgumentTransactionMutationBatchManifest(manifest HostArgumentTransactionMutationBatchManifest) ([]byte, error) {
	body, err := json.Marshal(manifest)
	if err != nil { return nil, err }
	sum := sha256.Sum256(body)
	envelope := hostArgumentTransactionMutationBatchManifestEnvelope{Version: hostArgumentTransactionMutationBatchManifestEnvelopeVersion, Manifest: manifest, Checksum: hex.EncodeToString(sum[:])}
	return json.Marshal(envelope)
}

func decodeHostArgumentTransactionMutationBatchManifest(data []byte, request HostArgumentTransactionOperationRequest) (HostArgumentTransactionMutationBatchManifest, error) {
	var envelope hostArgumentTransactionMutationBatchManifestEnvelope
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil { return HostArgumentTransactionMutationBatchManifest{}, fmt.Errorf("%w: decode envelope: %v", ErrHostArgumentTransactionMutationBatchManifestCorrupt, err) }
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF { return HostArgumentTransactionMutationBatchManifest{}, fmt.Errorf("%w: trailing envelope data", ErrHostArgumentTransactionMutationBatchManifestCorrupt) }
	if envelope.Version != hostArgumentTransactionMutationBatchManifestEnvelopeVersion { return HostArgumentTransactionMutationBatchManifest{}, fmt.Errorf("%w: unsupported envelope version %d", ErrHostArgumentTransactionMutationBatchManifestCorrupt, envelope.Version) }
	body, err := json.Marshal(envelope.Manifest)
	if err != nil { return HostArgumentTransactionMutationBatchManifest{}, fmt.Errorf("%w: encode manifest body: %v", ErrHostArgumentTransactionMutationBatchManifestCorrupt, err) }
	sum := sha256.Sum256(body)
	if envelope.Checksum != hex.EncodeToString(sum[:]) { return HostArgumentTransactionMutationBatchManifest{}, ErrHostArgumentTransactionMutationBatchManifestCorrupt }
	if err := envelope.Manifest.Validate(request); err != nil { return HostArgumentTransactionMutationBatchManifest{}, fmt.Errorf("%w: invalid manifest: %v", ErrHostArgumentTransactionMutationBatchManifestCorrupt, err) }
	return envelope.Manifest, nil
}

// HostArgumentTransactionMutationBatchStatus is derived from the immutable
// manifest and durable per-mutation receipts; it does not imply cross-mutation
// atomic rollback.
type HostArgumentTransactionMutationBatchStatus string

const (
	HostArgumentTransactionMutationBatchIncomplete HostArgumentTransactionMutationBatchStatus = "incomplete"
	HostArgumentTransactionMutationBatchApplying HostArgumentTransactionMutationBatchStatus = "applying"
	HostArgumentTransactionMutationBatchApplied HostArgumentTransactionMutationBatchStatus = "applied"
	HostArgumentTransactionMutationBatchConflict HostArgumentTransactionMutationBatchStatus = "conflict"
)

type HostArgumentTransactionMutationBatchProgress struct {
	Status HostArgumentTransactionMutationBatchStatus
	Total int
	Applied int
	Applying int
	Conflicts int
	Missing int
	Receipts []HostArgumentTransactionMutationReceipt
}

// LookupHostArgumentTransactionMutationBatchProgress is read-only. Missing
// receipts are not started; Applying receipts require fresh Host observation.
func LookupHostArgumentTransactionMutationBatchProgress(ctx context.Context, manifestStore HostArgumentTransactionMutationBatchManifestStore, receiptStore HostArgumentTransactionMutationReceiptStore, request HostArgumentTransactionOperationRequest) (HostArgumentTransactionMutationBatchProgress, error) {
	if ctx == nil || isNilInterface(manifestStore) || isNilInterface(receiptStore) { return HostArgumentTransactionMutationBatchProgress{}, fmt.Errorf("%w: context and manifest/receipt stores are required", ErrInvalidHostArgumentTransaction) }
	// Honor cancellation before invoking caller-supplied stores. In particular,
	// a custom store may perform I/O even when it eventually returns ctx.Err().
	if err := ctx.Err(); err != nil { return HostArgumentTransactionMutationBatchProgress{}, err }
	manifest, err := manifestStore.LoadBatchManifest(ctx, request)
	if err != nil { return HostArgumentTransactionMutationBatchProgress{}, err }
	if err := ctx.Err(); err != nil { return HostArgumentTransactionMutationBatchProgress{}, err }
	if err := manifest.Validate(request); err != nil { return HostArgumentTransactionMutationBatchProgress{}, err }
	progress := HostArgumentTransactionMutationBatchProgress{Status: HostArgumentTransactionMutationBatchIncomplete, Total: len(manifest.Sequences), Receipts: make([]HostArgumentTransactionMutationReceipt, 0, len(manifest.Sequences))}
	var highestReceiptEpoch uint64
	for _, sequence := range manifest.Sequences {
		if err := ctx.Err(); err != nil { return HostArgumentTransactionMutationBatchProgress{}, err }
		receipt, loadErr := receiptStore.Load(ctx, request, sequence)
		if err := ctx.Err(); err != nil { return HostArgumentTransactionMutationBatchProgress{}, err }
		if errors.Is(loadErr, ErrHostArgumentTransactionMutationReceiptNotFound) { progress.Missing++; continue }
		if loadErr != nil { return HostArgumentTransactionMutationBatchProgress{}, loadErr }
		if err := ValidateHostArgumentTransactionMutationReceipt(request, receipt); err != nil { return HostArgumentTransactionMutationBatchProgress{}, err }
		if receipt.Sequence != sequence { return HostArgumentTransactionMutationBatchProgress{}, fmt.Errorf("%w: receipt sequence does not match manifest", ErrHostArgumentTransactionMutationReceiptConflict) }
		if receipt.RecoveryFencingEpoch < highestReceiptEpoch || (highestReceiptEpoch > 0 && receipt.RecoveryFencingEpoch == 0) {
			return HostArgumentTransactionMutationBatchProgress{}, fmt.Errorf("%w: receipt fencing epochs regress in manifest sequence order", ErrHostArgumentTransactionMutationReceiptConflict)
		}
		if receipt.RecoveryFencingEpoch > highestReceiptEpoch { highestReceiptEpoch = receipt.RecoveryFencingEpoch }
		progress.Receipts = append(progress.Receipts, receipt)
		switch receipt.State {
		case HostArgumentTransactionMutationReceiptApplied: progress.Applied++
		case HostArgumentTransactionMutationReceiptApplying: progress.Applying++
		case HostArgumentTransactionMutationReceiptConflictState: progress.Conflicts++
		default: return HostArgumentTransactionMutationBatchProgress{}, fmt.Errorf("%w: unknown receipt state %q", ErrInvalidHostArgumentTransactionState, receipt.State)
		}
	}
	if progress.Conflicts > 0 {
		progress.Status = HostArgumentTransactionMutationBatchConflict
	} else if progress.Applying > 0 {
		// At least one mutation crossed the durable Applying boundary. Its Host
		// outcome may be ambiguous after a crash and requires fresh observation.
		progress.Status = HostArgumentTransactionMutationBatchApplying
	} else if progress.Applied == progress.Total {
		progress.Status = HostArgumentTransactionMutationBatchApplied
	}
	return progress, nil
}

func ReconcileHostArgumentTransactionMutationsWithManifest(ctx context.Context, manifestStore HostArgumentTransactionMutationBatchManifestStore, receiptStore HostArgumentTransactionMutationReceiptStore, request HostArgumentTransactionOperationRequest, mutations []HostArgumentTransactionMutation, adapter HostArgumentTransactionMutationAdapter) ([]HostArgumentTransactionMutationReceipt,error) {
	if ctx==nil || isNilInterface(manifestStore) || isNilInterface(receiptStore) || isNilInterface(adapter) {
		return nil,fmt.Errorf("%w: context, manifest store, receipt store, and mutation adapter are required",ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil { return nil, err }
	manifest,err:=NewHostArgumentTransactionMutationBatchManifest(request,mutations)
	if err!=nil { return nil,err }
	existing,loadErr:=manifestStore.LoadBatchManifest(ctx,request)
	if loadErr==nil {
		if err:=existing.Verify(request,mutations); err!=nil { return nil,err }
		// A previous attempt may have linked the immutable manifest but failed
		// its directory sync. Idempotent Save completes that durability step.
		if err:=manifestStore.SaveBatchManifest(ctx,request,existing); err!=nil { return nil,err }
	} else if errors.Is(loadErr,ErrHostArgumentTransactionMutationBatchManifestNotFound) {
		if err:=manifestStore.SaveBatchManifest(ctx,request,manifest); err!=nil {
			existing,loadErr=manifestStore.LoadBatchManifest(ctx,request)
			if loadErr!=nil { return nil,errors.Join(err,loadErr) }
			if verifyErr:=existing.Verify(request,mutations); verifyErr!=nil { return nil,verifyErr }
			if syncErr:=manifestStore.SaveBatchManifest(ctx,request,existing); syncErr!=nil {
				return nil,errors.Join(err,syncErr)
			}
		}
	} else { return nil,loadErr }
	return ReconcileHostArgumentTransactionMutations(ctx,receiptStore,request,mutations,adapter)
}
