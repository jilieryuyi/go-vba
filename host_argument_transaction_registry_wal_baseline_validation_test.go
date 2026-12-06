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
