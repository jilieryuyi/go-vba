# StageArray native object-reference ownership — 2026-12-10

## Scope

This change closes the immediate regression gap after transactional ReadArray ownership work. It tests the public Host transaction bridge's synchronous StageArray callback boundary for native object references in both array elements and ArrayArgumentMetadata.ElementDefault.

## Added coverage

- The callback receives an isolated array snapshot and an independently retained metadata-default snapshot.
- The callback observes the original native object identity in both locations.
- Successful callback completion releases both callback-scoped leases while leaving the source array and source metadata default independently owned.
- A callback error combined with two consecutive native Release failures leaves both cleanup obligations pending; adapter Close retries them before invoking the underlying Host transaction Close.
- A callback panic is contained by the public callback boundary and both callback-scoped leases are released.

## Ownership contract

The adapter owns the two temporary snapshots only for the synchronous StageArray callback. A Host transaction that retains either value beyond callback return must acquire and own its own object-reference leases before returning. The caller's source array and metadata default remain independently owned.

## Validation

The tests were committed, but no local Go execution was available in this session. CI must expose actual Go 1.23 and Windows job steps/logs before formatting, compilation, focused tests, full tests, race, or vet can be reported as passed. Previous Actions runs failed before runner assignment and are not test evidence.
