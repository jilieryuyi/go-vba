# COM reference registration into a closed scope

Date: 2026-12-07

## Behavior change

All three native COM reference wrappers now distinguish direct Close from cleanup invoked by a resource scope.

A direct Close still rejects an in-progress Register operation. Once Register has submitted the cleanup callback to AutomationResourceScope, however, the scope callback is allowed to complete even if Own invokes it synchronously or a concurrent scope close runs before Register returns.

This removes an unnecessary failed cleanup/retry cycle when a reference is registered with an already-closed scope. The scope remains authoritative: Register still returns the closed-scope error, but the owned COM reference is released immediately and exactly once.

## Regression coverage

Added a Windows/amd64 table-driven test for IUnknown, IDispatch, and generic interface references. It closes the scope first, registers each reference, and verifies the closed-scope error, immediate pointer clearing, exactly one Release, and idempotent subsequent scope closure.

## Validation

The change is committed with Windows/amd64 regression coverage. Runtime execution depends on GitHub Actions runner availability.
