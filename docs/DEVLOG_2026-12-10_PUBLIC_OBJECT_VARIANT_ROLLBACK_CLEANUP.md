# Public object-bearing Variant Rollback failure and Close retry

Date: 2026-12-10

## Coverage

Extended the external public Session transaction fixture to inject a Rollback error and a sequence of Close outcomes.

Added `TestExternalSessionObjectVariantRollbackFailureRetainsCloseRetry`:

1. VBA mutates a scalar field in a UDT containing a nested Host object.
2. Host Stage returns an injected error.
3. Host Rollback returns an error, leaving private staged state owned by the adapter.
4. The first Host Close also fails.
5. The invocation error must preserve Stage, Rollback, and Close causes.
6. The staged scalar and nested object identity remain inspectable after failed Rollback.
7. Session.Close retries only the pending Close; it must not retry Rollback or Commit.
8. The second Close succeeds.

## Expected lifecycle

`Begin -> Read -> Stage(error) -> Rollback(error) -> Close(error) -> Session.Close -> Close(success)`

Commit count must remain zero, Rollback count exactly one, and Close count two.

## Validation

Committed as `7c70b9e`. Tests were not executed locally; CI status is pending. Do not claim a passing test.

## Next

Test repeated Session.Close after a transient cleanup failure and inspect the ownership/release contract for private staged object graphs that survive a failed Rollback.


- CI update: Actions run `48546819136` completed with both Go 1.23 jobs failing. GitHub again returned `steps: null` and `logs_url: null`; the failure reason remains unavailable. The new test is not verified as passing.
