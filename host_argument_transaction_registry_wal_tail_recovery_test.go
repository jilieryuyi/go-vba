package govba

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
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


func TestHostArgumentTransactionRegistryWALValidatesHistoryBeforeRepairingIncompleteTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-invalid-before-tail")
	if _, err := wal.Append(prepared); err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}

	// A checksum-valid but illegal Prepared -> Committed transition precedes
	// an incomplete tail. Recovery must reject the history before truncating.
	committedResolution := prepared.Resolution
	committedResolution.State = HostArgumentTransactionResolutionCommitted
	committedResolution.CommitDecisionRecorded = true
	committed, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, committedResolution)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(hostArgumentTransactionRegistryWALEvent{
		Version: hostArgumentTransactionRegistryWALVersion,
		Sequence: 2,
		Record: committed,
	})
	if err != nil {
		t.Fatal(err)
	}
	var frame []byte
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(payload)))
	frame = append(frame, header[:]...)
	frame = append(frame, payload...)
	var checksum [4]byte
	binary.BigEndian.PutUint32(checksum[:], crc32.ChecksumIEEE(payload))
	frame = append(frame, checksum[:]...)
	frame = append(frame, 0, 0)

	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(frame); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("open invalid history with incomplete tail error = %v, want WAL corruption", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("recovery modified WAL before validating complete history")
	}
}
