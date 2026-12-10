# Development status addendum — receipt directory removal

Date: 2026-12-11

## Implemented

The file-backed mutation receipt journal now distinguishes an externally removed backing directory from an empty journal. Both Load and Save fail with the underlying filesystem error; the store does not silently recreate the directory.

Regression: TestFileMutationReceiptStoreReportsRemovedDirectory.

## Commits

- c96a493f6090ceab3a6a567cd9d0950ca16239e7
- bfae8e253303595c40051bb374ba6321111f4893

## Validation

Pending. Do not claim tests or platform builds passed until a functioning runner produces usable job steps and logs.

## Next

Add explicit platform-specific directory-sync capability tests and clarify operational state versus configured durability capability in adapter diagnostics.