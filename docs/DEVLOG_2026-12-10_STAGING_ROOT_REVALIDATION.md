# Staging root identity revalidation around I/O

Date: 2026-12-10

## Change

- Revalidate the directory identity immediately after acquiring the staging writer lease. This closes the gap between the initial Save check and lease acquisition.
- Revalidate again after the temporary file has been synced and closed, immediately before atomic no-replace publication.
- Revalidate after reading a staged payload so a directory replacement during the read is not silently accepted.
- Added `TestFileTransactionStagingStoreRevalidatesRootBeforePublish`. The deterministic fault hook renames the opened root after the temp file is synced, creates a replacement directory at the original path, and verifies Save refuses publication into that replacement.

## Commits

- `8e5ff2d084adaab7c11d160795ff6bdf6ccd1b21` — revalidate staging root around durable I/O.
- `b264dab1a1b4eb45377301c1b9680e0a91c0edb1` — add root replacement regression test.

## Validation

The regression test is committed. CI execution is still required; no local Go test, race-detector, or passing CI result is claimed in this change note.

## Remaining boundary

Path-based filesystem operations still cannot provide the same race-free guarantees as operations anchored to an already-open directory handle on every supported platform. The additional checks detect important replacement windows but do not claim to eliminate every possible hostile concurrent rename. A future platform-specific directory-handle implementation should be evaluated before treating the staging store as safe against an actively malicious local filesystem actor.

- Follow-up: the writer-lease release defer is installed before the post-acquisition identity check, so a rejected root replacement still executes lease cleanup. Commit: `b5e7d58414e4ec50927af1162842a59e2d73a926`.

- Added a deterministic `after-load-read` fault boundary and `TestFileTransactionStagingStoreRevalidatesRootAfterLoadRead`. The test replaces the root after bytes have been read and verifies Load refuses to return bytes under a changed root identity. Commits: `3a3e931ff143fea05d8d2f1a9b8f3fcfb90ab73f`, `950f9af542cad445dd1b5bd380bb318078f7a338`.

## Stale writer marker cleanup identity guard

- `RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease` now captures the canonical root directory identity before inspecting the marker and revalidates that identity before marker removal.
- A path replacement detected between inspection and removal fails closed; cleanup will not intentionally remove a same-named marker from a replacement directory.
- Extracted the root identity check into `verifyHostArgumentTransactionStagingRootIdentity` and added `TestStagingWriterRootIdentityRejectsPathReplacement`.
- Commits: `f6a386679202422385ceb67c3a846aeedb818608`, `05e277dee1902cf70417d098751d8159fc2cb555`, `25403cccc71693f1426cc2043cf06c033433ead9`, `d9c843de6bf0495b1dbad712cebdd39104c55ad2`.

The check narrows pathname replacement windows but is not equivalent to unlinkat/openat-style operations anchored to a directory handle. It does not claim race-free protection against an actively malicious concurrent filesystem actor.

## Failed lease-acquisition rollback root fencing

- Lease acquisition now carries the original `os.FileInfo` into rollback cleanup.
- `abortHostArgumentTransactionStagingWriterMarker` checks that the path still resolves to the captured directory before reading the marker and again before removing it.
- If the root path was replaced, rollback preserves the replacement marker and joins the original acquisition failure with the root-identity diagnostic.
- Added `TestAbortStagingWriterMarkerRefusesReplacedRoot`; existing rollback tests now pass the captured root identity.
- Commits: `07a8d6d9c240084d1dbdc623120a6f3e61632f0c`, `65f4b20866a64dc9add242554efe36804ccc4a86`.

This remains pathname-based validation with a residual race between the final identity check and unlink. A directory-handle-relative implementation is still the stronger follow-up.

## Same-process lease reuse validates root identity

- The in-process lease fast path previously incremented the reference count and returned the cached lease without checking whether the canonical root path still named the directory captured by that lease.
- Reuse now verifies the cached lease's root identity and confirms the newly observed root identity matches before incrementing references.
- Added `TestStagingWriterLeaseReuseRejectsReplacedRoot`, which replaces the root while a lease is active and verifies a second acquire fails closed; after restoring the original directory, the original lease can still be released.
- Commits: `703a41e8465615187cd47a7da1b2437715bc5d33`, `7dc7e8719a0fc3c2ff0c3d59b9d33424af3a5382`.

This closes an in-process fast-path omission. It does not eliminate the pathname TOCTOU interval; directory-handle-relative operations remain the next hardening step.

## Lease generations are keyed by root identity, not pathname alone

- A pathname-only in-process registry could retain an old lease after root replacement. That zero-reference or active old-generation entry then prevented a lease from being acquired for the new directory at the same path.
- The registry now stores multiple lease generations per canonical pathname and matches entries using `os.SameFile` against the directory identity captured at acquisition.
- Release locates the exact lease object in its pathname's generation list. Failed cleanup retains only that generation for retry; successful cleanup removes only that entry.
- Verified stale cleanup now rejects only an active in-process lease whose captured directory identity matches the directory currently being cleaned.
- Added `TestStagingWriterLeaseGenerationsSurviveRootReplacement`: a replacement directory can acquire and release its own marker while the displaced generation remains safely retained; restoring the old directory allows its original lease cleanup to be retried.
- Commit(s): `9c0f706d37a376478449be7d20158e6e5e9d5731`, `beec4c16f28aa68b74a676ce8c41154635bf01a9`.

The registry change handles in-process generation bookkeeping only. It does not make pathname-based marker I/O atomic against concurrent external directory replacement; directory-handle-relative operations remain necessary for that stronger guarantee.

## Linux marker cleanup is anchored to an opened directory handle

- Marker removal for failed acquisition rollback, normal lease release, and verified stale cleanup now routes through a platform helper.
- Linux opens the staging root with `O_DIRECTORY|O_NOFOLLOW`, verifies the opened descriptor's identity against the captured root identity, then opens and reads the marker relative to that descriptor with `openat` and removes it with `unlinkat`. The opened directory descriptor is synced after removal.
- Non-Linux platforms currently use the previous pathname implementation with root identity checks. This keeps Go 1.23 and zero third-party dependencies, but does not provide equivalent handle-relative guarantees on Windows yet.
- Added tests for marker-content mismatch, successful handle-relative removal, and replacement-root rejection.
- Commits: `e1ccba18d496335c9dc665ca66a94943470ea37d`, `a165d136f1dd2a6cff768834da38ed559701c42a`, `c7b3c169975e03899f8550b1b21c0f3680296d7c`, `f196c78ce00f72b9a23a2c911c5e4509466868e5`, `a8d1afa2f703400532cbe5916d8ada90678d5049`.

The Linux helper anchors the directory being modified, but marker-name replacement between the relative read and `unlinkat` remains a separate race. This is not a claim of complete race-free marker ownership. Windows remains on the conservative identity-checked fallback pending native handle-relative implementation and validation.

- Linux-only regression coverage also verifies cleanup refuses a symlink at the marker name and leaves the symlink target untouched (`TestStagingWriterMarkerRemovalRejectsSymlinkMarker`). Commits: `46d22684a22daa4700a1b78f2eeb20b8b762632e`, `b742e5d655b6f80784cdda84ace3c04a134cd148`.

## Linux cleanup verifies the marker directory-entry identity before unlink

- After opening the marker with `openat(O_NOFOLLOW)`, cleanup now requires a regular file, reads its contents, and compares the current path entry with the opened file using `os.SameFile` immediately before `unlinkat`.
- The staging root pathname is revalidated again before unlinking. This detects root replacement and marker replacement that occurs during the read phase.
- Added `TestStagingWriterMarkerRemovalRejectsNonRegularMarker` to ensure a directory cannot stand in for a lease marker.
- Commits: `cc10b707cd61e24522fd6e3103399894cd4e93f7`, `e9de792f2a5224d3e5a8d1da05642d6926c62f88`.

The identity check and `unlinkat` are still separate operations. A hostile concurrent process can theoretically replace the directory entry in the remaining interval; this is narrower detection, not atomic compare-and-unlink.

## Linux lease-marker creation is now root-handle relative

- Lease acquisition no longer creates the marker through a pathname-only `os.OpenFile` call on Linux.
- The Linux helper opens the staging root with `O_DIRECTORY|O_NOFOLLOW`, verifies the opened directory against the previously inspected root identity, and uses `openat(O_CREAT|O_EXCL|O_NOFOLLOW)` to publish the marker relative to that directory handle.
- The non-Linux implementation retains the existing identity-checked pathname fallback.
- Added tests for successful root-relative creation and rejection when the root path has been replaced.
- Commits: `a6278351969aee11bd32dbc850e43427ad13be0c`, `7f742cdf8acc38aad32555219d3f096f2a7f8e52`, `32c6f4cd2658fa4af30dddf8dbd8b3b2c90ba5d7`, `f0f945bc54a947588ff19888bdb6acd636000401`.

This anchors creation to the directory inode opened by the helper. It does not yet convert marker writes, staging payload Save/Load, or all directory durability operations to handle-relative I/O.

## Staging payload reads use a verified root directory handle on Linux

- Added `readHostArgumentTransactionStagingFileAtRoot` with Linux and portable implementations.
- Linux opens the staging root using `O_DIRECTORY|O_NOFOLLOW`, verifies the opened directory identity, then opens the payload with `openat(O_NOFOLLOW)`. It rejects non-regular payload entries and reads from the opened file descriptor.
- `Save` now uses the helper when checking an existing immutable operation payload and when resolving a concurrent publication. `Load` uses it for payload retrieval.
- Added Linux tests proving symlink payloads and a replaced root directory are rejected.
- Commits: `6d32bf55e396a24315e75c1f9cbfff5707d0d339`, `ab955091082f977e6ba3afdd9d17f63566da76bd`, `bf6b206aa0a9cc0cf3a31bb307a9b11ee180fc16`, `7c577e9b18268dd4d52ea16c699be9b98190115d`.

The Save temporary-file creation, hard-link publication, and cleanup still use path-based APIs. This change secures reads against root-path substitution and symlink payloads on Linux, but is not yet a complete handle-relative staging-store implementation.
