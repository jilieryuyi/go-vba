# 2026-12-05 — Automation VT_BYREF reference cells and atomic writeback

## Implemented

- Added `AutomationReferenceCell`, an owned portable cell with stable identity and monotonically increasing version.
- Added explicit `VT_BYREF` descriptors to `AutomationValue`. The descriptor retains the cell; its payload is not copied into the descriptor.
- Added typed scalar, `VT_BYREF | VT_VARIANT`, and Variant SAFEARRAY ByRef descriptors.
- Added typed storage checks so a typed ByRef cell cannot silently change VARTYPE. Variant ByRef cells may change the contained Automation type.
- Added `AutomationReferenceTransaction` for a set of reference cells:
  - deduplicates aliases by pointer identity;
  - snapshots every participating cell once;
  - supports read-your-writes and private staging;
  - detects stale versions;
  - commits staged values atomically or publishes none;
  - supports rollback.
- Rejects two distinct cells claiming the same stable identity.

## Regression coverage

- Descriptor retains the same cell and reads updated values.
- Variant ByRef may change from VT_I4 to VT_BSTR.
- Array ByRef retains SAFEARRAY bounds and aliases the same cell.
- Multiple cells commit together; staged writes remain invisible before commit.
- Duplicate identity collision is rejected.
- A stale transaction cannot partially publish.
- Rollback discards staged values and typed cells reject VARTYPE changes.

## Validation status

Go 1.23.2 is installed in the execution container, but the container cannot resolve github.com, so a checkout could not be obtained for gofmt or test execution. GitHub Actions results must be inspected separately; no test success is claimed by this development log.

## Next

Connect this portable cell protocol to the public Host argument adapter and Automation Invoke descriptor. Specify how a Windows adapter borrows native COM pointers, pins the reference cell for the full Invoke call, applies writeback, and releases native resources on all exits.
