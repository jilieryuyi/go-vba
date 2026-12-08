# Development status — dispatch reference set lifecycle serialization

Date: 2026-12-09

## Implementation

Added a per-set mutex to serialize the stateful lifecycle operations:
- `WriteBack`
- `Discard`
- `RetryCompensation`
- `Status`
- `Bindings`

This prevents two concurrent WriteBack calls from both passing the open-state check and publishing to caller storage, and prevents compensation retries from mutating the pending queue concurrently with other lifecycle operations.

## Regression test

Added `TestAutomationDispatchReferenceSetSerializesConcurrentWriteBack`. The first write callback blocks while a second WriteBack starts. After the first operation is released and completes, the second observes the closed set and returns an error. The host destination is written exactly once.

## Concurrency contract and limitation

The mutex is held across adapter callbacks to preserve simple, linearizable lifecycle transitions. Consequently, adapter callbacks must not re-enter lifecycle methods on the same set; doing so would deadlock. Callers must finish editing the exposed AutomationReferenceCell values before starting WriteBack. The exported binding/cell objects are not made generally safe for arbitrary concurrent mutation by this set mutex.

## Commits

- Runtime serialization: `4cb5cf0a821c18c4d26f98141518f320f6a9c764`
- Concurrent WriteBack regression: `5d8352493cce17a5edaf1ffad526f1a09d3912e6`
- API concurrency contract: `8a930ebeb767cf82209efba2cd64e54c8e93f119`
- Plan update: `feb6d67a3e43b39f4486222d9704be07f775a714`

## Validation boundary

No local test or race-detector result is claimed. GitHub Actions runner allocation has repeatedly failed before steps begin. Run focused runtime tests, full Go 1.23 Linux/Windows suites, and `go test -race` when runners are available.
