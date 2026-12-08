# Development status addendum — 2026-12-08

## VBA string-array Filter intrinsic

- Implemented `Filter(sourceArray, match[, include[, compare]])` in the interpreter standard library.
- Enforces one-dimensional String arrays and supports binary/text substring matching.
- Result arrays are zero-based independently of module `Option Base`; source order is preserved.
- Added tests for inclusion/exclusion, text comparison, empty match, no matches, empty source, result bounds, and invalid inputs.
- Commits:
  - Implementation: `f7559650f316b43859e3a57c0c353cbc19663276`
  - Regression tests: `09bf3da27f611650dba2dbfdbd79a0fad23c64ea`
  - Devlog: `187bbf3bcf09738811c45b780c11f2c360f34ece`
  - README index: see latest documentation commit.
- Verification: no local Go test execution is available here. The commits must not be described as test-passing until an actual CI runner completes the relevant jobs.
- Scope: interpreter/runtime only; no Office kernel duplication or Office-specific behavior.

## CI result

- Push workflow run `47999564025` (#15869) completed with both Go 1.23 and Windows Native Automation jobs marked failed.
- GitHub returned no job steps and no job log URLs for either job. The failure cause is therefore unknown; this is not evidence of a source-level test failure or a test pass.
- No local `gofmt`, `go test`, `go test -race`, or `go vet` execution is confirmed. Keep validation pending until an actionable runner result is available.


## Follow-up compatibility correction

- Added `Filter` to the semantic built-in catalog and to the catalog consistency test. This is required because interpreter registration and Option Explicit name resolution must agree.
- `Filter(..., compare:=-1)` now resolves the active module's `Option Compare` mode. Binary and text modes are supported; database mode remains explicitly unsupported until a host collation provider is wired in.
- Added regression coverage for `Option Compare Text` and explicit database-compare rejection.
- Relevant commits: `e28f94b`, `04ed291`, `64569b4`, `4150fdc`, `7ec2785`.


## Additional hardening

- `Filter` now terminates safely when the source array's upper subscript is the maximum signed 64-bit value; the loop no longer increments past that bound.
- Added a regression test using a one-element array whose lower and upper bound are both MaxInt64.
- Commits: `4b1670d` (overflow guard), `d7cf624` (regression test).
- Validation remains pending: the most recent GitHub Actions runs report both jobs failed before exposing any steps or logs, and no artifacts were published. A local clone/test attempt was blocked because this execution environment cannot resolve github.com. Do not infer a passing test result.
