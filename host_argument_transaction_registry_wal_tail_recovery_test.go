package govba

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestHostArgumentTransactionRegistryWALRepairsEveryIncompleteFrameRegion(t *testing.T) {
	tests := []struct {
		name string
		tail func(payloadLength uint32) []byte
	}{
		{
			name: "header",
			tail: func(uint32) []byte { return []byte{0, 0} },
		},
		{
			name: "payload",
			tail: func(length uint32) []byte {
				tail := make([]byte, 4+int(length)/2)
				binary.BigEndian.PutUint32(tail[:4], length)
				return tail
			},
		},
		{
			name: "checksum",
			tail: func(length uint32) []byte {
				tail := make([]byte, 4+int(length)+2)
				binary.BigEndian.PutUint32(tail[:4], length)
				return tail
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "registry.wal")
			wal, err := OpenHostArgumentTransactionRegistryWAL(path)
			if err != nil {
				t.Fatal(err)
			}
			record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-tail-"+test.name)
			if _, err := wal.Append(record); err != nil {
				t.Fatal(err)
			}
			if err := wal.Close(); err != nil {
				t.Fatal(err)
			}

			validInfo, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			validSize := validInfo.Size()

			// Use a syntactically valid frame length but deliberately omit
			// part of the declared frame so recovery must discard only the tail.
			payload, err := json.Marshal(hostArgumentTransactionRegistryWALEvent{Version: hostArgumentTransactionRegistryWALVersion, Sequence: 2, Record: record})
			if err != nil {
				t.Fatal(err)
			}
			tail := test.tail(uint32(len(payload)))
			file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write(tail); err != nil {
				_ = file.Close()
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}

			recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
			if err != nil {
				t.Fatalf("recover incomplete %s: %v", test.name, err)
			}
			defer recovered.Close()
			entries, err := recovered.Entries()
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0].Record != record {
				t.Fatalf("recovered entries = %+v, want one valid prefix record", entries)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Size() != validSize {
				t.Fatalf("repaired WAL size = %d, want valid prefix size %d", info.Size(), validSize)
			}
		})
	}
}
