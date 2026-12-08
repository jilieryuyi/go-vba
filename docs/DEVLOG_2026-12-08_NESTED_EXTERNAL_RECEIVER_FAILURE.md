# Nested external receiver failure boundary

## Change

Added an interpreter regression for a parsed VBA assignment whose nested Host receiver chain fails before reaching an external indexed Property Set target:

    Set root.Child.Child.Item = child

The root Child getter returns the intermediate Host object. The intermediate object's Child getter then returns an error.

## Invariants verified

- Each receiver getter runs exactly once.
- The original intermediate getter error is returned from statement execution.
- No external PropertyPutRef dispatch is issued after receiver resolution fails.
- The evaluation context can still be closed after the failure.

## Scope

This is a failure-boundary regression, not a new Host adapter capability. It preserves the runtime-first architecture: VBA evaluation and l-value resolution remain in GoVBA; integration with the existing Go Office kernel remains a later Host Adapter concern.

## Validation status

The regression has been committed, but execution is not yet verified. Recent GitHub Actions runs have failed before runner allocation (runner_id=0, no job steps), so those failures do not establish a Go test failure. Re-run focused interpreter tests and the full Linux/Windows Go 1.23 matrix on functioning runners.