# 2026-12-06 — With execution and Resume context

## Runtime behavior

The interpreter now executes `With` statements by evaluating the receiver once, pushing the resulting Variant onto a scoped receiver stack, executing the body, and restoring the previous stack depth on every return path.

Leading-dot expressions use the top receiver for:
- member reads;
- Let/Set member assignments through the normal host property-cell adapter;
- implicit member method calls through the host member invocation contract.

Nested With blocks naturally shadow the outer receiver and restore it after completion.

## Error recovery

A nested execution error can unwind out of the With body to a procedure-level error handler. The nested continuation now carries a snapshot of the active With receiver stack. When Resume or Resume Next replays a synthetic continuation block, the block restores that receiver snapshot for the duration of replay. If the replay faults again, the active stack is attached to the next continuation.

## Tests added

- implicit member reads and assignments;
- nested With receiver shadowing/restoration;
- implicit member method invocation;
- receiver-stack cleanup after an unhandled body error;
- Resume Next preserving the receiver for the remaining With body.

## Explicit limitations

- Writable implicit UDT fields are not yet supported because a copied UDT Variant does not identify the original storage cell. The interpreter rejects this path instead of silently mutating a detached value.
- Additional tests are still needed for With nested inside every loop continuation shape, repeated faults, and Exit For / Exit Do.

## Validation

Changes are committed to main. GitHub Actions jobs currently terminate before any runner is assigned (runner_id=0 and no steps), so the test suite has not been executed in CI.
