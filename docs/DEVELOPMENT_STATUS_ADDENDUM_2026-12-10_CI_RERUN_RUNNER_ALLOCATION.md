# Development status addendum — CI runner allocation remains blocked

Date: 2026-12-10

## Scope reviewed

The current `main` head is `245f9dd34f9d0a643417576e717ca476d7cd010f` (`docs(runtime): include concurrent byref cycle regression`).

The latest implementation batch adds:
- Environment-owned object-reference leases and retryable teardown integration;
- persistent l-value snapshot ownership under the receiving Environment;
- cross-Environment ByRef dependency tracking;
- direct, transitive, and concurrent cycle-rejection regressions.

The repository's `DEVELOPMENT_STATUS.md` contains the detailed per-change record. The current CI workflow includes formatting, full tests, race tests, vet, and Windows native Automation tests.

## CI incident and retry

Workflow run: https://github.com/jilieryuyi/go-vba/actions/runs/48419078698

- Initial attempt: both Linux and Windows jobs failed with `runner_id=0`, no runner name, and zero steps.
- Attempt 2 was requested through the GitHub Actions rerun endpoint.
- Attempt 2 produced the same pre-runner failure: both jobs completed as failed with `runner_id=0` and zero steps.
- The run produced no diagnostic artifacts, and job logs were unavailable.

This is an Actions runner allocation/initialization failure, not evidence of a Go source, formatting, race-detector, vet, or Windows Automation test failure. Equally, it is not a passing validation result.

## Validation status

No source-level test execution is confirmed for this batch. Do not mark the latest lifecycle changes as validated until a run has non-zero runner IDs and non-empty steps.

## Next development gate

Keep the current lifecycle work focused and do not expand into Host Adapter transaction-coordinator production behavior until the runtime is validated.

When Actions runners become available:
1. Inspect formatting and compilation first.
2. Run focused Environment ByRef lifecycle and l-value cleanup regressions.
3. Run `go test ./...`, `go test -race ./...`, and `go vet ./...`.
4. Run Windows native Automation tests.
5. Fix any source-level failures before proceeding to the next lifecycle integration batch.

The next code audit should cover all Environment construction and ownership paths (project/module, procedure activation, Static storage, and class-instance scopes), checking that parent-child and ByRef borrower dependencies are registered and released consistently. Add constructor-path regressions before changing teardown behavior.
