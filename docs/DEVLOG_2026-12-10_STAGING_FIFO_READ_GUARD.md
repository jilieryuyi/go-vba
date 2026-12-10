# Reject FIFO staging payloads without blocking recovery

Date: 2026-12-10

## Change

The Linux root-relative staging payload reader now opens the final path with `O_NONBLOCK` in addition to `O_NOFOLLOW`.

The reader validates the opened descriptor with `FileInfo.Mode().IsRegular()` before reading bytes. Without nonblocking open semantics, a FIFO planted at the deterministic staging filename could block the recovery path inside `openat` before the existing regular-file check had a chance to reject it.

Added `TestStagingPayloadReadRejectsFIFOWithoutBlocking`, which creates a FIFO at the payload name and asserts the reader rejects it as a non-regular file.

## Commits

- `b063eb9` — prevent FIFO blocking during staging recovery reads.
- `539798c` — add Linux FIFO regression coverage.

## Validation

GitHub Actions run `48578590237` failed for both Go 1.23 jobs, but GitHub returned `logs_url: null` and `steps: null`. This provides no compiler or test output. The change is committed, but test execution is **not verified**; no passing test claim is made.

## Follow-up

Continue auditing filesystem object types and recovery behavior across Linux and non-Linux implementations. In particular, preserve root identity checks, no-follow semantics where supported, and deterministic rejection of non-regular staging entries.
