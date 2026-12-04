# 2026-12-04 — Forwarded ByRef Variant UDT array subscript failure

- Added `TestByRefVariantUDTArrayMutationSurvivesForwardedSubscriptError`.
- The test stores a typed UDT array inside a Variant field of a UDT, passes that field through two ByRef procedure frames, performs one valid element mutation, then deliberately indexes beyond the array upper bound in the innermost procedure.
- The caller handles the propagated failure with `On Error Resume Next`, continues execution, and verifies that the completed write remains visible. It also verifies `Err.Number = 9`, the canonical description `Subscript out of range`, and restoration of the caller's procedure/error frame.
- This adds a distinct runtime-generated failure path to the existing explicit `Err.Raise` forwarding coverage; it does not infer that all ByRef Variant/UDT combinations are complete.
- Test commit: `e22ec5a`.
- The repository's recent Actions jobs have repeatedly failed before obtaining a Runner (`runner_id=0`, empty steps). This new test has not been executed in a Go toolchain in the current environment; do not mark it as passed until a real `gofmt`, `go test ./...`, and `go vet ./...` run is available.
- Next: inspect the exact failure and frame restoration behavior for forwarded ByRef Variant UDT values when a nested UDT field conversion fails, then broaden the same matrix to Property Get/Let/Set forwarding without duplicating already-covered explicit Raise cases.
