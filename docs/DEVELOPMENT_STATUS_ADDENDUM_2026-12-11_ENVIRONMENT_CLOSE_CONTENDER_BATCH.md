# Environment concurrent Close contender batch

Date: 2026-12-11

## Regression added

Added `TestEnvironmentCloseRejectsConcurrentContenderBatch` in
`internal/interpreter/environment_close_concurrent_contenders_test.go`.

The test blocks the first Environment teardown inside an owned object's Host
Release callback, then starts 32 independent concurrent Close callers. Every
contender must promptly receive `ErrEnvironmentClosing` while the original
Close retains teardown ownership.

Assertions cover:
- all 32 concurrent callers are rejected before the Host callback is released;
- the owning Close completes after callback release;
- the Host Release callback executes exactly once;
- the Environment reaches the completed state and remains idempotent under a later Close;
- bounded waits fail the test instead of hanging indefinitely if teardown admission or callback progress regresses.

## Commits

- `26fa05ac43befbbae71f82ebde0d6724aa2631f0` — initial 32-contender regression.
- `929e0387953344f8e4b358b98d57a81bd5edae6b` — simplify timeout diagnostics.

## Validation

Not executed locally in this workflow. The latest repository records describe GitHub Actions jobs failing before runner assignment, with no usable step logs. This regression must not be treated as passing until a Go runner executes it. Required follow-up: focused Environment lifecycle tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and `gofmt` verification on supported platforms.

## Next

Extend the same contender-batch coverage to retryable teardown: make the first Host Release fail, verify concurrent Close callers cannot steal or duplicate the detached retry batch, then verify a later owner retry completes exactly once.
