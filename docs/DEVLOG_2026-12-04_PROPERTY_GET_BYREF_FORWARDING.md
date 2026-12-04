# 2026-12-04 — Indexed Property Get ByRef forwarding

- Added `TestIndexedPropertyGetForwardsByRefArgumentToCaller`.
- The test invokes an indexed `Property Get` with a caller variable as its ByRef index argument.
- The accessor forwards that parameter to a second procedure, which mutates it.
- Assertions verify both the Property Get return value and the caller's variable reflect the mutation.
- This extends the existing Property Let/Set ByRef coverage to the Property Get dispatch path and exercises forwarding through an accessor frame.
- Test commit: `61183a9`.
- Execution remains unverified: recent GitHub Actions jobs terminate before runner allocation (`runner_id=0`, no steps). Do not report this test as passing until a Go toolchain executes formatting, tests, and vet.
- Next: cover Property Set forwarding of both index and object-value arguments through a helper procedure, then consolidate accessor argument-binding behavior where the implementation genuinely diverges.
