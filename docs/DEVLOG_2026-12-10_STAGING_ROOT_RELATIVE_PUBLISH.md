# Root-relative staging publication

Date: 2026-12-10

## Change

The staging store previously performed its no-replace publication with path-based `os.Link(tempName, payloadPath)` after checking the root directory identity. A directory replacement between that check and the link could redirect the final path operation.

Publication now uses a platform helper:

- Linux opens the staging directory with `O_DIRECTORY|O_NOFOLLOW`, verifies the opened descriptor against the identity captured when the store was opened, and performs `linkat` relative to that descriptor.
- Linux syncs the opened directory descriptor after publication, preserving the durable directory-entry boundary.
- Non-Linux platforms retain a portable identity-check + no-replace link fallback.
- Temporary-file cleanup is routed through a root-aware helper. Linux cleanup uses `unlinkat` against a verified directory descriptor rather than deleting through a potentially replaced pathname.

## Regression coverage

Added Linux tests for:
- Rejecting publication when the root pathname has been replaced by another directory.
- Preserving no-replace behavior when the destination already exists.

Existing tests continue to cover replacement before publication, payload symlink rejection, FIFO rejection, and idempotent/conflicting Save behavior.

## Commits

- `e179ae1` — route publication and temp cleanup through root-aware helpers.
- `0f97981` — add Linux descriptor-relative publication and portable fallback.
- `2a7d690` — remove the obsolete runtime-specific directory sync branch.
- `c6a1936` — clean up the staging store imports.
- `e009a9f` — add publication root-identity and no-replace tests.

## Validation status

The latest GitHub Actions run `48579022928` reports both Go 1.23 jobs as failed. The GitHub job response exposes no step summaries or log URL, and the artifact listing is empty. Therefore the precise failing command is unknown and test success is not claimed.

## Follow-up

Restore actionable CI diagnostics, then validate Linux and Windows builds. Continue hardening the staging temp-file creation path so that creation, publication, cleanup, and directory durability all share the same directory-handle identity boundary.
