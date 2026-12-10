# Root-bound staging temporary-file creation

Date: 2026-12-10

## Change

Staging payload creation previously used `os.CreateTemp(root, ...)`, which resolved the directory by pathname. Publication and cleanup were already being moved to root-identity-aware helpers, but creation remained a path-based gap.

The Save path now calls `createHostArgumentTransactionStagingTempAtRoot`:

- Linux opens the staging directory with `O_DIRECTORY|O_NOFOLLOW`, verifies the opened directory identity, and creates the temporary file with `openat(O_CREAT|O_EXCL|O_NOFOLLOW)`.
- Temporary names use 128 bits from the system cryptographic random source and are retried on collisions.
- The created file is private (0600) from the moment it appears in the directory.
- Non-Linux platforms use `os.CreateTemp` with identity checks before and after creation; if the post-create check fails, the helper closes and attempts safe cleanup.
- The existing root-relative cleanup helper is retained.

The non-Linux marker helper also now imports the `errors` package required by its `errors.Is` / `errors.Join` calls.

## Regression tests

Linux tests verify that creation rejects a replaced root without creating files in the replacement directory, and that successful creation returns a regular file with 0600 permissions.

## Validation

The source and tests have been committed. CI execution is required to validate Linux tests and the non-Linux/Windows compilation path; no test pass is claimed until a runner completes and reports its steps.
