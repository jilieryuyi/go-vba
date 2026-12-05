# Qualified Optional default failure restores caller scope

## Regression

Added `TestQualifiedModuleOptionalDefaultFailureRestoresCallerScope` in `internal/interpreter/module_optional_default_error_scope_test.go`.

The caller invokes a qualified public procedure in another standard module. The omitted Optional argument's declaration default calls a helper in the owning module, passing that module's private global variable. The helper raises error 718.

The caller procedure has `On Error Resume Next` and immediately reads its own private `seed` variable after the failed call. The test verifies the caller sees its own value (7), the owner still sees its own value (40), Err metadata is preserved, and module/procedure execution state is restored.

## Why this boundary matters

Successful qualified Optional-default evaluation already has coverage for declaring-module scope. This adds the failure path: temporary switching to the declaration owner's Variables, Options, and currentModule must unwind even when evaluation returns an error, before caller error handling continues.

## Verification

Test commit: `4d44586e`. The committed source was fetched back from GitHub and inspected. It has not been executed; no local Go test, gofmt, or vet result is available.
