package govba

import (
	"fmt"
	"sort"
)

type hostArgumentTransactionRegistryWALBaselineKey struct {
	domain string
	id     HostArgumentTransactionOperationID
}

// HostArgumentTransactionRegistryWALBaseline is the trusted state at a
// checkpoint boundary. It contains only the latest record for each operation
// while retaining the global sequence high-watermark.
type HostArgumentTransactionRegistryWALBaseline struct {
	LastSequence uint64
	Records      []HostArgumentTransactionRegistryWALBaselineRecord
}

// HostArgumentTransactionRegistryWALBaselineRecord is the latest validated
// state for one domain/operation pair at the checkpoint boundary.
type HostArgumentTransactionRegistryWALBaselineRecord struct {
	LastSequence uint64
	Record       HostArgumentTransactionRegistryRecord
}

// BuildHostArgumentTransactionRegistryWALBaseline validates a complete
// history, then reduces it to one latest record per operation.
func BuildHostArgumentTransactionRegistryWALBaseline(entries []HostArgumentTransactionRegistryWALEntry) (HostArgumentTransactionRegistryWALBaseline, error) {
	if err := ValidateHostArgumentTransactionRegistryWALEntries(entries); err != nil {
		return HostArgumentTransactionRegistryWALBaseline{}, err
	}
	type item struct {
		sequence uint64
		record   HostArgumentTransactionRegistryRecord
	}
	latest := make(map[hostArgumentTransactionRegistryWALBaselineKey]item)
	for _, entry := range entries {
		key := hostArgumentTransactionRegistryWALBaselineKey{
			domain: entry.Record.DomainIdentity,
			id:     entry.Record.Resolution.OperationID,
		}
		latest[key] = item{sequence: entry.Sequence, record: entry.Record}
	}
	baseline := HostArgumentTransactionRegistryWALBaseline{
		LastSequence: uint64(len(entries)),
		Records:      make([]HostArgumentTransactionRegistryWALBaselineRecord, 0, len(latest)),
	}
	for _, value := range latest {
		baseline.Records = append(baseline.Records, HostArgumentTransactionRegistryWALBaselineRecord{
			LastSequence: value.sequence,
			Record:       value.record,
		})
	}
	sort.Slice(baseline.Records, func(i, j int) bool {
		left, right := baseline.Records[i].Record, baseline.Records[j].Record
		if left.DomainIdentity != right.DomainIdentity {
			return left.DomainIdentity < right.DomainIdentity
		}
		return left.Resolution.OperationID < right.Resolution.OperationID
	})
	return baseline, nil
}

// ValidateHostArgumentTransactionRegistryWALTail verifies records appended
// after a trusted compact baseline. The first tail sequence must immediately
// follow the baseline high-watermark; transitions are checked against each
// operation's baseline record.
func ValidateHostArgumentTransactionRegistryWALTail(
	baseline HostArgumentTransactionRegistryWALBaseline,
	tail []HostArgumentTransactionRegistryWALEntry,
) error {
	last := make(map[hostArgumentTransactionRegistryWALBaselineKey]HostArgumentTransactionRegistryWALBaselineRecord, len(baseline.Records))
	seenSequences := make(map[uint64]struct{}, len(baseline.Records))
	var maxSequence uint64
	for _, item := range baseline.Records {
		if item.LastSequence == 0 || item.LastSequence > baseline.LastSequence {
			return fmt.Errorf("%w: baseline record sequence is outside checkpoint boundary", ErrHostArgumentTransactionWALCorrupt)
		}
		if _, exists := seenSequences[item.LastSequence]; exists {
			return fmt.Errorf("%w: duplicate latest sequence in WAL baseline", ErrHostArgumentTransactionWALCorrupt)
		}
		seenSequences[item.LastSequence] = struct{}{}
		if item.LastSequence > maxSequence {
			maxSequence = item.LastSequence
		}
		if err := ValidateHostArgumentTransactionRegistryRecord(item.Record); err != nil {
			return fmt.Errorf("%w: invalid baseline record: %v", ErrHostArgumentTransactionWALCorrupt, err)
		}
		key := hostArgumentTransactionRegistryWALBaselineKey{
			domain: item.Record.DomainIdentity,
			id:     item.Record.Resolution.OperationID,
		}
		if _, exists := last[key]; exists {
			return fmt.Errorf("%w: duplicate operation in WAL baseline", ErrHostArgumentTransactionWALCorrupt)
		}
		if len(last) > 0 {
			previousDomain := ""
			var previousID HostArgumentTransactionOperationID
			for previous := range last {
				if previousDomain == "" || previous.domain > previousDomain ||
					(previous.domain == previousDomain && previous.id > previousID) {
					previousDomain, previousID = previous.domain, previous.id
				}
			}
			if key.domain < previousDomain || (key.domain == previousDomain && key.id < previousID) {
				return fmt.Errorf("%w: WAL baseline records are not in canonical order", ErrHostArgumentTransactionWALCorrupt)
			}
		}
		last[key] = item
	}
	if maxSequence != baseline.LastSequence {
		return fmt.Errorf("%w: baseline high-watermark does not match latest operation sequence", ErrHostArgumentTransactionWALCorrupt)
	}

	if baseline.LastSequence == ^uint64(0) && len(tail) > 0 {
		return fmt.Errorf("%w: baseline sequence is exhausted", ErrHostArgumentTransactionWALCorrupt)
	}
	expected := baseline.LastSequence + 1
	for index, entry := range tail {
		if entry.Sequence != expected {
			return fmt.Errorf("%w: expected tail sequence %d at entry %d, got %d", ErrHostArgumentTransactionWALCorrupt, expected, index, entry.Sequence)
		}
		if expected == ^uint64(0) && index < len(tail)-1 {
			return fmt.Errorf("%w: WAL tail sequence exhausted before end of tail", ErrHostArgumentTransactionWALCorrupt)
		}
		expected++
		if err := ValidateHostArgumentTransactionRegistryRecord(entry.Record); err != nil {
			return fmt.Errorf("%w: invalid tail record at sequence %d: %v", ErrHostArgumentTransactionWALCorrupt, entry.Sequence, err)
		}
		key := hostArgumentTransactionRegistryWALBaselineKey{
			domain: entry.Record.DomainIdentity,
			id:     entry.Record.Resolution.OperationID,
		}
		previous, exists := last[key]
		if !exists {
			if entry.Record.Resolution.State != HostArgumentTransactionResolutionPrepared {
				return fmt.Errorf("%w: first event for operation %q must be Prepared", ErrHostArgumentTransactionWALCorrupt, entry.Record.Resolution.OperationID)
			}
		} else {
			if previous.Record.Resolution.Fingerprint != entry.Record.Resolution.Fingerprint {
				return fmt.Errorf("%w: fingerprint changed for operation %q", ErrHostArgumentTransactionWALCorrupt, entry.Record.Resolution.OperationID)
			}
			if err := validateHostArgumentTransactionWALTransition(previous.Record.Resolution, entry.Record.Resolution); err != nil {
				return fmt.Errorf("%w: invalid transition at tail sequence %d: %v", ErrHostArgumentTransactionWALCorrupt, entry.Sequence, err)
			}
		}
		last[key] = HostArgumentTransactionRegistryWALBaselineRecord{
			LastSequence: entry.Sequence,
			Record:       entry.Record,
		}
	}
	return nil
}


// ExtendHostArgumentTransactionRegistryWALBaseline applies a validated WAL
// tail to a compact baseline and returns the next compact baseline. It allows
// repeated compaction without reconstructing discarded historical entries.
func ExtendHostArgumentTransactionRegistryWALBaseline(
	baseline HostArgumentTransactionRegistryWALBaseline,
	tail []HostArgumentTransactionRegistryWALEntry,
) (HostArgumentTransactionRegistryWALBaseline, error) {
	if err := ValidateHostArgumentTransactionRegistryWALTail(baseline, tail); err != nil {
		return HostArgumentTransactionRegistryWALBaseline{}, err
	}
	latest := make(map[hostArgumentTransactionRegistryWALBaselineKey]HostArgumentTransactionRegistryWALBaselineRecord, len(baseline.Records)+len(tail))
	for _, item := range baseline.Records {
		key := hostArgumentTransactionRegistryWALBaselineKey{
			domain: item.Record.DomainIdentity,
			id:     item.Record.Resolution.OperationID,
		}
		latest[key] = item
	}
	for _, entry := range tail {
		key := hostArgumentTransactionRegistryWALBaselineKey{
			domain: entry.Record.DomainIdentity,
			id:     entry.Record.Resolution.OperationID,
		}
		latest[key] = HostArgumentTransactionRegistryWALBaselineRecord{
			LastSequence: entry.Sequence,
			Record:       entry.Record,
		}
	}
	result := HostArgumentTransactionRegistryWALBaseline{
		LastSequence: baseline.LastSequence,
		Records:      make([]HostArgumentTransactionRegistryWALBaselineRecord, 0, len(latest)),
	}
	if len(tail) > 0 {
		result.LastSequence = tail[len(tail)-1].Sequence
	}
	for _, item := range latest {
		result.Records = append(result.Records, item)
	}
	sort.Slice(result.Records, func(i, j int) bool {
		left, right := result.Records[i].Record, result.Records[j].Record
		if left.DomainIdentity != right.DomainIdentity {
			return left.DomainIdentity < right.DomainIdentity
		}
		return left.Resolution.OperationID < right.Resolution.OperationID
	})
	if err := ValidateHostArgumentTransactionRegistryWALTail(result, nil); err != nil {
		return HostArgumentTransactionRegistryWALBaseline{}, err
	}
	return result, nil
}
