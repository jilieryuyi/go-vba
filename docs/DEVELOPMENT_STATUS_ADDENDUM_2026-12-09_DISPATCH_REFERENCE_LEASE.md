# Development status addendum — DispatchReference write-lease adapter contract

Date: 2026-12-09

## Delivered

- Documented the optional `DispatchReferenceWriteLeaseProvider` adapter contract in `docs/DISPATCH_REFERENCE_WRITE_LEASE_ADAPTER_CONTRACT.md`.
- Recorded the native Windows boundary distinction: the IDispatch wrapper owns a COM pointer; the DISPPARAMS write-back callback targets caller storage.
- Clarified that the existing Windows lease test uses a test fixture and is not evidence that a production caller-storage reference can safely provide a lease.
- Preserved legacy adapter compatibility. No production adapter was given the optional capability without evidence of same-target atomic acquisition/write/Close and COM apartment correctness.

## Verification

- Documentation-only change; no Go source or test files changed in this batch.
- GitHub Actions returned no push workflow run for the handoff commit.
- This batch does not claim formatting, compilation, unit-test, race, vet, or Windows runtime validation.

## Next

Inventory concrete `DispatchReference` implementations and trace each reference's identity, storage lifetime, rebinding, synchronization, and COM apartment ownership. Add the lease provider only where its contract can be implemented truthfully; otherwise document why the legacy path is required.
