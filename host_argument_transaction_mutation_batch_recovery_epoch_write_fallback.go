//go:build !linux && !windows

package govba

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
)

func incrementRecoveryEpochAtRoot(root string, expected os.FileInfo, request HostArgumentTransactionOperationRequest, syncDirectory func(string) error) (uint64, error) {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return 0, err
	}
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	var current uint64
	data, err := readRecoveryEpochFile(path)
	if err == nil {
		if len(data) != 8 {
			return 0, fmt.Errorf("govba: corrupt recovery fencing epoch file %s", path)
		}
		current = binary.BigEndian.Uint64(data)
		if current == 0 {
			return 0, fmt.Errorf("govba: persisted recovery fencing epoch must be greater than zero")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("govba: read recovery fencing epoch: %w", err)
	}
	if current == ^uint64(0) {
		return 0, fmt.Errorf("govba: recovery fencing epoch exhausted for operation %q", request.OperationID)
	}
	next := current + 1
	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, next)
	key := sha256.Sum256([]byte(request.DomainIdentity + "\x00" + string(request.OperationID)))
	tmp, err := os.CreateTemp(root, ".recovery-epoch-"+hex.EncodeToString(key[:])+"-*.tmp")
	if err != nil {
		return 0, fmt.Errorf("govba: create recovery fencing epoch temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpPath) }
	if err := tmp.Chmod(0600); err != nil { cleanup(); return 0, err }
	if err := writeAll(tmp, encoded); err != nil { cleanup(); return 0, err }
	if err := tmp.Sync(); err != nil { cleanup(); return 0, err }
	if err := tmp.Close(); err != nil { _ = os.Remove(tmpPath); return 0, err }
	if err := os.Rename(tmpPath, path); err != nil { _ = os.Remove(tmpPath); return 0, err }
	if syncDirectory == nil { syncDirectory = syncWALSnapshotDirectory }
	if err := syncDirectory(root); err != nil { return 0, err }
	return next, nil
}
