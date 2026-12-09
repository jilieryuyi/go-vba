# Class-owned proxy lifecycle audit — 2026-12-09

## Additional stale callback paths found

The audit continued beyond the generic LValue constructors and found two class-runtime paths that can retain caller-owned or instance-owned callbacks:

1. `classInstance.memberCell` returned a cell whose closures call `ReadMember` / `LetMember` / `SetMember`, but the cell was not bound to the owning EvaluationContext.
2. `hostMemberArgumentWithReference` created a ByRef parameter cell whose closures directly call the supplied `runtime.ArgumentReference.Read/Write`. A retained parameter cell could therefore call caller-owned storage after its class instance's Context had been closed.

A third path was found in WithEvents field wrapping: the wrapper cell called into the backing field and event-binding logic but was installed directly into the class field Environment without Context binding.

## Fixes

- `classInstance.memberCell` now uses `o.context.attachProxyRevision`.
- Host-supplied ByRef parameter cells record `o.context` as their proxyContext when they wrap an ArgumentReference.
- WithEvents field wrapper cells are now attached to the EvaluationContext before being installed in the field Environment.
- These changes preserve the existing narrower Environment lifecycle behavior while preventing stale class/ByRef callbacks from reaching their targets after Context.Close.

## Regression tests

Added:
- `TestClassMemberCellRejectsCallbacksAfterContextClose`
- `TestClassHostByRefArgumentRejectsCallbacksAfterContextClose`

The ByRef test confirms that the caller reference is read once during binding, but no further Read/Write callback is invoked after Context.Close.

## Commits

- 25c1ab7f44ed06106efd683ca2c6cb7294494a8b — bind class member and ByRef proxies to Context lifetime.
- 02eb8b5f0dc66d8d1edc381a7ade52307dadc938 — test stale class member and Host ByRef callback rejection.
- 5717ec3a17d5d3097a5136ec86518f744928b100 — make the ByRef regression fixture explicitly declare Long.
- 44894e6e357bdb440916ef339631c5efa6dd37c4 — normalize lifecycle comment formatting.

## Verification

The regression tests are committed but have not been executed locally. Recent GitHub Actions jobs for this repository are failing before Runner assignment: `runner_id=0`, no workflow steps, and completion within approximately two seconds. The logs are unavailable. This does not prove a Go test failure and does not count as a successful test run.

## Next

Continue auditing all remaining class-runtime callback wrappers and ByRef snapshot/alias paths. Keep Context.Close and Environment.Close boundaries distinct: Context.Close invalidates Context-owned external callbacks, while Environment.Close invalidates references to the exact storage owner being torn down.

## Latest workflow observation

The workflow triggered by the ByRef fixture update is run 48194682316. Both jobs again completed with `runner_id=0`, zero steps, and failure conclusions. The job did not reach a runner; the code remains unverified by CI.
