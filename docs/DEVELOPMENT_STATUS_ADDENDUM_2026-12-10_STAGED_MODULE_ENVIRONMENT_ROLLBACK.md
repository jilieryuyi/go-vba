# Development status addendum — staged module Environment rollback

Date: 2026-12-10

## Finding

`EvaluationContext.RegisterModule` creates a child Environment before it evaluates module-level variable and constant declarations. Registration is transactional with respect to module/procedure registries, but the staged Environment was not closed on declaration validation failure. The failed scope therefore remained in the project root's child registry and could keep project teardown pending even though the module was never published.

A related admission issue was that the legacy non-error-returning `NewChildEnvironment` constructor could return an already-expired sentinel when the parent was closing. Module registration should use the checked constructor so this failure is returned at the point of admission rather than discovered during declaration.

## Change

- `RegisterModule` now creates its staging Environment with `NewChildEnvironmentChecked`.
- The staged scope is closed through the context's tracked Environment cleanup path unless module publication completes.
- If cleanup itself fails, the scope is retained in the context's pending Environment cleanup queue so the parent is not released ahead of the failed child cleanup.
- Successful publication flips the commit flag; the published module Environment remains owned by the module registry as before.

## Regression

Added `TestRegisterModuleFailureClosesStagedEnvironment`:
- Unknown variable type forces a failure after the staging Environment has been created.
- The module is not published.
- The project root has no remaining live child Environment from the rejected registration.
- A corrected module with the same name can be registered afterward and the context can close.

## Validation status

The change and regression are committed to `main`. No Go test, race, vet, formatting, or Windows Automation pass is claimed. The previous Actions run failed before runner assignment (`runner_id=0`, zero steps); the new commits must be validated by a run that actually starts jobs.

## Next

Continue auditing staging and rollback paths that create managed Environments before publishing their corresponding module/class/static registry entries. For each path, test both ordinary validation failure and cleanup failure, ensuring a failed cleanup remains represented in a retryable context-owned queue.
