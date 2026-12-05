# 2026-12-05 — Host Commit outcome classification

## Public contract

- Added exported `govba.ErrHostArgumentCommitOutcomeUnknown` for adapters that cannot determine whether Commit published (for example, a transport interruption after dispatch).
- A Commit error that does not wrap this sentinel is definitive: the adapter contract requires that no staged location was published.
- GoVBA treats every Commit attempt as terminal. It never retries Commit or automatically invokes Rollback after a Commit attempt.
- A panic from the Commit callback is classified as an unknown outcome and wraps the exported sentinel, preserving an error-valued panic cause where available.

## Regression coverage

- The definitive Commit failure test verifies the original adapter error remains discoverable and is not classified as unknown.
- The Commit panic test verifies `errors.Is(err, govba.ErrHostArgumentCommitOutcomeUnknown)`, and retains the existing checks that a post-publication panic does not trigger Rollback or a retry.

## Commits

- `4471969` runtime sentinel
- `1f4e98c` public API sentinel
- `32b25b8` panic classification
- `77fc36d` conformance tests
- `e4ef76c` public transaction contract

CI pending; no local Go test execution is claimed.