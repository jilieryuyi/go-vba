# Development log — interpreter/semantic intrinsic catalog parity (2026-12-08)

## Problem

The previous alignment change added several missing names, but it did not prevent future drift between the interpreter's registered built-ins and the semantic built-in catalog. A subsequent audit found another existing mismatch: `CreateObject` was registered by the interpreter but absent from the semantic catalog.

## Changes

- Added `CreateObject` to `internal/semantic/builtins.go`.
- Added `TestRegisteredInterpreterBuiltinsAreInSemanticCatalog` in the interpreter package. It constructs a normal evaluation context, enumerates every registered interpreter intrinsic, and asserts that `semantic.IsVBABuiltin` recognizes each name.

This test establishes a one-way invariant: every runtime-registered built-in must be known to semantic analysis. The semantic catalog may intentionally contain additional names that are reserved or planned but not yet implemented; this test does not claim they execute.

## Commits

- `9222c60f` — recognize `CreateObject`.
- `aed4c9dc` — enforce runtime-to-semantic catalog coverage.
