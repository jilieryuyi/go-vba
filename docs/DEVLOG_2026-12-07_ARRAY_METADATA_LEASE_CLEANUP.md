# 2026-12-07 — Array metadata panic and Lease lifecycle regression

## Finding

Host ByRef leases are acquired before array declaration metadata is sampled. The public adapter now converts `ArrayMetadata` panics into `HostArgumentCapabilityPanicError`, but the important lifecycle invariant is that this returned error must still pass through the invocation defer that releases every acquired lease.

## Regression coverage

Added `TestExternalSessionReleasesArrayLeaseWhenMetadataCallbackPanics` using a public Host array reference that also provides identity and Lease capabilities. The test verifies:

- callback order is acquire → metadata → release;
- the original panic error is discoverable with `errors.Is`;
- the typed capability panic is discoverable with `errors.As`;
- no Host array value read or write occurs after metadata preflight fails;
- the lease count returns to zero.

## Documentation

Updated the Host Adapter contract and conformance matrix to make the ordering and cleanup guarantee explicit.

## Validation

The test and implementation are committed. No local Go toolchain execution is available here. GitHub Actions runs inspected in this session have jobs with no runner steps, so no successful compile/test result can be claimed.
