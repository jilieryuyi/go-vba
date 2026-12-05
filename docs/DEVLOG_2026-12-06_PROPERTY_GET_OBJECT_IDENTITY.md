# 2026-12-06 — Property Get object identity

## Regression coverage

Added `TestPropertyGetObjectResultPreservesInstanceIdentity`.

The test creates a child class instance, stores it through a Property Set, then mutates a public field through the object returned by Property Get. It reads the same field through the original child variable and verifies that the mutation is visible there.

This distinguishes returning the existing object reference from returning a detached/reconstructed object with the same class type. The test also checks interpreter execution and call-stack counters after the nested property access.

## Validation

The test has been committed but not yet executed locally or in CI. A workflow dispatch alone is not a passing test result; inspect runner allocation and actual test steps before reporting validation.
