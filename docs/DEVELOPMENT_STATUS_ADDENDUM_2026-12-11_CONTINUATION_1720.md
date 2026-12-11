# Development continuation — 2026-12-11 (17:20 +08:00)

## Repository snapshot

- Branch: `main`
- Snapshot commit: `84ee62fb6cabafc4511f2162a622934029454d77`
- Project phase: P10 — Host Adapter transaction safety and VBA error-handling compatibility.
- Architecture remains runtime-first. The existing Go Office kernel is outside this repository's implementation scope; future Office integration belongs behind Host Adapter contracts.

## Work completed in the latest batch

- Audited the current Static cleanup/diagnostic workstream and its ownership invariants.
- Confirmed module Static reset closes a shared Environment once even when multiple module/procedure aliases reference it; failed cleanup retains all aliases and retries without double release.
- Confirmed procedure Static cleanup ordering now uses source position and a stable Context registration sequence for synthetic declarations with identical metadata.
- Confirmed tests were corrected so EvaluationContext instances are closed and cleanup failures surface from tests.
- Recent code/test commits include `876d0ef8`, `9876ce88`, `a92d889a`, `ee9c3b13`, and `c551edbd`; the latest snapshot commit `84ee62fb` records the follow-up audit.

## CI status — do not overstate validation

Actions run #23273 (`48753119677`) for snapshot commit `84ee62fb` completed with failure for both Linux and Windows jobs. Jobs API reports `runner_id=0`, empty runner names, and `steps=[]`. No workflow step ran; this is not evidence of a Go compile/test failure and is not a passing test result.

The runner-provisioning blocker remains tracked in [issue #10](https://github.com/jilieryuyi/go-vba/issues/10). All recent source changes remain unverified until actual Linux and Windows runners execute the configured stages and expose logs.

## Next implementation batch

1. Continue the Static ownership audit across module-level aliases, Context procedure-Static aliases, and cleanup dependency tokens. Preserve stable registration order and dependency order; do not use pointer-address ordering.
2. Add only regression tests for concrete uncovered paths: partial progress followed by a later failure, cross-registry alias removal, retry after callback-enqueued cleanup, and deterministic diagnostics.
3. Resume the Host Adapter conformance path: exercise scalar and array ByRef transaction rollback, object-reference ownership, cleanup retry, and error precedence through the public adapter surface.
4. Keep native event-source lifecycle coverage intact: successful Advise/Invoke/Unadvise, native ByRef event write-back, in-flight Invoke unsubscribe reentry, and STA-bound cleanup retry.
5. Restore runner-backed validation. Do not weaken tests or mark work complete based on workflow metadata without runner steps.

## Acceptance policy

For each code batch, inspect the exact diff, run formatting and targeted tests where execution is available, then run the full Go test/race/vet and Windows native/cross-compile matrix. Record each result separately. If the runner is not assigned, record validation as blocked rather than passed.

