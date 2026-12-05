# Host transaction staging is single-write per location

## Change

The interpreter transaction scope now tracks staged Host location identities. Both scalar `Stage` and array `StageArray` reserve the location before invoking adapter code and reject a second staging attempt through another argument alias.

The reservation occurs before the adapter callback so a callback panic cannot make the same transaction location eligible for a second Stage call. The invocation still has one canonical stage per aliased ByRef location; this guard makes that invariant explicit at the transaction boundary rather than relying only on the caller's current stage de-duplication behavior.

## Regression coverage

Added a focused scope test with two argument indexes mapped to one Host location. The first Stage succeeds; the second alias is rejected without reaching the adapter. An unmapped argument is also rejected.

## Validation status

GitHub Actions run 8782 was queued when this log was written. No local test execution is available in this environment.
