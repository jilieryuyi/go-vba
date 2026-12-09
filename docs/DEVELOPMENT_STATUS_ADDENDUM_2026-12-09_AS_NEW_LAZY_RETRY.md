# Development status addendum — retry after lazy As New initialization failure

Date: 2026-12-09

## Coverage added

- Added `TestClassAsNewLazyInitializationFailureCanBeRetried`.
- The first read of an `As New` class field materializes a child whose `Class_Initialize` deliberately fails.
- The regression checks that the failed child is not left in the class-instance registry, does not receive `Class_Terminate`, and does not poison the field's lazy initialization state.
- A second read retries construction and must return a live child. Releasing the parent must dispose that successful child and invoke its `Class_Terminate` exactly once.
- Commit: `d85c44c3`.

## Validation boundary

- The test file was read back from the main branch after commit.
- GitHub Actions run `48226148102` reports both Go 1.23 jobs as failed, but both job records expose `steps=null` and `logs_url=null`. There is no compiler or test output.
- No successful test execution is claimed. The run does not establish a source-level failure either.
