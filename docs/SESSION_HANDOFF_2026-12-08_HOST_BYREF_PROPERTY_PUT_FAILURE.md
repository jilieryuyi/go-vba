## Latest continuation — Host ByRef property writeback failure

- Added `internal/interpreter/host_byref_property_put_failure_test.go`.
- Exercises a parsed VBA procedure passing an external Host Property Get l-value ByRef into a Host method. The method attempts to write through the live reference; the Property Put fails with HostError 4631.
- The caller's `On Error GoTo` handler must receive Err.Number/Description/Source; the test also asserts one Get, one Put, and no mutation of the backing host property after the rejected Put.
- Initial regression commit: `c07a60529130ad2f2a508aaf8ec40b75cbe9a35d`.
- Follow-up commit: `5b1b7de267b0207aad63812d38c77283ce85324b`; the test now also verifies that the next independent invocation succeeds after the failed Property Put.
- This test was committed through the GitHub API and has not been compiled or executed. No passing result is claimed.
- Next: run this test on an allocated Go 1.23 runner; then inspect whether a failing Host Property Put leaves the reference usable for a later call, and verify error/alias semantics against a real Automation host.
- CI run #16168 (`48026164627`) completed as failure, but both Linux and Windows jobs exposed zero steps and no logs. No compile or test outcome can be inferred.
- Follow-up commit `5b1b7de267b0207aad63812d38c77283ce85324b` adds a second independent invocation after the injected first-call Property Put failure; the second call must succeed and publish 99. Actions run #16174 (`48026316072`) also failed before any job steps/logs were exposed on both Linux and Windows. The regression remains unverified.
- Additional regression: `internal/interpreter/host_argument_lease_context_close_retry_test.go` (commit `d61debe89bdf5886413398b4499b97173d76ee89`) verifies a transient lease-release failure is retained and retried by `EvaluationContext.Close` after committed Host ByRef writes. Not executed yet.
- Additional focused test: `internal/interpreter/host_argument_lease_batch_retry_test.go` (commit `f3949efdd960c506e31019147818c9a7836bc54d`) verifies three distinct leases release LIFO, two transient failures are retained, retry touches only failed callbacks, and the completed release closure is idempotent. Not executed yet.
- Additional test `internal/interpreter/host_argument_lease_acquire_error_retry_test.go` (latest test commit `5529da84805a5423fc6534341ed63f3691202d63`) covers a later acquisition returning an error after an earlier lease was acquired, the first cleanup attempt failing transiently, and `Context.Close` successfully retrying the exact retained obligation. It asserts the VBA procedure body and write-back never start after incomplete acquisition. Not executed yet.
