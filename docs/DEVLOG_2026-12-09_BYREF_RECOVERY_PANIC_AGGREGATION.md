# ByRef recovery panic aggregation regression

Date: 2026-12-09

Added a mixed-outcome recovery test: an earlier compensation callback returns an ordinary write error, the next callback panics, and a later callback must remain unattempted.

The regression asserts that the retry's returned error preserves both the earlier error (via errors.Is) and the panic detail (via errors.As); task states retain their distinct outcomes (write failure, panic failure, untouched pending); and a later retry completes all three restores without losing work or replaying successful work.

Verification remains dependent on GitHub Actions obtaining a runner. Required local/CI checks: gofmt, go test ./internal/interpreter, go test -race ./internal/interpreter, go test ./..., and go vet ./....
