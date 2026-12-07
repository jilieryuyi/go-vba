# 2026-12-08 — Mixed ByRef cleanup retry and contention

## Regression coverage

- Added a mixed owned/ordinary transaction test that injects failure while releasing the superseded owned value after publication.
- The test verifies the typed committed-cleanup error, both published values and versions, successful cleanup retry, and no second publication after retry.
- Added concurrent coordinator contention coverage using 12 workers and 16 iterations each. Version conflicts are expected; setup/staging errors fail the test. An eight-second bound detects lock-order deadlocks.

## Locking notes

The coordinator's lock order remains: ordinary transaction mutex, owned transaction mutex, ordinary commit mutex, owned commit mutex, sorted ordinary cell locks, sorted owned cell locks. Existing transaction entry points acquire only their own family commit mutex and cell locks; no existing path intentionally acquires both family commit mutexes in reverse order. This audit is preliminary and the contention test still requires execution under the race detector.

## Commits

- 53501c9d835d409117fabaae24eb7844c378cd52
- ffba591db9768e36d8a635baf73a4dbccc09fe0e
- 19a522db8cc579128686e00e1b24444b890d14e1

## Validation

Not executed. gofmt, focused tests, race detector, Windows native tests, and Linux full/vet suites remain pending a functioning GitHub runner.
