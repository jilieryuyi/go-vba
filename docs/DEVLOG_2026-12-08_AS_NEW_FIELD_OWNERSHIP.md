# 2026-12-08 — As New field ownership

## Defect

The lazy variable installed by \`EvaluationContext.declareAsNew\` was inserted
directly into \`Environment.values\` without setting \`ownerEnvironment\` or
appending the cell to \`Environment.order\`. \`Environment.Close\` deliberately
closes only cells owned by that environment, so an instantiated As New child
could be skipped when its parent class environment was closed.

The custom As New write callback also stored \`Variant.Clone()\` directly. That
bypassed the normal variable ownership path: it did not acquire an independent
object-reference lease for the replacement and did not release the previous
value when replacing it.

## Changes

- Added \`variable.replaceOwnedValue\` to share the normal retain-then-commit-
  then-release sequence for owned variable values.
- Routed ordinary variable assignment through the helper.
- Routed As New lazy creation and Set assignment through the same helper.
- Registered As New cells with their owning environment and declaration order,
  allowing Environment.Close to release their current value and retry pending
  cleanup obligations.
- Added \`TestClassAsNewFieldIsOwnedByParentEnvironment\`, covering lazy child
  creation, \`Set ... = Nothing\` releasing the old child, lazy recreation, and
  parent teardown releasing the recreated child.

## Validation status

The source and regression test are committed. No Go test has been executed in
this session. The most recent GitHub Actions jobs are failing before a runner
is assigned (runner ID 0, no job steps); job logs are not available from the
Actions log endpoint. This is consistent with an Actions infrastructure or
account-level execution problem, not evidence of a test failure. Confirm the
repository's Actions/billing availability and rerun CI before treating the
change as verified.

Required checks:

- \`gofmt -w internal/interpreter/environment.go internal/interpreter/context.go internal/interpreter/class_as_new_ownership_test.go\`
- \`go test ./internal/interpreter -run TestClassAsNewFieldIsOwnedByParentEnvironment\`
- \`go test ./...\`
- \`go test -race ./...\`
- \`go vet ./...\`
