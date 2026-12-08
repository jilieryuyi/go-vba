# Erase staging ownership correction

## Problem

The interpreter implements multi-target `Erase` as a preflight-and-commit operation. During preflight it creates a cleared array result and assigns it into a temporary staging variable. Unlike the corresponding `ReDim` path, the `Erase` path did not explicitly close those temporary owners before retaining a borrowed snapshot for the commit phase.

For arrays whose element defaults or nested UDT values carry owned object references, leaving temporary staging owners unclosed can make reference lifetime depend on garbage collection rather than the runtime's explicit ownership contract.

## Change

- On staging assignment failure, close both the newly created cleared value and the temporary staging value.
- After successful staging, retain only a borrowed snapshot for commit.
- Explicitly close the temporary cleared result and staging owner before moving to the next target.
- Preserve the existing transactional preflight/commit and rollback behavior.

## Regression coverage

The existing fixed-object-array Erase and dynamic-object-array Erase ownership tests exercise allocation preservation, element reset, and balanced AddRef/Release counts. These remain the relevant regression suite for this ownership path.

## Validation

GitHub Actions must confirm the change. Previous runs have reported failed jobs without exposing step logs through the available integration, so no passing test result is claimed.
