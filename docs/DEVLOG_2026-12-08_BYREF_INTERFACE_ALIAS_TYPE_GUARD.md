# 2026-12-08 — Reject incompatible aliased COM interface ByRef types

## Regression added

Added `TestBuildNativeDISPPARAMSRejectsAliasedUnknownAndDispatchByRef` to `internal/runtime/automation_dispatch_windows_test.go`.

The same caller storage is deliberately described twice, once as `VT_UNKNOWN|VT_BYREF` and once as `VT_DISPATCH|VT_BYREF`. Both argument orders are covered. The builder must reject the incompatible alias before producing native call parameters, and the partially populated resource scope must remain safe to close.

This pins down an important COM boundary: IUnknown and IDispatch pointers may refer to the same COM identity, but their typed ByRef storage contracts are not interchangeable. The adapter must not merge them into one native slot merely because the caller storage identity matches.

## Commit

- Regression test: `86c7950526a7b1aebf848ff9eedc1ba4648472f4`.

## Positive alias coverage

Also added `TestBuildNativeDISPPARAMSSameInterfaceByRefAliasSharesCellAndWritesOnce`. It covers both VT_UNKNOWN and VT_DISPATCH with two arguments referencing the same caller storage, asserting that both arguments point to one native cell and the caller receives exactly one writeback.

- Positive alias test commit: `121923a78b4ed0ac36caa207054cd7596742db92`.

## Non-NULL COM ownership coverage

Added `TestBuildNativeDISPPARAMSInterfaceAliasBalancesNonNullObjectReferences` for both VT_UNKNOWN and VT_DISPATCH. The test writes one simulated non-NULL interface pointer into the shared ByRef cell, synchronizes it, and checks the reference accounting: one AddRef for the staging-cell clone, one Release when the staging cell closes, and one final Release when the caller-owned wrapper closes. It also asserts a single caller writeback.

- Non-NULL reference accounting test commit: `fdb37a1961e1afc84c90c4a671a6861b615d49af`.

## Writeback retry coverage

Added `TestBuildNativeDISPPARAMSNonNullInterfaceAliasRetriesWritebackWithoutExtraAddRef` for both VT_UNKNOWN and VT_DISPATCH. The first caller writeback is deliberately failed and retried. The test requires the second attempt to reuse the already-published result without another AddRef, then checks that staging and caller ownership each release exactly once.

- Writeback retry test commit: `8bb83e62e1735bd0dc449ba4b015a0329a2531a9`.

## Verification

The observed GitHub Actions jobs fail before any runner starts: both jobs have `runner_id=0`, no assigned runner name, empty step lists, and a run duration of roughly two seconds. This points to a workflow/runner provisioning failure rather than a test assertion, but the available metadata does not identify the infrastructure cause. No Go command or Windows test step is shown as executed. Treat all newly added tests as unverified until a runner actually starts and produces test logs.

## Follow-up

Inspect the native parameter builder's preflight alias/type validation and add a positive same-type interface alias case that verifies one shared native ByRef cell and exactly-once caller writeback, then run both cases on Windows/amd64.
