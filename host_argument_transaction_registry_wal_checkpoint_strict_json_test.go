package govba

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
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


func TestHostArgumentTransactionRegistryWALReplayRejectsDuplicateJSONKeysInChecksummedFrame(t *testing.T) {
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "normal-replay-duplicate-key")
	event := hostArgumentTransactionRegistryWALEvent{
		Version: hostArgumentTransactionRegistryWALVersion,
		Sequence: 1,
		Record: record,
	}
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	payload = bytes.Replace(payload, []byte(`{"version":1,`), []byte(`{"version":1,"version":1,`), 1)
	if !bytes.Contains(payload, []byte(`"version":1,"version":1`)) {
		t.Fatalf("failed to construct duplicate-key WAL event: %s", payload)
	}
	frame := make([]byte, 4+len(payload)+4)
	binary.BigEndian.PutUint32(frame[:4], uint32(len(payload)))
	copy(frame[4:], payload)
	binary.BigEndian.PutUint32(frame[4+len(payload):], crc32.ChecksumIEEE(payload))
	path := filepath.Join(t.TempDir(), "registry.wal")
	if err := os.WriteFile(path, frame, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenHostArgumentTransactionRegistryWAL(path); err == nil {
		t.Fatal("WAL replay accepted duplicate JSON keys in a complete checksummed frame")
	}
}


func TestHostArgumentTransactionRegistryWALRejectsNonObjectJSONRoots(t *testing.T) {
	for _, input := range []string{"null", "[]", "1", "\"scalar\""} {
		t.Run(input, func(t *testing.T) {
			var destination map[string]any
			if err := decodeSingleWALSnapshotJSON([]byte(input), &destination); err == nil {
				t.Fatalf("decoder accepted non-object JSON root %s", input)
			}
		})
	}
}


func TestHostArgumentTransactionRegistryWALJSONNestingDepthLimit(t *testing.T) {
	build := func(depth int) []byte {
		return []byte("{" + "\"nested\":" + strings.Repeat("[", depth) + "0" + strings.Repeat("]", depth) + "}")
	}
	if err := validateUniqueWALSnapshotJSONKeys(build(hostArgumentTransactionRegistryWALJSONMaxDepth - 1)); err != nil {
		t.Fatalf("maximum supported nesting rejected: %v", err)
	}
	if err := validateUniqueWALSnapshotJSONKeys(build(hostArgumentTransactionRegistryWALJSONMaxDepth)); err == nil {
		t.Fatal("excessive WAL JSON nesting was accepted")
	}
}
