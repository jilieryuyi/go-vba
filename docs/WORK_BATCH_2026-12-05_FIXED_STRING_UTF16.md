# Development batch — 2026-12-05

## UTF-16 fixed-length String boundaries

### Change

Added `TestNormalizeFixedLengthStringUsesUTF16CodeUnits` to `internal/interpreter/fixed_string_udt_test.go`.

The regression cases cover:

- A supplementary-plane character (`😀`) occupying two UTF-16 code units, followed by one padding space at width 3.
- Truncation at a boundary after a complete supplementary-plane character (`A😀B` to width 3 becomes `A😀`).
- Padding after a supplementary-plane character (`A😀` to width 4 becomes `A😀 `).

The test calls the existing normalization function directly. It does not claim broader Office compatibility beyond the UTF-16 code-unit behavior implemented by that function.

### Commit

- `9fd65a713d09266184f185b3fd0344d0fc685d55`

### CI diagnosis

The workflow definition is structurally ordinary: checkout, Go 1.23 setup, gofmt, `go test ./...`, and `go vet ./...`. The failed runs still report no job steps and no runner allocation, so they do not provide a test failure trace. Workflow/job log retrieval has not returned usable logs.

### Verification

- No local Go test execution was performed.
- The UTF-16 boundary test and the earlier ByRef tests remain unverified.

### Next

- Inspect the new commit's Actions run and attempt logs if a runner is allocated.
- If CI remains zero-step, isolate whether the GitHub Actions service/repository runner allocation is the blocker rather than changing source code without evidence.
- Continue with negative ByRef width-mismatch tests once a runnable test environment is available.
