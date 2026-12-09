# Development log — class registration batch rollback

Date: 2026-12-10

## Change

Added `TestRegisterClassModulesRollsBackPublishedDependencyAfterLaterFailure`.

The test submits an implementation before its interface, forcing dependency ordering to publish the interface first. The implementation then fails interface-contract validation because its required private implementation member is absent. The regression asserts that rollback removes the already-published interface from both the name registry and identity-qualified registry, and that the same interface can be registered successfully afterward.

This protects the transactional guarantee of `RegisterClassModules`: a failed dependency-aware batch must not leave a partially visible class definition in either lookup index.

## Validation

- Test committed as `5ebd5facd85352515f8eccc9606c08d69ef966a8`.
- No local Go test or formatting result is claimed.
- The latest Go 1.23 Actions run `48422316329` failed with both jobs exposing no step metadata or usable logs. A failed-job rerun was accepted; its result is pending.
- Run the focused regression, full suite, race detector, vet, and Windows Automation when a runner provides actionable output.
