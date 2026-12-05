# Development batch — 2026-12-05

## ByRef fixed-length String storage through UDT paths

### Changes

Extended `internal/interpreter/fixed_string_byref_test.go` to cover three real procedure-call l-value paths:

- A fixed-length String array element passed as `ByRef`.
- A fixed-length String field on a UDT value passed as `ByRef`.
- A fixed-length String field on a UDT array element passed as `ByRef`.

Each callee declares `ByRef target As String * 5` and applies `LSet target = source`. Each test reads the caller's original storage after the procedure returns and expects `"abc  "`.

These tests exercise argument binding, `resolveLValue`, UDT field-cell creation, array-element proxy creation, and write-through to caller storage.

### Commits

- Initial array-element ByRef test: `b2eef14f5af314e2006336822bfda37ba267b3dc`
- UDT ByRef expansions: `e49b390a1eba15b027de8b59524cfd402d4f5bfe`

### CI status

- The push run for the initial ByRef test (`47538024192`) failed immediately on both jobs.
- Both job records show empty step lists, zero runner IDs, and execution durations of about one second. The available metadata contains no Go compiler/test output; this is consistent with job initialization/runner allocation failure, but the root cause is not confirmed.
- No local Go test execution was performed. The tests remain **unverified**.

### Next

- Obtain a CI run that actually starts its steps, or inspect the workflow/runner configuration to diagnose the zero-step failures.
- Verify parser acceptance and focused test behavior before making runtime changes.
- If tests run and expose a metadata loss, fix the exact proxy boundary rather than adding parallel fixed-string special cases.
