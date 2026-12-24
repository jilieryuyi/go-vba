package govba

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	ErrHostArgumentTransactionStagingNotFound = errors.New("govba: transaction staging payload not found")
	ErrHostArgumentTransactionStagingConflict = errors.New("govba: transaction staging payload conflicts with existing operation")
	ErrHostArgumentTransactionStagingCorrupt = errors.New("govba: transaction staging payload is corrupt")
)

const hostArgumentTransactionStagingVersion uint32 = 2

// HostArgumentTransactionStagingStore durably binds opaque staged bytes to an
// exact operation request. Implementations must make identical Save calls
// idempotent and reject different bytes for an already-bound operation.
type HostArgumentTransactionStagingStore interface {
	Save(context.Context, HostArgumentTransactionOperationRequest, []byte) error
	Load(context.Context, HostArgumentTransactionOperationRequest) ([]byte, error)
}

// FileHostArgumentTransactionStagingStore stores one checksummed JSON envelope
// per operation. Payload bytes are opaque to GoVBA and remain owned by the Host
// adapter's serialization contract.
type FileHostArgumentTransactionStagingStore struct {
	root string
	rootInfo os.FileInfo

	// crashHook is an internal deterministic fault-injection seam used by
	// subprocess tests. Production stores leave it nil.
	crashHook func(boundary string)
}

const (
	hostArgumentTransactionStagingAfterTempCreate = "after-temp-create"
	hostArgumentTransactionStagingAfterWrite = "after-write"
	hostArgumentTransactionStagingAfterFileSync = "after-file-sync"
	hostArgumentTransactionStagingAfterFileClose = "after-file-close"
	hostArgumentTransactionStagingAfterPublish = "after-publish"
	hostArgumentTransactionStagingAfterDirectorySync = "after-directory-sync"
	hostArgumentTransactionStagingAfterLoadRead = "after-load-read"
)

func (s *FileHostArgumentTransactionStagingStore) reachedCrashBoundary(boundary string) {
	if s != nil && s.crashHook != nil {
		s.crashHook(boundary)
	}
}

type hostArgumentTransactionStagingEnvelope struct {
	Version uint32 `json:"version"`
	DomainIdentity string `json:"domain_identity"`
	OperationID string `json:"operation_id"`
	Fingerprint string `json:"fingerprint"`
	Payload []byte `json:"payload"`
	PayloadSHA256 string `json:"payload_sha256"`
	EnvelopeSHA256 string `json:"envelope_sha256"`
}

// A bounded lock stripe set keeps per-operation Save serialization without
// retaining one mutex for every operation ever observed by this process.
// Hash collisions only serialize unrelated operations; they never weaken the
// same-path exclusion guarantee.
const hostArgumentTransactionStagingLockStripeCount = 256

var hostArgumentTransactionStagingLocks [hostArgumentTransactionStagingLockStripeCount]sync.Mutex

// Recovery excludes all in-process Save operations while it inspects and
// removes abandoned temporary entries. Save uses a read lock; startup recovery
// takes the write lock before acquiring the cross-process writer lease.
var hostArgumentTransactionStagingRecoveryGate sync.RWMutex

func hostArgumentTransactionStagingLock(path string) *sync.Mutex {
	h := fnv.New64a()
	_, _ = h.Write([]byte(path))
	index := h.Sum64() % uint64(len(hostArgumentTransactionStagingLocks))
	return &hostArgumentTransactionStagingLocks[index]
}

// OpenFileHostArgumentTransactionStagingStore opens a directory-backed store.
// Files are created with mode 0600 and directories with mode 0700 where
// supported. Operation identity is hashed before it is used in a path.
func OpenFileHostArgumentTransactionStagingStore(root string) (*FileHostArgumentTransactionStagingStore, error) {
	root = strings.TrimSpace(root)
	if root == "" { return nil, fmt.Errorf("%w: staging directory is required", ErrInvalidHostArgumentTransaction) }
	absolute, err := filepath.Abs(root)
	if err != nil { return nil, fmt.Errorf("govba: resolve staging directory: %w", err) }
	if err := os.MkdirAll(absolute, 0700); err != nil { return nil, fmt.Errorf("govba: create staging directory: %w", err) }
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil { return nil, fmt.Errorf("govba: canonicalize staging directory: %w", err) }
	rootInfo, err := os.Stat(absolute)
	if err != nil { return nil, fmt.Errorf("govba: inspect staging directory: %w", err) }
	if !rootInfo.IsDir() { return nil, fmt.Errorf("%w: staging root is not a directory", ErrInvalidHostArgumentTransaction) }
	if err := recoverHostArgumentTransactionStagingTemps(absolute, rootInfo); err != nil {
		return nil, fmt.Errorf("govba: recover orphan staging temporary files: %w", err)
	}
	return &FileHostArgumentTransactionStagingStore{root: absolute, rootInfo: rootInfo}, nil
}

func (s *FileHostArgumentTransactionStagingStore) verifyRootIdentity() error {
	if s == nil || s.root == "" || s.rootInfo == nil {
		return fmt.Errorf("%w: staging store root identity is unavailable", ErrInvalidHostArgumentTransaction)
	}
	current, err := os.Stat(s.root)
	if err != nil {
		return fmt.Errorf("govba: inspect staging store root: %w", err)
	}
	if !current.IsDir() || !os.SameFile(s.rootInfo, current) {
		return fmt.Errorf("govba: staging store root directory changed; refusing operation at %s", s.root)
	}
	return nil
}

func (s *FileHostArgumentTransactionStagingStore) operationPath(request HostArgumentTransactionOperationRequest) (string, error) {
	if s == nil || s.root == "" { return "", fmt.Errorf("%w: staging store is required", ErrInvalidHostArgumentTransaction) }
	if err := request.Validate(); err != nil { return "", err }
	key := sha256.Sum256([]byte(strings.TrimSpace(request.DomainIdentity) + "\x00" + string(request.OperationID)))
	return filepath.Join(s.root, hex.EncodeToString(key[:])+".stage"), nil
}

func (s *FileHostArgumentTransactionStagingStore) Save(ctx context.Context, request HostArgumentTransactionOperationRequest, payload []byte) (saveErr error) {
	if ctx == nil { return fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction) }
	if err := ctx.Err(); err != nil { return err }
	hostArgumentTransactionStagingRecoveryGate.RLock()
	defer hostArgumentTransactionStagingRecoveryGate.RUnlock()
	path, err := s.operationPath(request)
	if err != nil { return err }
	if err := s.verifyRootIdentity(); err != nil { return err }
	lock := hostArgumentTransactionStagingLock(path)
	lock.Lock()
	defer lock.Unlock()
	lease, err := acquireHostArgumentTransactionStagingWriterLease(s.root)
	if err != nil { return err }
	defer func() {
		if releaseErr := lease.release(); releaseErr != nil {
			saveErr = errors.Join(saveErr, fmt.Errorf("govba: release staging writer lease: %w", releaseErr))
		}
	}()
	// The directory may have been replaced between the initial check and
	// lease acquisition. Revalidate against the identity captured at Open.
	if err := s.verifyRootIdentity(); err != nil { return err }

	sum := sha256.Sum256(payload)
	envelope := hostArgumentTransactionStagingEnvelope{
		Version: hostArgumentTransactionStagingVersion,
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Payload: append([]byte(nil), payload...),
		PayloadSHA256: hex.EncodeToString(sum[:]),
	}
	envelope.EnvelopeSHA256, err = hostArgumentTransactionStagingEnvelopeChecksum(envelope)
	if err != nil { return err }
	data, err := json.Marshal(envelope)
	if err != nil { return fmt.Errorf("govba: encode staging payload: %w", err) }
	if existing, readErr := readHostArgumentTransactionStagingFileAtRoot(s.root, filepath.Base(path), s.rootInfo); readErr == nil {
		return validateExistingHostArgumentTransactionStaging(existing, request, payload)
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return fmt.Errorf("govba: inspect staging payload: %w", readErr)
	}
	if err := ctx.Err(); err != nil { return err }
	temp, tempName, err := createHostArgumentTransactionStagingTempAtRoot(s.root, s.rootInfo)
	if err != nil { return fmt.Errorf("govba: create staging temp file: %w", err) }
	defer removeHostArgumentTransactionStagingTempAtRoot(s.root, tempName, s.rootInfo)
	defer temp.Close()
	s.reachedCrashBoundary(hostArgumentTransactionStagingAfterTempCreate)
	if err := ctx.Err(); err != nil { return err }
	if err := temp.Chmod(0600); err != nil { return fmt.Errorf("govba: chmod staging payload: %w", err) }
	if err := writeHostArgumentTransactionStagingFile(temp, data); err != nil { return err }
	s.reachedCrashBoundary(hostArgumentTransactionStagingAfterWrite)
	if err := ctx.Err(); err != nil { return err }
	if err := temp.Sync(); err != nil { return fmt.Errorf("govba: sync staging payload: %w", err) }
	s.reachedCrashBoundary(hostArgumentTransactionStagingAfterFileSync)
	if err := ctx.Err(); err != nil { return err }
	if err := temp.Close(); err != nil { return fmt.Errorf("govba: close staging payload: %w", err) }
	s.reachedCrashBoundary(hostArgumentTransactionStagingAfterFileClose)
	if err := ctx.Err(); err != nil { return err }
	// Do not publish through a path whose directory identity changed while
	// the temporary payload was being written and synced.
	if err := s.verifyRootIdentity(); err != nil { return err }

	// Link is an atomic no-replace publication: concurrent processes cannot
	// overwrite a different payload for the same operation.
	if err := publishHostArgumentTransactionStagingFileAtRoot(s.root, filepath.Base(tempName), filepath.Base(path), s.rootInfo); err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, readErr := readHostArgumentTransactionStagingFileAtRoot(s.root, filepath.Base(path), s.rootInfo)
			if readErr != nil { return fmt.Errorf("govba: read concurrently-created staging payload: %w", readErr) }
			return validateExistingHostArgumentTransactionStaging(existing, request, payload)
		}
		return fmt.Errorf("govba: publish staging payload: %w", err)
	}
	s.reachedCrashBoundary(hostArgumentTransactionStagingAfterPublish)
	s.reachedCrashBoundary(hostArgumentTransactionStagingAfterDirectorySync)
	return nil
}

func writeHostArgumentTransactionStagingFile(file *os.File, data []byte) error {
	for len(data) > 0 {
		n, err := file.Write(data)
		if err != nil { return fmt.Errorf("govba: write staging payload: %w", err) }
		if n == 0 { return io.ErrShortWrite }
		data = data[n:]
	}
	return nil
}

func hostArgumentTransactionStagingEnvelopeChecksum(envelope hostArgumentTransactionStagingEnvelope) (string, error) {
	// Protect the request-binding metadata as well as the payload digest. The
	// payload checksum alone cannot distinguish a damaged fingerprint field
	// from a legitimate request made with a different fingerprint.
	binding := struct {
		Version uint32 `json:"version"`
		DomainIdentity string `json:"domain_identity"`
		OperationID string `json:"operation_id"`
		Fingerprint string `json:"fingerprint"`
		PayloadSHA256 string `json:"payload_sha256"`
	}{
		Version: envelope.Version,
		DomainIdentity: envelope.DomainIdentity,
		OperationID: envelope.OperationID,
		Fingerprint: envelope.Fingerprint,
		PayloadSHA256: envelope.PayloadSHA256,
	}
	data, err := json.Marshal(binding)
	if err != nil { return "", fmt.Errorf("%w: encode envelope integrity binding: %v", ErrHostArgumentTransactionStagingCorrupt, err) }
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func validateExistingHostArgumentTransactionStaging(data []byte, request HostArgumentTransactionOperationRequest, payload []byte) error {
	envelope, err := decodeHostArgumentTransactionStaging(data, request)
	if err != nil { return err }
	if string(envelope.Payload) != string(payload) { return ErrHostArgumentTransactionStagingConflict }
	return nil
}

func decodeHostArgumentTransactionStaging(data []byte, request HostArgumentTransactionOperationRequest) (hostArgumentTransactionStagingEnvelope, error) {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	var envelope hostArgumentTransactionStagingEnvelope
	if err := decoder.Decode(&envelope); err != nil { return envelope, fmt.Errorf("%w: decode envelope: %v", ErrHostArgumentTransactionStagingCorrupt, err) }
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF { return envelope, fmt.Errorf("%w: trailing envelope data", ErrHostArgumentTransactionStagingCorrupt) }
	if envelope.Version != hostArgumentTransactionStagingVersion { return envelope, fmt.Errorf("%w: unsupported version %d", ErrHostArgumentTransactionStagingCorrupt, envelope.Version) }
	sum := sha256.Sum256(envelope.Payload)
	if envelope.PayloadSHA256 != hex.EncodeToString(sum[:]) { return envelope, ErrHostArgumentTransactionStagingCorrupt }
	integrity, err := hostArgumentTransactionStagingEnvelopeChecksum(envelope)
	if err != nil { return envelope, err }
	if envelope.EnvelopeSHA256 == "" || envelope.EnvelopeSHA256 != integrity {
		return envelope, ErrHostArgumentTransactionStagingCorrupt
	}
	if envelope.DomainIdentity != request.DomainIdentity || envelope.OperationID != string(request.OperationID) || envelope.Fingerprint != request.Fingerprint {
		return envelope, ErrHostArgumentTransactionFingerprintMismatch
	}
	return envelope, nil
}

func (s *FileHostArgumentTransactionStagingStore) Load(ctx context.Context, request HostArgumentTransactionOperationRequest) ([]byte, error) {
	if ctx == nil { return nil, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction) }
	if err := ctx.Err(); err != nil { return nil, err }
	path, err := s.operationPath(request)
	if err != nil { return nil, err }
	if err := s.verifyRootIdentity(); err != nil { return nil, err }
	data, err := readHostArgumentTransactionStagingFileAtRoot(s.root, filepath.Base(path), s.rootInfo)
	if errors.Is(err, os.ErrNotExist) { return nil, ErrHostArgumentTransactionStagingNotFound }
	if err != nil { return nil, fmt.Errorf("govba: read staging payload: %w", err) }
	s.reachedCrashBoundary(hostArgumentTransactionStagingAfterLoadRead)
	// A replacement during ReadFile must not be accepted as data from the
	// directory identity that was originally opened.
	if err := s.verifyRootIdentity(); err != nil { return nil, err }
	envelope, err := decodeHostArgumentTransactionStaging(data, request)
	if err != nil { return nil, err }
	if err := ctx.Err(); err != nil { return nil, err }
	return append([]byte(nil), envelope.Payload...), nil
}
