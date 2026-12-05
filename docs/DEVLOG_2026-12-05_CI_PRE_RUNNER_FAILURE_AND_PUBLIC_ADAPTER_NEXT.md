# 2026-12-05 — Go 1.23 CI job fails before runner allocation

## Evidence

- The push workflow for test commit `00c36be14d4a1f770f3c269256cf7cd4b77c07d9` is Run #6285 (`47453491677`).
- Its only job, `Test (Go 1.23)` (`145460967098`), reports `conclusion=failure`, but has `runner_id=0`, an empty `runner_name`, and `steps=[]`.
- The job was created, started, and completed within the same second. The next documentation-only commit's Run #6290 (`47453689369`) has the same pre-runner shape.
- The checked-in workflow still has ordinary checkout, setup-go, gofmt, `go test ./...`, and `go vet ./...` steps. No job step ran, so this evidence does not indicate a Go compile/test failure.

## Decision

Do not change Go source or CI workflow in response to these failures: there is no executed step or diagnostic log tying the result to either. Do not report tests, formatting, race checks, or vet as passing. Re-run or investigate Actions service/repository runner availability separately when a job can actually be assigned a runner.

## Development continuation

Continue implementation on `main` without duplicating the already-landed alias-provided Lease negotiation. The next runtime-facing milestone is to define and implement a stable public Host ByRef adapter boundary in the top-level `govba` package, including identity and optional lease/versioned capabilities, while keeping Office object models outside the VBA runtime and behind the Host Adapter. Before exposing it, map every internal capability and error contract and preserve source compatibility. Add public-package integration tests; accept only after a real Go 1.23 run executes all steps.

## Verification status

- Repository source and workflow were inspected remotely.
- No local Go toolchain or repository checkout was available in this execution environment.
- No Go tests were executed in this turn.
- CI status is blocked before runner allocation; it is not a code-level test result.
