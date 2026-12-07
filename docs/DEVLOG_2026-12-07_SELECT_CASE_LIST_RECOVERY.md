# Select Case test-list recovery

Date: 2026-12-07

## Problem

The parser previously returned immediately when it encountered an empty item in a comma-separated Case test list. For input such as `Case 1,,2`, this discarded the valid test after the malformed slot and left the remaining comma sequence to interfere with statement recovery.

## Change

Updated `parseCaseTests` to recover locally within the Case test list:
- A missing leading item (for example `Case ,1,2`) is diagnosed and skipped.
- An empty middle item (for example `Case 1,,2`) is diagnosed while preserving the later valid test.
- Repeated comma runs are consumed as malformed empty slots rather than leaking into the Case body parser.
- A trailing comma remains an error and does not fabricate a test.
- Case bodies, following Case clauses, and colon-separated inline bodies remain available after recovery.

Added parser tests for leading, middle, and repeated empty items. The tests assert that both valid literals survive in the AST, both Case bodies remain present, and PAR140 has a valid source span.

Added interpreter coverage with instrumented built-in functions. It verifies that the Select Case selector is evaluated exactly once, Case tests are evaluated in source order, and neither later tests in the same Case list nor subsequent Case clauses are evaluated after the first match.

## Commits

- Parser recovery: `adbe44c633428440d83ba3eaa2ff6413d782eeab`
- Parser regressions: `cb8697d34f74b1e8b60ce98e37c9b0be95cfbc43`
- Interpreter lazy-evaluation regression: `994818555ccebb9e279fdefde6744a6e794d6c82`

## Verification

No local Go toolchain execution was available during this change. GitHub Actions status must be checked for the latest commit. No gofmt, focused test, full test, race, or vet pass is claimed until a runner provides actual step logs.
