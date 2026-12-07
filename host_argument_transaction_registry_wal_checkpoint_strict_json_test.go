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


func TestHostArgumentTransactionRegistryWALRejectsDuplicateSnapshotJSONKeys(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{
			name: "duplicate envelope field",
			data: `{"Version":1,"Version":1,"Checksum":0,"Payload":{}}`,
		},
		{
			name: "duplicate nested payload field",
			data: `{"payload":{"baseline":{"last_sequence":1,"last_sequence":2}}}`,
		},
		{
			name: "duplicate object key inside array",
			data: `{"records":[{"operation_id":"a","operation_id":"b"}]}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var destination map[string]any
			if err := decodeSingleWALSnapshotJSON([]byte(test.data), &destination); err == nil {
				t.Fatal("decoder accepted duplicate JSON object keys")
			}
		})
	}
}

func TestHostArgumentTransactionRegistryWALAcceptsUniqueNestedSnapshotJSONKeys(t *testing.T) {
	data := []byte(`{"payload":{"baseline":{"last_sequence":2,"records":[{"operation_id":"a"},{"operation_id":"b"}]}}}`)
	var destination map[string]any
	if err := decodeSingleWALSnapshotJSON(data, &destination); err != nil {
		t.Fatalf("decoder rejected unique nested JSON keys: %v", err)
	}
}
