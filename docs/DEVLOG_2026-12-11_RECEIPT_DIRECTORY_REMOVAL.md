# Receipt journal directory removal after open

Date: 2026-12-11

## Problem

A receipt store can be opened successfully and its backing directory can subsequently be removed by an external actor. The journal version scanner previously relied on filepath.Glob. For a removed directory, globbing can return an empty match set, which made Load report ErrHostArgumentTransactionMutationReceiptNotFound. That result incorrectly conflated a missing operation receipt with a missing storage directory.

## Change

FileHostArgumentTransactionMutationReceiptStore.versions now checks the configured root with os.Stat before enumerating journal versions. It rejects a missing directory with a wrapped filesystem error and rejects a path that is no longer a directory.

This keeps Load and Save consistent: both surface the backing-store failure instead of treating the journal as empty. It does not recreate a directory after open, because silently recreating it could make an existing transaction appear absent and permit unsafe replay.

## Regression

Added TestFileMutationReceiptStoreReportsRemovedDirectory. It opens a store, removes the root externally, and verifies both Load and Save preserve errors.Is(err, os.ErrNotExist).

## Commits

- Implementation: c96a493f6090ceab3a6a567cd9d0950ca16239e7
- Test: bfae8e253303595c40051bb374ba6321111f4893

## Validation

Not run. No gofmt, compile, unit, race, vet, or cross-platform pass is claimed.

## Next

Add explicit Unix and Windows directory-sync capability assertions. Keep implementation capability separate from store operational state; any future configured/open/closed diagnostics must state whether they are cached lifecycle facts or require filesystem I/O.