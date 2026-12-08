# Development status — qualified Property Set alias dependencies

Date: 2026-12-09

## Changes

Qualified cross-Type-Library aliases now receive registration-time dependency validation.

For each `KindAlias` with `BaseTypeLibrary`:

- The target library must be declared in the source library's `References` list.
- The target declaration must exist in the current registration transaction or in the already registered Type Library identity index.
- The target name is resolved only within the exact referenced library identity.
- Missing, ambiguous, stale-identity, and undeclared-library targets fail registration before registry mutation.

This complements runtime alias traversal, which reads both the complete Type Library reference index and the runtime object-definition index. The latter alone does not contain all aliases.

## Regression coverage

- A qualified alias to an interface in a declared library succeeds when both libraries are registered in one transaction.
- A qualified alias to an otherwise-present target fails when the source library does not declare that library reference.
- A declared but unavailable target library/type fails registration.
- Existing runtime tests cover local aliases, cross-library identity resolution, cycles, and unresolved provider-specific aliases.

## Commits

- `551f84e48e75116c577ae5dccca34117443a728a` — validate qualified alias targets during registration.
- `20c6915b0899b774c26210371cd24e1525fdbcdd` — add registration dependency tests.

## Validation

No local Go toolchain execution was available. GitHub Actions results in the preceding work unit completed with failure before creating any job steps (empty `steps`, empty runner name), so they provide no compile or test evidence. This change is committed but not test-verified.
