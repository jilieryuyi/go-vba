package govba

import (
	"encoding/json"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
)

func TestHostArgumentTransactionRegistryWALRejectsTrailingSnapshotJSON(t *testing.T) {
	t.Run("payload", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "registry.wal")
		payload, err := json.Marshal(hostArgumentTransactionRegistryWALSnapshotPayload{})
		if err != nil {
			t.Fatal(err)
		}
		payload = append(payload, []byte(" {}")...)
		envelope, err := json.Marshal(hostArgumentTransactionRegistryWALSnapshotEnvelope{
			Version: hostArgumentTransactionRegistryWALSnapshotVersion,
			Checksum: crc32.ChecksumIEEE(payload),
			Payload: payload,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+".snapshot", envelope, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenHostArgumentTransactionRegistryWAL(path); err == nil {
			t.Fatal("open accepted snapshot payload with trailing JSON")
		}
	})

	t.Run("envelope", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "registry.wal")
		payload, err := json.Marshal(hostArgumentTransactionRegistryWALSnapshotPayload{})
		if err != nil {
			t.Fatal(err)
		}
		envelope, err := json.Marshal(hostArgumentTransactionRegistryWALSnapshotEnvelope{
			Version: hostArgumentTransactionRegistryWALSnapshotVersion,
			Checksum: crc32.ChecksumIEEE(payload),
			Payload: payload,
		})
		if err != nil {
			t.Fatal(err)
		}
		envelope = append(envelope, []byte(" {}")...)
		if err := os.WriteFile(path+".snapshot", envelope, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenHostArgumentTransactionRegistryWAL(path); err == nil {
			t.Fatal("open accepted snapshot envelope with trailing JSON")
		}
	})
}
