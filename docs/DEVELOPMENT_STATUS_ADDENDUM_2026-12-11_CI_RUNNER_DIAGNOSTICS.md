# GitHub Actions runner diagnostics

Date: 2026-12-11

## Latest observed run

Commit: `20b32c1498440203f5af5e86bc99dcbdcc51f362`
Workflow run: `48700507643` (#22686)

Both jobs completed with failure:
- Windows native Automation (Go 1.23), job `149698602486`
- Test (Go 1.23), job `149698602859`

The jobs API returned `steps: null` and no per-job log URL. Fetching both job logs returned Azure `BlobNotFound` (HTTP 404). The run therefore contains no retrievable evidence that checkout, setup-go, formatting, compilation, or tests began. This is an Actions diagnostics/runner execution blocker, not a diagnosed source-code failure and not a passing validation result.

## Required recovery

- Restore usable Actions runner/job log artifacts or dispatch on an available runner.
- Once logs exist, classify failure stage before changing source.
- Run focused Environment/ObjectReferenceOwner lifecycle tests.
- Run `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- Verify both Go 1.23 general and Windows native Automation jobs.

No local Go execution was available in this work session. No test, race, vet, formatting, or platform pass is claimed.
