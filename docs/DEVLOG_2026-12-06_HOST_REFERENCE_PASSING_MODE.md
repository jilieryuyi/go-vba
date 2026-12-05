# Host reference passing-mode contract — 2026-12-06

## Change

The Host procedure boundary now accepts a Host `Reference` only for a non-Missing `ByRef` parameter. It rejects references attached to `ByVal` parameters and ParamArray elements during preflight, before identity sampling, lease acquisition, transaction discovery, or any Host read/write callback.

This matches the public `HostProcedureArgument` contract: a reference represents caller-owned storage required by a ByRef parameter. A ByVal parameter or ParamArray element receives a value snapshot, not an alias to Host storage. Previously, an extra reference could cause an adapter `Read` callback to run even though the VBA parameter was value-passed.

The existing Missing+Reference rejection remains in the same preflight phase.

## Regression coverage

- ParamArray element with an attached Host reference is rejected without invoking Host callbacks.
- ByVal parameter with an attached Host reference is rejected without invoking Host callbacks.
- The Missing Optional + Host reference regression remains covered.

## Verification

Committed to `main`. No test-pass claim is made until the Go workflow obtains a runner and executes its steps.
