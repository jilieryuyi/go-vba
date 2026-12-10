# Nested UDT / object-array StageArray handoff — 2026-12-10

The StageArray test suite now includes a deep ownership graph:
`Array -> OuterRecord -> InnerRecord -> Reference` plus `InnerRecord.References[0]`, with the same graph independently present in HostArrayArgumentMetadata.ElementDefault.

The test asserts four native object edges in the source array/default pair and four corresponding edges in callback snapshots. It verifies all four callback leases are released at callback return and all source leases are released when the source values are closed.

No production change was made. Next, add partial-retain failure injection for recursive cloning: fail acquisition at a later nested object leaf, verify already acquired earlier leases are rolled back or retained as retry obligations, and ensure the Host transaction is not closed before cleanup completes. Then exercise the graph end-to-end through transactional ReadArray and interpreter staging.

Validation is still blocked by Actions jobs that report failure with `steps: null` and `logs_url: null`. Run 48461424655 was re-run; inspect its retry/attempt before treating CI as evidence. No local compilation or test pass is claimed.
