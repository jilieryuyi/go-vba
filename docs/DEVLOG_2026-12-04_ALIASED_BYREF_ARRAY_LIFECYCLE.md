# 2026-12-04 — Aliased ByRef array Erase and reallocation

- Added `TestStandardProcedureAliasedByRefArrayEraseAndReallocate` and `TestStandardProcedureForwardedAliasedByRefArrayEraseAndReallocate`.
- The second test forwards the same array through two ByRef parameters into a nested procedure frame before Erase and reallocation, verifying that alias identity survives both forwarding layers.
- The same caller dynamic array is passed to two ByRef array parameters.
- The procedure executes `Erase` through the first alias, allocates a new non-zero-based range through the second alias, and writes both elements.
- Assertions verify caller-visible lower/upper bounds and element values after the procedure returns. This specifically checks that Erase and subsequent allocation operate on the shared caller cell rather than a stale per-parameter array snapshot.
- Test commit: `4870a02`.
- No runtime implementation was changed because this commit adds a regression for an adjacent lifecycle transition not previously asserted by the aliased-parameter test.
- Go tests have not been run locally; CI execution and runner logs must be checked before treating this behavior as verified.

## CI status

- Workflow Run `47343867114` completed with conclusion `failure`.
- Job `145078353760` (`Test (Go 1.23)`) returned no `steps` and no `logs_url`; the failure is not diagnostically attributable to compilation, formatting, or test assertions from the available data.
- No local Go toolchain execution was available in this session. `gofmt`, `go test ./...`, and `go vet ./...` remain unverified.

## Handled runtime error through aliased parameters

- Added `TestStandardProcedureAliasedByRefArrayMutationSurvivesHandledError`.
- The same caller array is passed to two ByRef parameters. The procedure mutates an existing element, grows the array with `ReDim Preserve` through the first alias, writes a new element through the second alias, and then deliberately accesses an out-of-range element.
- The caller uses `On Error Resume Next`, performs another write after the failed call, and asserts the preserved mutation, new element, upper bound, VBA error 9 metadata, and restored procedure frame.
- Test commit: `dd31b20`. This is regression coverage only; no runtime implementation change was made.
- No workflow run was returned for this commit at the time of recording. No local Go toolchain result is available; formatting, unit tests, full tests, and vet remain unverified.

## Variant-held array aliasing

- Added `TestStandardProcedureAliasedByRefVariantArrayParameters`.
- A single `Variant` variable containing the result of `Array(10, 20)` is passed to two `ByRef Variant` parameters. The procedure writes the first element through one alias and the second element through the other.
- Assertions verify that both updates are visible through the caller's Variant-held array after return. This distinguishes ByRef aliasing of a Variant cell from the typed dynamic-array parameter path.
- Test commit: `08f14ef`. No runtime implementation change was made. No workflow run or local Go execution result is available yet.

## ByVal Variant array isolation

- Added `TestStandardProcedureByValVariantArrayIsolatedFromCaller`.
- A Variant variable holding `Array(10, 20)` is passed to a `ByVal Variant` parameter. The callee mutates both elements through its local parameter; the caller's original elements are asserted to remain 10 and 20.
- This complements the existing aliased `ByRef Variant` test and pins the intended distinction: ByRef retains the caller cell; ByVal receives an isolated Variant value whose mutable array payload must not leak element writes back to the caller. Host object references remain identity-preserving under `Variant.Clone` and are covered by the runtime clone tests.
- Test commit: `e491391`. No runtime implementation change was made; no workflow run or local Go execution result is available yet.

## CI runner investigation

- Latest workflow run observed for the status commit: Run `47344740914`, attempt 1 failed in under two seconds. Job `145081372134` had `runner_id=0`, an empty `steps` list, and no runner name; its log artifact endpoint returned `BlobNotFound`.
- Retried only failed jobs (attempt 2). The replacement job `145081652874` also completed as failure with `runner_id=0` and no steps. This is consistent with a runner/job provisioning failure before checkout, not evidence that `gofmt`, `go test`, or `go vet` ran or failed.
- The ByVal Variant test remains unverified. Repository workflow configuration is enabled for pushes to `main`; the failure currently appears to occur before the first workflow step. Investigate GitHub Actions runner availability/permissions separately from code correctness.

## ByVal Variant array object-reference semantics

- Refined the ByVal Variant array regression to cover the distinction between copied value storage and shared host-object identity.
- The callee changes a scalar array element and invokes a method on a host object stored in another element. The caller's scalar element remains unchanged, while the host object receives the method call and remains the same reference after the call.
- This avoids duplicating the existing scalar-only ByVal array isolation regression and directly verifies the runtime contract documented by `Variant.Clone`: language-owned arrays are copied; opaque host objects retain identity.
- Test commit: `7679748`. Awaiting GitHub Actions execution; prior CI failures were before runner startup, with no Go test result.

## Latest CI observation for the expanded regression

- Push workflow runs `47345333899` (test commit) and `47345374215` (devlog commit) both ended as failures before a runner was assigned. Their jobs report `runner_id=0` and `steps=[]`.
- Therefore the new array/object test has not yet been compiled or executed by Actions. No test-pass claim is made. This repeated infrastructure failure needs repository Actions runner investigation; it is not a source-level diagnosis.

## Nested UDT values inside ByVal Variant arrays

- Added `TestByValVariantArrayDeepCopiesNestedUDTAndPreservesHostObjectIdentity` in `internal/interpreter/udt_byval_object_identity_test.go`.
- The test passes a Variant array containing a UDT to a ByVal Variant parameter. The callee changes a nested scalar field and invokes a method on a nested host-object field. The caller's nested scalar must remain unchanged, while the same host object receives the call and retains identity.
- This closes a distinct copy-boundary case: array clone -> UDT clone -> scalar isolation, while opaque host-object references remain shared. No runtime implementation was changed because the current `Variant.Clone()` path already recursively clones arrays and UDT fields.
- Test commit: `b70fd57`. Actions run `47345669599` was queued at the time of recording; execution result pending.

## Forwarded ByRef Variant array containing a UDT

- Added `TestByRefVariantArrayForwardsNestedUDTMutationAcrossProcedureFrames`.
- The caller stores a UDT inside a Variant array, passes the Variant cell ByRef to a forwarding procedure, and that procedure forwards its parameter ByRef again. The innermost procedure mutates a UDT field through the array element; the caller must observe the mutation.
- This specifically exercises reference-cell forwarding across two procedure frames, distinct from ByVal clone semantics and from forwarding a declared typed array.
- Test commit: `5d86409`. Execution status is pending CI; no local Go test execution is available in this environment.

## ByRef binding to a UDT field inside a Variant array element

- Added `TestByRefUDTFieldInsideVariantArrayElementWritesBack`.
- The call passes `values(0).Count` as a scalar `ByRef Long` argument, where `values` is a Variant array and its element is a UDT. The callee increments the field through the parameter; the caller must observe the updated field.
- This covers the composed l-value proxy path (Variant array element -> UDT field -> ByRef parameter), not merely mutation through a Variant array parameter. It is a targeted regression test; runtime behavior remains unverified until CI can execute Go tests.
- Test commit: `2ba124c`.

## Property Let ByRef over a nested Variant-array UDT field

- Added `TestClassPropertyLetByRefVariantArrayNestedUDTFieldWritesBack` in `internal/interpreter/property_let_byref_test.go`.
- The Property Let value parameter is declared `ByRef Long`; the assignment supplies `values(0).Count`, where `values` is a Variant array containing a UDT. The setter increments the parameter and the caller must observe the field update.
- This connects the previously tested composite l-value proxy chain to the Property Let invocation path. Existing scalar Property Let ByRef coverage did not combine these two dimensions.
- Test commit: `193b7bc`. Go tests have not been executed locally; Actions status must be checked separately.

## Property Let ByRef parenthesized actual-argument semantics

- Code inspection found that `assignPropertyWithArguments` resolved a ByRef setter value directly with `resolveLValue`, bypassing `bindProcedureArgumentValue`'s explicit `ParenthesizedExpression` handling.
- Updated the ByRef value-parameter path to use the shared binder. Parentheses now produce the same forced-temporary/ByVal behavior as ordinary procedure arguments; unparenthesized l-values remain aliased.
- Kept the ByVal setter path on the already evaluated `value.Clone()` to avoid evaluating side-effecting assignment expressions twice.
- Added `TestClassPropertyLetParenthesizedByRefValueDoesNotMutateCaller`: the setter mutates its parameter and stores the result; `(sourceValue)` must leave the caller at 10 while the property stores 11.
- Implementation commit: `ecf07bf`; regression test commit: `a4623ed`. Execution remains pending CI.

## Property Set shares the forced-ByVal correction

- `assignPropertyWithArguments` is the common indexed/default property setter path for both Property Let and Property Set. The prior `ecf07bf` fix therefore applies to both setter kinds; no separate runtime patch was needed.
- Added `TestClassPropertySetParenthesizedByRefValueDoesNotMutateCaller` to exercise the object-assignment (`Set`) path: the setter clears its ByRef Variant parameter, but `Set holder.Child = (sourceObject)` must leave the caller's object variable unchanged because parentheses force a temporary.
- Regression-test commit: `495407c`. Test execution remains pending because the hosted Actions runner has not been provisioned.
