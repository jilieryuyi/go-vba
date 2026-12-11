# Cleanup event sequence exhaustion boundary (2026-12-11)

## Changes

- Event sequence exhaustion is now marked immediately when MaxUint64 is emitted, rather than waiting for a subsequent attempted event.
- The recorder retains the final legal event and ignores subsequent diagnostic events without wrapping the sequence or altering cleanup ownership.
- Registry validation now requires the exhaustion flag to agree with the sequence counter, requires a retained history whenever a sequence has been issued, and requires the last retained event to match the latest issued sequence.
- Added corruption regressions for a missing latest event and a nonzero counter with no retained history, plus a MaxUint64 boundary regression proving the final event is retained and subsequent events do not mutate the history.

## Commits

- 528e40d1cc2aa79997d72b1aad2658028687e10c — immediate event sequence exhaustion and stricter validation.
- f34e98c5b79fae91a0535d3cdc52c3037086eddb — event sequence exhaustion boundary tests.

## Validation

No local Go execution was available. CI status must be checked; this work is not considered verified until focused tests, the complete suite, race detection, vet, and formatting checks have successful results.

## Next

- Verify the boundary regression and all interpreter tests on Go 1.23.
- Continue Context.Close teardown audit, focusing on registry tokens that remain pending after queues drain and retryable close passes.
