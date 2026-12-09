# Development status addendum — late-stage module registration rollback

Date: 2026-12-10

## Additional audit

The staged module Environment is created before procedure declarations are checked for duplicate names. The earlier rollback regression exercised a declaration-type failure; it did not prove cleanup when registration reaches the later procedure-index staging phase.

## Change

Added `TestRegisterModuleLateProcedureValidationFailureClosesStagedEnvironment` to exercise a later failure after module variables have been declared in the staged Environment.

The regression asserts:
- duplicate procedure names reject registration;
- the module is not published;
- staged module variables do not appear in the project root;
- the project root has no live child Environment left by the failed attempt;
- Context.Close remains successful.

This complements `TestRegisterModuleFailureClosesStagedEnvironment`, which exercises an earlier variable-type validation failure.

## Validation status

The test and its assertion correction are committed. GitHub Actions has repeatedly failed before runner allocation (`runner_id=0`, zero steps); no test, race, vet, formatting, or Windows Automation pass is claimed. A successful CI run or local test execution is still required.

## Next audit target

Review other multi-phase registration paths for the same boundary: resource creation, staged declaration construction, late validation, registry publication, and rollback. Class-module registration currently builds an in-memory definition and publishes it only after validation; its batch rollback should continue to be tested for failures after one or more earlier classes have been published.

## Class-module batch rollback regression

Added `TestRegisterClassModulesRollsBackEarlierClassesAfterLateValidationFailure`.

The test arranges an Implements dependency so the contract class is registered first, then makes the implementation fail interface validation. It verifies both the name registry and identity-qualified registry are empty afterward, then retries registration of the contract to detect stale registry entries.

This specifically covers the batch rollback path after a successful earlier registration; dependency-cycle and missing-dependency tests only cover failures before the mutation phase.
