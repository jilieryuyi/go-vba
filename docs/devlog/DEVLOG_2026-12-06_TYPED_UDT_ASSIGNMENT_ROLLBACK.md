# Typed UDT assignment failure preserves destination

## Test added

Added `TestTypedUDTVariableRejectsForeignIdentityWithoutMutation` in commit `2376d866`.

The test creates two independent project contexts with same-named private UDT declarations. In the owner project, a typed `Record` variable is initialized with a local value. A same-named value from the foreign project is then assigned through the interpreter's normal statement execution path.

The assignment must fail with `ErrUDTTypeMismatch`. The test verifies both the original field value and the target's declaration identity remain unchanged.

## Why this matters

The repository already had lower-level environment identity validation and UDT array identity tests. This adds coverage at the language execution boundary, where assignment evaluation, type validation, and destination mutation meet.

## Verification

No local Go toolchain is available in this session. The test is committed but not execution-verified. GitHub Actions must allocate a runner and execute the test before it can be treated as passing.

## Next

Review typed array and nested UDT graph validation for language-level assignment paths, then add a rejected foreign UDT array Property Get or variable assignment case if a deterministic fixture can be built without artificial faults.
