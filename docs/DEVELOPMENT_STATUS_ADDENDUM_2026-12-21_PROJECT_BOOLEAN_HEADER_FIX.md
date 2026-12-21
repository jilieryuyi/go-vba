# 2026-12-21 — Project class-module Boolean header regression repair

## Plan

- [x] Inspect the Linux Go 1.23 job log from Actions run #26542 and isolate the common failure across class-module header tests.
- [x] Trace `Attribute VB_* = True/False` through the parser and project loader; confirm the parser represents VBA Boolean keywords as `*ast.LiteralExpression` with `token.Keyword`, while the project header helper incorrectly accepted only `*ast.IdentifierExpression`.
- [x] Correct the shared Boolean header decoder to accept only the `True`/`False` keyword literals. Keep malformed values rejected.
- [x] Reuse the existing `internal/project/model_test.go` coverage for all five Boolean class attributes, project-kind policy, last-attribute-wins, and VBP loading; no new test file.\n- [x] Add `TestLoadSourcesRejectsNonBooleanClassHeaderValues` to that same file for numeric, string, identifier, and expression values; malformed values remain rejected.
- [ ] Verify focused `internal/project` tests and the full Linux test/race/vet matrix through an Actions run with actual job steps.
- [ ] Verify Windows native tests/Vet/checkptr and Windows amd64/arm64 cross-compilation; continue the independent Automation lease/ownership and unsafe.Pointer workstreams.

## Root cause and implementation

Actions run #26542 (run ID `50701687184`) exposed a cluster of failures in `TestLoadSourcesResolvesEachClassModuleBooleanAttribute`, project-kind policy tests, last-occurrence tests, and VBP loading. The error was not a project-policy defect: the parser emits `True` and `False` as `LiteralExpression` nodes, but `booleanHeaderValue` asserted `IdentifierExpression`. Consequently every Boolean header value was treated as malformed before policy evaluation.

Updated `internal/project/module_header.go` so the shared decoder recognizes only keyword literal tokens `True` and `False`. Other literal values, identifiers, and expressions remain invalid Boolean header values. Existing tests already cover the affected paths and remain consolidated in `internal/project/model_test.go`.

## Progress and validation

- Implementation: **complete**.
- Existing regression coverage: **already present; reused without adding files**.
- Focused/local test execution: **not available in this execution environment**.
- Actions validation: source-only run #27287 (ID `50762716874`) was cancelled before jobs were exposed. The latest test HEAD run #27290 (ID `50762801746`) is pending with zero jobs currently exposed. These are queue/cancellation states only; no pass or test failure is inferred.
- Related Linux runtime failures in Automation dispatch-reference and owned-reference lifecycle tests, Windows unsafe.Pointer Vet diagnostics, and runtime timeout are independent follow-up work; this fix does not claim to resolve them.

## Commits

- `db8f4e28f03fb518f001cf583394bde11b60038c` — `fix: accept Boolean literal module attributes`.\n- `ba9bf2cc67f94ebe5732ba52afdb4363f4b13a23` — added malformed-value regression cases.\n- `3bcefeb3edd6b43bd7dbafa980468a54aebb5f62` — corrected fixture line separators.

