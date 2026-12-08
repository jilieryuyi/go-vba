# Development status — native ByRef scoped write-back

Date: 2026-12-09

- Windows DISPPARAMS ByRef caller-storage write-back now uses writeDispatchReferenceScoped.
- Existing references without DispatchReferenceWriteLeaseProvider remain compatible through the helper's legacy fallback.
- Added Windows/amd64 test for Begin -> Write -> Close ordering and actual caller-value publication.
- This does not provide a multi-argument atomic commit and does not change COM apartment rules.
- CI Run #17012 failed both Go 1.23 jobs before runner allocation (`runner_id=0`, empty runner name, zero steps); the test has not been executed by CI.
- Next: identify concrete Windows caller-storage reference implementations that can safely implement the lease contract, then add their concurrency/invalidation tests.
