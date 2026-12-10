# StageArray ownership handoff — 2026-12-10

The public Host transaction StageArray callback now has focused regression coverage in `host_argument_stage_array_ownership_test.go`.

The tests cover:
1. Array element and metadata ElementDefault each acquire an independent callback-scoped native lease.
2. Callback success closes both callback leases and leaves source ownership intact.
3. Callback error with two injected Release failures retains both cleanup obligations; adapter Close retries cleanup before calling the underlying Host transaction Close.
4. Callback panic is converted to a callback error and does not skip lease release.

No production implementation change was needed: the current StageArray adapter already clones the array and metadata default independently and queues failed cleanup. The next meaningful implementation slice is nested UDT/object-array ownership through StageArray, followed by focused/full/race/vet and Windows validation.

Validation remains pending because no local Go run was available and recent GitHub Actions jobs failed before runner assignment with no steps/logs. Never describe those workflow failures as test failures or as a pass.
