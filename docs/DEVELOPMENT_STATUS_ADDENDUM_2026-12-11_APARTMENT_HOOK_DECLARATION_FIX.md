# Apartment teardown hook declaration correction — 2026-12-11

## Finding

A source review after adding the STA/MTA COM-uninitialization test seams found that both injected hook declarations had been written with a trailing comma after a function literal in a grouped `var` declaration. Go declarations separate value specs by line, not commas; these commas made both Windows/amd64 source files syntactically invalid.

## Fix

- Removed the trailing comma after `nativeSTABeforeTaskRunCall = func() {}`.
- Removed the trailing comma after `nativeMTABeforeTaskRunCall = func() {}`.
- Kept the corresponding `nativeSTAUninitializeCOMCall` and `nativeMTAUninitializeCOMCall` declarations in the same var groups.
- Commits: STA `2045233775bcb0de0354d85339c0b257e00dc467`; MTA `2c9061d8f569a614690fc60d20ee4e09a47f8e84`.

## Validation

Actions run #23201 (`48746161444`) failed both Go 1.23 jobs before any step executed: runner_id=0, empty runner_name, and steps=[]. This run therefore does not verify the syntax correction. No gofmt, compile, test, race, vet, or Windows native pass is claimed.

## Required next validation

1. Run `gofmt -w` on both Windows apartment files and their tests.
2. Run `GOOS=windows GOARCH=amd64 go test ./internal/runtime -run 'NativeAutomation(STA|MTA)' -count=1` on a Windows host (native COM tests cannot be validated by cross-compilation alone).
3. Run Linux `go test ./...`, `go test -race ./...`, and `go vet ./...`.
4. Cross-compile Windows amd64 and arm64 as supported by the repository's build tags.
5. Confirm GitHub Actions runner assignment and inspect real logs before recording any pass.

## Test-hook concurrency

The STA and MTA regression tests mutate package-level injected function variables. Neither corresponding test file uses `t.Parallel()`; keep that constraint explicit until hooks are converted to per-instance dependencies.
