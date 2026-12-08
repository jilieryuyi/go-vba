# External indexed Property ByRef Resume Next coverage

Date: 2026-12-08

## Scope

Extend the existing source-level regression for forwarding an external indexed Property as a ByRef argument to a Host default-member call. The covered error boundary now includes failures while reading the indexed Property as well as failures while writing a ByRef-updated value back.

## Regression coverage

The integration test in `internal/interpreter/host_member_test.go` now covers:

- Successful external indexed Property Get/Put forwarding with index expressions evaluated exactly once.
- Property Put failure during ByRef writeback, with ordinary error propagation and a separate `On Error Resume Next` path.
- Property Get failure before the outer Host receives the ByRef argument, with ordinary error propagation and a separate `On Error Resume Next` path.
- The Get-failure Resume Next case asserts a non-zero `Err.Number`, execution of the following statement, and no Property Put after the failed Get.

## Validation

Test source commit: `bc713ede092cb6c3f488c1e92365331a9e1e14d8`.

GitHub Actions run #16562 was queued when this note was written. The preceding run #16561 failed both Go 1.23 jobs with no exposed job steps or logs. No local Go command was run. Therefore compilation, focused tests, full tests, gofmt, race, vet, and Windows Automation behavior remain unverified.

## Next

1. Obtain readable CI evidence for the test commit.
2. Add Optional/defaulted external indexed-property argument coverage, including omitted arguments and source-order evaluation.
3. Design chained external receiver forwarding so a receiver expression is evaluated once and its assignable identity is retained; do not restore speculative receiver probing that can duplicate side effects.
