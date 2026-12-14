# Main-branch development plan refresh — 2026-12-14

## Repository snapshot

- Repository: `jilieryuyi/go-vba`
- Development branch: `main` only; no development branch or pull request is used for this work.
- Module: `github.com/jilieryuyi/go-vba`
- Go language version: `1.23`.
- The repository describes GoVBA as an independent VBA language implementation, not a macro recorder, transpiler, or Office wrapper.
- Existing foundations include a lexer/parser subset, semantic analysis, a tree-walk interpreter, tagged Variant runtime, standard-library objects/functions, Host Adapter boundaries, durable staging/recovery components, and native Automation lifecycle support.

## Recent main-branch integration reviewed

The recent commit history includes integration of:
- Host-side fencing epoch advancement in recovery and commit-decision paths.
- Stale recovery lease quarantine and verification.
- A lease-aware atomic mutation bridge.
- Durable staged-payload reload by stable operation identity.
- Host-close reentrant finalization and retryable cleanup.
- Nested object/array ownership and cleanup regressions.

Latest inspected main commit: `5bdab4fcc739884afae543fa619929a3283a71dd` (2026-12-14), which integrates the Host atomic adapter conformance and fencing work. The immediately preceding integration commits include `b0654d8d`, `21da6828`, and `6b8eb902`.

## Current validation boundary

The repository's documentation records repeated GitHub Actions failures in which jobs expose no executable steps or logs (including `steps: null` / runner ID 0). Such runs are infrastructure/runner evidence only; they are not evidence that Go compilation or tests failed, nor evidence that tests passed.

No new test execution was performed as part of this documentation refresh. The current main HEAD must be validated by step-level CI evidence before recent merged work is called test-verified.

## Next development priorities

1. **P0 — CI evidence recovery:** obtain actionable Linux/Windows runner execution for gofmt, `go test ./...`, race, vet, native Windows Automation, and supported cross-compilation.
2. **P1 — Concrete Host atomic adapter:** turn the existing test contract into reusable conformance tests and validate a real transactional Host implementation; keep the in-memory ledger explicitly test-only.
3. **P2 — Durable recovery:** test corruption/interrupted writes, restart recovery, stable payload reload, lease succession, and no-repeat effects across processes.
4. **P3 — Native Automation:** execute the complete Subscribe/Invoke/Unsubscribe and ByRef cleanup/retry lifecycle on Windows.
5. **P4 — VBA semantics:** prioritize exact-statement `Resume`, `Err`, implicit default-member coercion, module Property/UDT/Enum qualification, cross-project export filtering, and array/SAFEARRAY edge cases.
6. **P5 — Compatibility/release evidence:** maintain a reproducible feature matrix and reference-differential corpus; do not infer VBA compatibility from implementation-task completion.

Detailed task checklists and exit criteria are in [`docs/DEVELOPMENT_PLAN.md`](DEVELOPMENT_PLAN.md), under “2026-12-14 — Main-branch development plan refresh”.

## Progress accounting

Before this refresh, the explicit checkboxes in `docs/DEVELOPMENT_PLAN.md` counted 2,650 complete out of 4,207 registered tasks (62.99%). This is a registered-task delivery ratio only; it is not a VBA compatibility percentage. The plan refresh adds new open tasks, so the ratio must be recalculated from the updated file before being reported as the current total.


## Documentation refresh validation update

- Plan checkboxes after the refresh: 2,650 complete / 4,243 registered tasks = 62.46%. This is the documented task-delivery ratio only, not VBA or Office compatibility.
- The documentation commit `128710325a792204e6377ff0667ef3fd53dbc8fd` triggered Actions Run #23308 (`49250733103`). Both jobs (`Test (Go 1.23)` and `Windows native Automation (Go 1.23)`) concluded failure but returned `steps: []`, `steps: null` in the job summary, and no log URLs. The run therefore provides no source-level compile/test result.
- No test pass is claimed. P0 remains the immediate gate.
