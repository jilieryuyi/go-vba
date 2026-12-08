# Development log — explicit identity for non-comparable Host transaction targets

Date: 2026-12-08

## Change

Added an AST-level transaction regression for a slice-backed Host object that implements the optional `HostObjectIdentity() string` contract.

The test executes both `ReDim` and `Erase` with the same Host member listed twice. It verifies that the non-comparable Go receiver still resolves to one logical VBA storage location, so the transaction rejects the duplicate target before invoking any Host setter.

The regression also verifies that the original array bounds and sentinel value remain unchanged and that owned Variants are closed during test teardown.

## Why this matters

The existing identity tests covered the identity helper and direct Host member cells. This closes the next gap: proving that the identity survives the full parser/interpreter/transaction path for a receiver whose Go dynamic value cannot be compared.

## Validation

The regression is committed, but it has not been compiled or executed in this environment. Do not treat commit creation or a queued/runner-allocation-failed Actions run as a passing test result. The required next evidence is an allocated Go 1.23 Linux runner, followed by Windows validation where applicable.

## Commit

- `0ecc26416b059e6f66271a9039441896aa3e0a37` — add explicit non-comparable Host identity transaction regression.
