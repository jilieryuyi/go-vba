# 2026-12-07 — For Each control-variable ByRef writeback recovery

## Coverage added

Added internal/interpreter/foreach_assignment_resume_test.go with three regressions for the existing For Each assignment continuation:

- Resume retries the exact element whose control-variable writeback failed; the body runs once for that element.
- Resume Next abandons only the element whose writeback failed and advances the same enumeration.
- Repeated Resume writeback failures re-arm the same element continuation and do not fetch a later element or replay a completed body.

The test models a ByRef control variable using the interpreter variable's readValue/writeValue hooks. The first writeback fails before publishing to the backing cell; successful retries publish normally. Assertions cover attempted values, body count, sum, handler count, and cleared loop/error-handler state.

## Expected results

- Resume, one transient failure: attempts [2,2,3], body count 2, total 5, handler count 1.
- Resume Next, one transient failure: attempts [2,3], body count 1, total 3, handler count 1.
- Resume, two transient failures: attempts [2,2,2,3], body count 2, total 5, handler count 2.

## Nested-loop coverage

Added nested For Each cases to the same regression file (commit febc82a2). They fail the inner control-variable writeback while both inner and outer enumerators are active. Resume retries the same inner element and preserves both enumerators; Resume Next skips only that inner element, then continues the inner and outer loops. The tests assert exact element attempts, arithmetic totals, one outer enumerator, one inner enumerator per outer iteration, and final enumerator positions.

## Verification

Test commits: 070fa722 (initial coverage), fb5fc7cc (repeated Resume case), febc82a2 (nested For Each recovery). GitHub Actions did not return a run for the latest commit at the time of this update. Earlier Actions runs in this repository have failed before exposing runner steps. No Go test, gofmt, race, vet, or Windows Automation pass is claimed.
