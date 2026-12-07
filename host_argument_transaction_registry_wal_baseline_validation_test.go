package govba

import (
	"errors"
	"testing"
)

func TestValidateHostArgumentTransactionRegistryWALTailRejectsInconsistentBaseline(t *testing.T) {
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-consistency-first")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-consistency-second")
	tests := []struct {
		name     string
		baseline HostArgumentTransactionRegistryWALBaseline
	}{
		{
			name: "missing latest operation",
			baseline: HostArgumentTransactionRegistryWALBaseline{LastSequence: 2, Records: []HostArgumentTransactionRegistryWALBaselineRecord{
				{LastSequence: 1, Record: first},
			}},
		},
		{
			name: "duplicate latest sequence",
			baseline: HostArgumentTransactionRegistryWALBaseline{LastSequence: 2, Records: []HostArgumentTransactionRegistryWALBaselineRecord{
				{LastSequence: 2, Record: first},
				{LastSequence: 2, Record: second},
			}},
		},
		{
			name: "nonempty high watermark without records",
			baseline: HostArgumentTransactionRegistryWALBaseline{LastSequence: 1},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateHostArgumentTransactionRegistryWALTail(test.baseline, nil)
			if !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
				t.Fatalf("inconsistent baseline error = %v", err)
			}
		})
	}
}


func TestValidateHostArgumentTransactionRegistryWALTailRejectsSequenceWraparound(t *testing.T) {
	baselineRecord := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-before-sequence-exhaustion")
	firstTailRecord := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "tail-at-maximum-sequence")
	wrappedRecord := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "tail-after-sequence-wrap")
	baseline := HostArgumentTransactionRegistryWALBaseline{
		LastSequence: ^uint64(0) - 1,
		Records: []HostArgumentTransactionRegistryWALBaselineRecord{{
			LastSequence: ^uint64(0) - 1,
			Record: baselineRecord,
		}},
	}
	tail := []HostArgumentTransactionRegistryWALEntry{
		{Sequence: ^uint64(0), Record: firstTailRecord},
		{Sequence: 0, Record: wrappedRecord},
	}
	if err := ValidateHostArgumentTransactionRegistryWALTail(baseline, tail); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("sequence wraparound error = %v, want WAL corruption", err)
	}
}
