# 2026-12-04 — Host ByRef array staging

- Commit 26852a0 introduces the first Host ByRef array staging path in `InvokePublicProcedureWithHostArguments`.
- Array ByRef parameters now require `runtime.ArrayArgumentReference`; declaration metadata is cloned and validated before any Host storage Read.
- After the single snapshot Read, the runtime value must be an Array whose bounds and element default subtype match the metadata. Enum and UDT element declaration identities are compared as well.
- Array parameters are represented by array-aware interpreter cells (`arrayDeclared`, fixed/dynamic state, element default, object element declaration metadata). They participate in the existing stage/alias/write-back/rollback mechanism.
- This is an initial implementation, not yet test-verified. In particular, end-to-end tests are still required for aliasing two array parameters, ReDim/Erase behavior, write-back failure rollback, and metadata/storage disagreement. Do not describe Host ByRef arrays as production-ready until those tests pass.
- CI currently reports runner allocation failure (`runner_id=0`, no steps); no Go tests have executed.
