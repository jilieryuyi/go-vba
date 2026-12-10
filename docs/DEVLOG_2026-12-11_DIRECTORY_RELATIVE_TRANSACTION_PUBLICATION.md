# Directory-relative publication for Host transaction stores

Date: 2026-12-11

## Implementation

Extended the pinned-directory layer from reads to Linux publication and directory synchronization for Receipt Journal, Commit Evidence, and Mutation Batch Manifest.

Linux production publication now:

1. Opens the canonical store root with O_DIRECTORY|O_NOFOLLOW and verifies the opened handle against the identity captured by the store.
2. Creates a random exclusive temporary entry with openat(O_CREAT|O_EXCL|O_NOFOLLOW) relative to that directory descriptor.
3. Writes and fsyncs the staged file, then closes it.
4. Publishes with linkat using the same directory descriptor for source and destination, preserving atomic no-replace semantics without resolving the root path again.
5. Removes the temporary entry with unlinkat relative to the same descriptor.
6. Syncs the directory through a verified directory handle after publication.

The store Save methods use this path when no test injection seam is configured. Existing publishLink and syncDirectory seams remain available for deterministic fault-injection tests. Child entry names are validated as single path components before relative access.

The non-Linux Go 1.23 fallback retains and validates a directory handle, but still uses pathname-based temporary creation, hard-link publication, cleanup, and directory sync. It is explicitly weaker and is not claimed to provide Linux-equivalent race resistance.

## Regression coverage

Added TestTransactionStorePublicationIsDirectoryRelativeAndNoReplace. It verifies successful publication, rejection of a second publication to the same immutable name, preservation of the original bytes, cleanup of temporary entries, and directory-handle sync.

Existing Linux tests cover symlink/FIFO reads, replaced-root rejection, and directory-handle enumeration.

## Commits

- 2f79d2b2b8607636cb30b1dbaec7b3d6227e9c8e — Linux openat/linkat/unlinkat publication and handle sync.
- 6054339156b0d2cfb683c2c5c633ac7395f23321 — ensure temporary cleanup is retried.
- 55f4e5f73969c5f9ac2ab33116fd2a11bbf1ab8e — non-Linux compatibility publication/sync fallback.
- f50a591c041a05a2f945948bb855e38a6f0f1dd2 — Receipt Journal uses directory-relative publication.
- 68ee8f5d24f3d9427249bcaa710d7e61b56be4f5 — Commit Evidence uses directory-relative publication.
- 012de00640f4d266c6094a718c93e90abb1b0b0e — Manifest uses directory-relative publication.
- 5f93268c4e8e50aca2baf92ce94d0ed261f9392b — Receipt Journal syncs through a verified directory handle.
- f524fce1a4942733e2624f6e6bb694a8a283abd2 — Commit Evidence syncs through a verified directory handle.
- 87b9b7baf194c99def10a0ae723576fb615cdc46 — Manifest syncs through a verified directory handle.
- bf245275e76bd238fa69c246f7b42ccbdc29eb53, 262172929c300a4ab76f03ad882c7ef848bf1b56, 40c1560f57c751a52e7c4e686fbc88183720114e — propagate publication errors from the new helper correctly.
- 60e5c20f284a46ddfb3973218778d1a18ccc8034, 9b6216ad2ef7931e56408ded2f8beccda32a71ab, 5a30323eecc493d7f5a9b89dfdd063bd6d322780 — validate entry names before directory-relative access.
- 008df28108e6b6a06767899d79c60b847482786d — Linux no-replace publication regression.

## Security boundaries

- Linux read, create, link, unlink, directory enumeration, and directory sync operations are now relative to a verified directory descriptor for these three stores.
- The implementation still relies on the configured parent directory hierarchy remaining trusted. O_NOFOLLOW protects the final root component; canonicalization removes pre-existing symlink components at construction.
- The non-Linux fallback is intentionally weaker under Go 1.23 because it uses pathname-based final file operations after validating the directory handle.
- Custom test seams continue to use their injected path-based callbacks by design.
- This does not yet establish equivalent Windows handle-relative semantics. A Windows-native implementation remains required before claiming cross-platform parity.

## Validation

GitHub Actions remains non-diagnostic: the latest observed runs report both Linux and Windows jobs with steps: null and no downloadable logs. No gofmt, compile, unit, race, vet, or platform pass is claimed.

## Next

1. Implement Windows-native directory-handle-relative publication and sync, or explicitly gate the stronger guarantee by platform capability.
2. Add Linux fault injection around write, file sync, linkat, unlinkat, and directory sync, including post-publication ambiguous outcomes.
3. Add crash/reopen tests proving immutable records remain readable and no temp entries are mistaken for committed records.
4. Obtain actionable CI runner logs and run formatting, focused tests, full tests, race tests, and vet.
