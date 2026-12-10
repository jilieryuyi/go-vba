package govba

import (
	"errors"
	"strings"
	"testing"
)

func TestHostArgumentTransactionRegistryRecordRoundTrip(t *testing.T) {
	id := newRegistryTestID(t, "persisted-operation")
	cases := []struct {
		name string
		resolution HostArgumentTransactionResolution
	}{
		{name: "prepared", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionPrepared, OperationID: id, Fingerprint: registryTestFingerprint}},
		{name: "commit decided", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionCommitDecided, OperationID: id, Fingerprint: registryTestFingerprint, CommitDecisionRecorded: true}},
		{name: "committed", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionCommitted, OperationID: id, Fingerprint: registryTestFingerprint, CommitDecisionRecorded: true, ResultToken: "opaque-result"}},
		{name: "aborted", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionAborted, OperationID: id, Fingerprint: registryTestFingerprint, AbortEvidenceAuthority: "host-wal", AbortEvidenceReference: "record-17"}},
		{name: "unknown after decision", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionUnknown, OperationID: id, Fingerprint: registryTestFingerprint, CommitDecisionRecorded: true}},
		{name: "unknown with abort evidence", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionUnknown, OperationID: id, Fingerprint: registryTestFingerprint, AbortEvidenceAuthority: "host-wal", AbortEvidenceReference: "reconcile-18"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record, err := NewHostArgumentTransactionRegistryRecord("workbook-1", tc.resolution)
			if err != nil { t.Fatal(err) }
			encoded, err := MarshalHostArgumentTransactionRegistryRecord(record)
			if err != nil { t.Fatal(err) }
			decoded, err := UnmarshalHostArgumentTransactionRegistryRecord(encoded)
			if err != nil { t.Fatal(err) }
			if decoded != record { t.Fatalf("decoded = %+v, want %+v", decoded, record) }
		})
	}
}

func TestHostArgumentTransactionRegistryRecordRejectsInvalidInvariants(t *testing.T) {
	id := newRegistryTestID(t, "invalid-persisted-operation")
	base := HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionPrepared, OperationID: id, Fingerprint: registryTestFingerprint}
	cases := []struct {
		name string
		mutate func(*HostArgumentTransactionResolution)
	}{
		{name: "prepared with decision", mutate: func(r *HostArgumentTransactionResolution) { r.CommitDecisionRecorded = true }},
		{name: "commit decided without marker", mutate: func(r *HostArgumentTransactionResolution) { r.State = HostArgumentTransactionResolutionCommitDecided }},
		{name: "committed without marker", mutate: func(r *HostArgumentTransactionResolution) { r.State = HostArgumentTransactionResolutionCommitted }},
		{name: "aborted without evidence", mutate: func(r *HostArgumentTransactionResolution) { r.State = HostArgumentTransactionResolutionAborted }},
		{name: "aborted with partial evidence", mutate: func(r *HostArgumentTransactionResolution) { r.State = HostArgumentTransactionResolutionAborted; r.AbortEvidenceAuthority = "host-wal" }},
		{name: "aborted with control character evidence", mutate: func(r *HostArgumentTransactionResolution) { r.State = HostArgumentTransactionResolutionAborted; r.AbortEvidenceAuthority = "host" + string(rune(10)) + "forged"; r.AbortEvidenceReference = "record-1" }},
		{name: "aborted with oversized evidence", mutate: func(r *HostArgumentTransactionResolution) { r.State = HostArgumentTransactionResolutionAborted; r.AbortEvidenceAuthority = "host"; r.AbortEvidenceReference = strings.Repeat("r", maxHostArgumentTransactionAbortReferenceBytes+1) }},
		{name: "unknown with result token", mutate: func(r *HostArgumentTransactionResolution) { r.State = HostArgumentTransactionResolutionUnknown; r.ResultToken = "not-terminal" }},
		{name: "unknown with partial evidence", mutate: func(r *HostArgumentTransactionResolution) { r.State = HostArgumentTransactionResolutionUnknown; r.AbortEvidenceReference = "record-1" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolution := base
			tc.mutate(&resolution)
			if err := ValidateHostArgumentTransactionRegistryRecord(HostArgumentTransactionRegistryRecord{
				Version: HostArgumentTransactionRegistryRecordVersion, DomainIdentity: "workbook-1", Resolution: resolution,
			}); !errors.Is(err, ErrHostArgumentTransactionRecordCorrupt) {
				t.Fatalf("validation error = %v, want corrupt record", err)
			}
		})
	}
}

func TestUnmarshalHostArgumentTransactionRegistryRecordRejectsVersionAndMalformedJSON(t *testing.T) {
	valid, err := MarshalHostArgumentTransactionRegistryRecord(HostArgumentTransactionRegistryRecord{
		Version: HostArgumentTransactionRegistryRecordVersion,
		DomainIdentity: "workbook-1",
		Resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionPrepared, OperationID: newRegistryTestID(t, "decode-operation"), Fingerprint: registryTestFingerprint},
	})
	if err != nil { t.Fatal(err) }
	cases := []struct { name, input string; want error }{
		{name: "unsupported version", input: strings.Replace(string(valid), `"version":1`, `"version":99`, 1), want: ErrHostArgumentTransactionRecordVersion},
		{name: "unknown field", input: strings.TrimSuffix(string(valid), "}") + `, "surprise": true}`, want: ErrHostArgumentTransactionRecordCorrupt},
		{name: "trailing JSON", input: string(valid) + ` {}`, want: ErrHostArgumentTransactionRecordCorrupt},
		{name: "malformed JSON", input: `{"version":`, want: ErrHostArgumentTransactionRecordCorrupt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := UnmarshalHostArgumentTransactionRegistryRecord([]byte(tc.input))
			if !errors.Is(err, tc.want) { t.Fatalf("decode error = %v, want %v", err, tc.want) }
		})
	}
}

func TestMemoryRegistryCannotBypassAbortEvidenceFromPrepared(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "prepared-direct-abort")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionAborted, ""); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("Prepared -> Aborted without evidence error = %v", err)
	}
}


func TestHostArgumentTransactionRegistryRecordRejectsUnknownCommitDecisionWithAbortEvidence(t *testing.T) {
	id := newRegistryTestID(t, "unknown-conflicting-evidence")
	record := HostArgumentTransactionRegistryRecord{
		Version: HostArgumentTransactionRegistryRecordVersion,
		DomainIdentity: "workbook-1",
		Resolution: HostArgumentTransactionResolution{
			State: HostArgumentTransactionResolutionUnknown,
			OperationID: id,
			Fingerprint: registryTestFingerprint,
			CommitDecisionRecorded: true,
			AbortEvidenceAuthority: "host-wal",
			AbortEvidenceReference: "abort-record-19",
		},
	}
	if err := ValidateHostArgumentTransactionRegistryRecord(record); !errors.Is(err, ErrHostArgumentTransactionRecordCorrupt) {
		t.Fatalf("validation error = %v, want corrupt record", err)
	}
	if _, err := MarshalHostArgumentTransactionRegistryRecord(record); !errors.Is(err, ErrHostArgumentTransactionRecordCorrupt) {
		t.Fatalf("marshal error = %v, want corrupt record", err)
	}
	if _, err := UnmarshalHostArgumentTransactionRegistryRecord([]byte(`{"Version":1,"DomainIdentity":"workbook-1","Resolution":{"State":"unknown","OperationID":"`+string(id)+`","Fingerprint":"`+registryTestFingerprint+`","CommitDecisionRecorded":true,"AbortEvidenceAuthority":"host-wal","AbortEvidenceReference":"abort-record-19"}}`)); !errors.Is(err, ErrHostArgumentTransactionRecordCorrupt) {
		t.Fatalf("unmarshal error = %v, want corrupt record", err)
	}
}


func TestHostArgumentTransactionRegistryRecordPersistsCommitEvidenceBinding(t *testing.T) {
	id := newRegistryTestID(t, "persisted-commit-evidence")
	resolution := HostArgumentTransactionResolution{
		State:                        HostArgumentTransactionResolutionCommitted,
		OperationID:                  id,
		Fingerprint:                  registryTestFingerprint,
		ResultToken:                  "committed-result",
		CommitDecisionRecorded:       true,
		RecoveryFencingEpoch:         17,
		CommitEvidenceAuthority:      "host-commit-log",
		CommitEvidenceReference:      "commit/17",
		CommitEvidenceManifestDigest: strings.Repeat("a", 64),
		CommitEvidenceFencingEpoch:   17,
	}
	record, err := NewHostArgumentTransactionRegistryRecord("workbook-1", resolution)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := MarshalHostArgumentTransactionRegistryRecord(record)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := UnmarshalHostArgumentTransactionRegistryRecord(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded != record {
		t.Fatalf("decoded=%+v want=%+v", decoded, record)
	}

	invalid := resolution
	invalid.CommitEvidenceFencingEpoch = 16
	if err := ValidateHostArgumentTransactionRegistryRecord(HostArgumentTransactionRegistryRecord{
		Version: HostArgumentTransactionRegistryRecordVersion,
		DomainIdentity: "workbook-1",
		Resolution: invalid,
	}); !errors.Is(err, ErrHostArgumentTransactionRecordCorrupt) {
		t.Fatalf("mismatched evidence epoch error=%v", err)
	}
}
