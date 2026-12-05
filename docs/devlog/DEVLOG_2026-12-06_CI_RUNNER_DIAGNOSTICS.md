# 2026-12-06 — Go 1.23 CI runner diagnostics

## Scope

Investigate the verification state of the latest nested UDT-field ByRef alias regression batch without treating a workflow conclusion as a Go test result.

## Findings

- Latest inspected source-history correction: `538e659b2be1815bc2f6d0fc74a7053f6a3d0612` (`fix(test): close array alias module declaration`).
- The associated Go workflow is run `47557379126` (run number 8581).
- Both jobs completed with failure:
  - `Test (Go 1.23)`, job `145790819967`
  - `Windows native Automation (Go 1.23)`, job `145790820296`
- GitHub's job response contains `steps: null` and `logs_url: null` for both jobs.
- Fetching the Go job log returns `BlobNotFound`; there is no test output, compiler diagnostic, or runner-step evidence to inspect.

## Verification conclusion

The workflow failure does **not** establish that the Go tests or implementation failed. It also does not establish that they passed. The latest nested UDT-field alias test and the preceding array/interface/ByRef regression batches remain **unverified** until a runner exposes actual steps and logs or an equivalent local Go 1.23 environment completes the checks.

Do not mark these tests as passing based only on the workflow status. Do not make a production runtime change based on an infrastructure-only failure.

## Next engineering actions

1. Restore an actionable CI run (runner allocation and job-step/log publication) and rerun the latest commit.
2. On a functioning Go 1.23 runner, execute `gofmt -w` on changed Go files, focused interpreter tests, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
3. Once the alias regressions are verified, continue the ByRef storage-identity matrix with mixed alias topologies involving nested UDT fields, array-element references, and ByVal snapshots. Preserve the semantic distinction between a shared l-value alias and two independent variables that merely reference the same object.
4. Only change production l-value/proxy code when a failing behavioral reproduction demonstrates a runtime defect.

## Evidence boundary

This note records GitHub workflow metadata and the returned log-fetch error only. No local Go command was executed, and no compatibility claim against Microsoft Office is made.
