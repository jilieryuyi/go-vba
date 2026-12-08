package govba

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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

type FileHostArgumentTransactionMutationBatchManifestStore struct { root string }

func OpenFileHostArgumentTransactionMutationBatchManifestStore(root string) (*FileHostArgumentTransactionMutationBatchManifestStore, error) {
	root = strings.TrimSpace(root)
	if root == "" { return nil, fmt.Errorf("%w: manifest directory is required", ErrInvalidHostArgumentTransaction) }
	absolute, err := filepath.Abs(root)
	if err != nil { return nil, err }
	if err := os.MkdirAll(absolute, 0700); err != nil { return nil, err }
	return &FileHostArgumentTransactionMutationBatchManifestStore{root:absolute}, nil
}

func (s *FileHostArgumentTransactionMutationBatchManifestStore) path(request HostArgumentTransactionOperationRequest) (string,error) {
	if s == nil || s.root == "" { return "", fmt.Errorf("%w: manifest store is required", ErrInvalidHostArgumentTransaction) }
	if err := request.Validate(); err != nil { return "",err }
	key := sha256.Sum256([]byte(request.DomainIdentity + "\x00" + string(request.OperationID)))
	return filepath.Join(s.root, hex.EncodeToString(key[:])+".manifest"),nil
}

func (s *FileHostArgumentTransactionMutationBatchManifestStore) LoadBatchManifest(ctx context.Context, request HostArgumentTransactionOperationRequest) (HostArgumentTransactionMutationBatchManifest,error) {
	if ctx == nil { return HostArgumentTransactionMutationBatchManifest{},fmt.Errorf("%w: context is required",ErrInvalidHostArgumentTransaction) }
	if err := ctx.Err(); err != nil { return HostArgumentTransactionMutationBatchManifest{},err }
	path,err := s.path(request); if err != nil { return HostArgumentTransactionMutationBatchManifest{},err }
	data,err := os.ReadFile(path)
	if errors.Is(err,os.ErrNotExist) { return HostArgumentTransactionMutationBatchManifest{},ErrHostArgumentTransactionMutationBatchManifestNotFound }
	if err != nil { return HostArgumentTransactionMutationBatchManifest{},err }
	var manifest HostArgumentTransactionMutationBatchManifest
	if err:=json.Unmarshal(data,&manifest); err!=nil { return manifest,fmt.Errorf("%w: decode manifest: %v",ErrHostArgumentTransactionMutationBatchManifestConflict,err) }
	if err:=manifest.Validate(request); err!=nil { return manifest,err }
	if err:=ctx.Err(); err!=nil { return HostArgumentTransactionMutationBatchManifest{},err }
	return manifest,nil
}

func (s *FileHostArgumentTransactionMutationBatchManifestStore) SaveBatchManifest(ctx context.Context, request HostArgumentTransactionOperationRequest, manifest HostArgumentTransactionMutationBatchManifest) error {
	if ctx == nil { return fmt.Errorf("%w: context is required",ErrInvalidHostArgumentTransaction) }
	if err:=ctx.Err(); err!=nil { return err }
	if err:=manifest.Validate(request); err!=nil { return err }
	path,err:=s.path(request); if err!=nil { return err }
	encoded,err:=json.Marshal(manifest); if err!=nil { return err }
	temp,err:=os.CreateTemp(s.root,".govba-batch-manifest-*.tmp"); if err!=nil { return err }
	tempName:=temp.Name()
	defer os.Remove(tempName)
	if err:=temp.Chmod(0600); err!=nil { _=temp.Close(); return err }
	if _,err:=temp.Write(encoded); err!=nil { _=temp.Close(); return err }
	if err:=temp.Sync(); err!=nil { _=temp.Close(); return err }
	if err:=temp.Close(); err!=nil { return err }
	if err:=ctx.Err(); err!=nil { return err }
	if err:=os.Link(tempName,path); err!=nil {
		if errors.Is(err,os.ErrExist) {
			existing,readErr:=s.LoadBatchManifest(ctx,request)
			if readErr!=nil { return readErr }
			if sameHostArgumentTransactionMutationBatchManifest(existing,manifest) { return nil }
			return ErrHostArgumentTransactionMutationBatchManifestConflict
		}
		return err
	}
	return syncHostArgumentTransactionReceiptDirectory(s.root)
}

func sameHostArgumentTransactionMutationBatchManifest(a,b HostArgumentTransactionMutationBatchManifest) bool {
	if a.DomainIdentity!=b.DomainIdentity || a.OperationID!=b.OperationID || a.Fingerprint!=b.Fingerprint || a.MutationDigest!=b.MutationDigest || len(a.Sequences)!=len(b.Sequences) { return false }
	for i:=range a.Sequences { if a.Sequences[i]!=b.Sequences[i] { return false } }
	return true
}

func ReconcileHostArgumentTransactionMutationsWithManifest(ctx context.Context, manifestStore HostArgumentTransactionMutationBatchManifestStore, receiptStore HostArgumentTransactionMutationReceiptStore, request HostArgumentTransactionOperationRequest, mutations []HostArgumentTransactionMutation, adapter HostArgumentTransactionMutationAdapter) ([]HostArgumentTransactionMutationReceipt,error) {
	if ctx==nil || isNilInterface(manifestStore) { return nil,fmt.Errorf("%w: context and batch manifest store are required",ErrInvalidHostArgumentTransaction) }
	manifest,err:=NewHostArgumentTransactionMutationBatchManifest(request,mutations)
	if err!=nil { return nil,err }
	existing,loadErr:=manifestStore.LoadBatchManifest(ctx,request)
	if loadErr==nil {
		if err:=existing.Verify(request,mutations); err!=nil { return nil,err }
	} else if errors.Is(loadErr,ErrHostArgumentTransactionMutationBatchManifestNotFound) {
		if err:=manifestStore.SaveBatchManifest(ctx,request,manifest); err!=nil {
			existing,loadErr=manifestStore.LoadBatchManifest(ctx,request)
			if loadErr!=nil { return nil,errors.Join(err,loadErr) }
			if verifyErr:=existing.Verify(request,mutations); verifyErr!=nil { return nil,verifyErr }
		}
	} else { return nil,loadErr }
	return ReconcileHostArgumentTransactionMutations(ctx,receiptStore,request,mutations,adapter)
}
