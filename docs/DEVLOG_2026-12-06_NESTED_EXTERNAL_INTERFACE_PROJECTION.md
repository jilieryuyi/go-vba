# Nested external interface projection hardening — 2026-12-06

## Runtime change

Updated `internal/interpreter/external_interface_view.go`.

Previously, `QueryExternalInterface` removed at most one existing external interface wrapper. A deeper chain could therefore retain intermediate projection objects as the new view's instance. That was usually transparent for dispatch and identity, but it made projection depth observable and caused nested disposed/cyclic chains to fail inconsistently.

The query path now:
- trims and validates the requested interface name before capability checks;
- preserves the fast path when the current view already exposes the requested interface;
- fully unwraps differing external interface views before creating the next projection;
- rejects nil/disposed layers and cyclic wrapper chains with `ErrObjectDisposed`.

The helper is deliberately limited to `externalInterfaceView`; it does not unwrap arbitrary host identity providers, whose identity semantics remain the responsibility of `runtime.ObjectIdentityProvider`.

## Regression coverage

Extended `internal/interpreter/external_interface_identity_test.go`:
- query a new interface through two nested existing views;
- accept surrounding whitespace in the requested interface name and store the normalized name;
- verify the resulting projection points directly at the original host object;
- reject cyclic and nested disposed projection chains.

## Verification

CI currently cannot allocate runners (recent jobs report runner_id=0 and steps=0). The changes have not been compiled or executed; no test-pass claim is made.
