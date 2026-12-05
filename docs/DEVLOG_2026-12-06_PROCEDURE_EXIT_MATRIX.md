# 2026-12-06 — Procedure exit compatibility matrix

## Coverage expansion

The procedure-boundary guard now has table-driven regression coverage across the five procedure kinds:

- Sub
- Function
- Property Get
- Property Let
- Property Set

The matrix verifies the matching exit statement for each kind and representative mismatches. It also checks that execution depth and call-stack state return to their baseline after both successful exits and rejected exits.

## Semantics

- `Exit Sub` is consumed only by a Sub.
- `Exit Function` is consumed only by a Function.
- `Exit Property` is consumed by Property Get/Let/Set.
- A mismatched procedure-exit signal is rejected at the callee boundary and cannot unwind into a caller.

## Validation

The matrix test is committed but has not yet been executed in CI. Recent workflow runs have failed before runner allocation (`runner_id=0`, zero steps). No test-pass claim is made.

## Next

Once CI can allocate runners, run the interpreter package and full suite. Then continue with Property Let/Set argument and assignment semantics, rather than treating the exit matrix as complete property-procedure compatibility.
