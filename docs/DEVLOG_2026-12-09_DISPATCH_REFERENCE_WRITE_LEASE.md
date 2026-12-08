# Atomic DispatchReference write lease

Date: 2026-12-09

Added an optional, source-compatible write-scope capability:

- `DispatchReferenceWriteLeaseProvider.BeginDispatchReferenceWrite` atomically acquires permission to write or fails without granting access.
- `DispatchReferenceWriteLease.WriteDispatchReference` performs the write while the scope is held.
- `DispatchReferenceWriteLease.Close` releases the lease, including after a failed or panicking write callback.

`AutomationDispatchReferenceSet.WriteBack`, rollback compensation, and compensation retries now use this scoped path when a reference implements the capability. Existing adapters retain the previous lifecycle-validation plus `DispatchReference.Write` fallback.

The helper distinguishes acquisition failure from a possibly partial write. It does not create a compensation obligation when no lease was acquired; after the write callback is entered, failures remain eligible for compensation. Panics from acquisition, lease write, and lease close are converted to callback errors.

Added tests for the successful begin/write/close order and for scope expiry exactly at lease acquisition after the set-wide preflight. The latter confirms no host write and no false compensation obligation.

This API makes atomicity an adapter responsibility: implementations must hold an appropriate lock/lease until Close and must not return a lease whose destination can be invalidated concurrently. It does not make multi-argument WriteBack globally atomic.

Commits: implementation `dcd14016bd9f2c9b489c045f7446cf5b4653d3eb`; tests `1f7e6296cbb17a369e4990244a43e1b20d916154`, `e4d7b9f511361cfb5d0a70be4eac9fde8d31c6b3`, `bb85358fc40e8592abb5004188330fcac27c16d4`.

CI validation pending.
