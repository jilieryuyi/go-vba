# 2026-12-08 — separate read-only lookup from reconciliation

## Important correctness refinement

The first bridge draft delegated Runtime status lookup to the public
`HostArgumentTransactionRecovery.ResolveHostArgumentTransaction` capability.
Review found this unsafe: Resolve may drive a durable CommitDecided operation
to completion. Calling it from a method documented as read-only could publish
Host data as a side effect of a status query.

That delegation was removed. The public contract now has a distinct optional
`HostArgumentTransactionStatusLookup.LookupHostArgumentTransaction`
capability, explicitly forbidden from changing registry state or publishing
Host data. `HostArgumentTransactionOperationRequest.Lookup` validates the
request and returned resolution, respects cancellation, and converts adapter
panics to errors. The Runtime bridge now requires this strictly read-only
capability and never calls Resolve.

Tests verify that:
- CommitDecided remains distinguishable from Prepared;
- the read-only request API calls Lookup but never Resolve;
- adapter panics are converted to errors;
- pre-cancelled contexts do not enter adapter callbacks;
- Runtime bridge preserves all five public resolution states and maps stable
  not-found/fingerprint-mismatch errors.

## Commits

- `00c76dd74b1f5668b587d4366d5381a17349da4c` — read-only public capability.
- `1d523c19db6c9273b2b796ddc8e1779f6d5be1ac` — request Lookup API.
- `cc36125d5f98d5824b2abcd6dab2355a3aff4519` — bridge uses only read-only capability.
- `c68ba2d910cd7dee7af9e3d68d0d375d4f8121e1` — bridge read-only tests.
- `30410fb9b2570c353ec2bee65533a1765a05db2c` — request-level safety tests.
- `84c30f0d490c06b1c8edb321f1a409ad44d6cbdb` — canonical request construction in tests.
- `49e30c7921cec992b8aa062a6b7e0eed16cca67b` — compile-time interface assertion.
- `b2454a966cd2d786634405c36535f908f154db61` — conformance clarification.

## Validation

No local Go commands were executed. CI logs for the earlier bridge run were
not available from GitHub; the latest changes require a fresh workflow run.

## Next

Run CI and inspect the new run. Then exercise request Lookup and Resolve
against the same durable test registry, proving that Lookup is observational
while Resolve is the only capability allowed to reconcile CommitDecided.
