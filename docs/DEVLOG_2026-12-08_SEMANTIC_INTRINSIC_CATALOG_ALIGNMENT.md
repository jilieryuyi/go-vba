# Development log — semantic intrinsic catalog alignment (2026-12-08)

## Problem

The interpreter registered several VBA intrinsics that were absent from the semantic built-in catalog. The runtime could dispatch these functions, but semantic name resolution (notably under `Option Explicit`) could still treat their names as undeclared identifiers.

## Change

Added the following already-registered interpreter intrinsic names to `internal/semantic/builtins.go`:

- `GetObject`
- `Randomize`
- `StrReverse`
- `Switch`
- `WeekdayName`

No new runtime behavior is claimed by this catalog change. It aligns compile-time name recognition with existing runtime registrations.

## Regression test

Added `TestRegisteredVBAIntrinsicsAreKnownToSemanticCatalog`, covering presence, surrounding whitespace, and case-insensitive lookup for all five names.

## Commit

- `8c31c855` — align semantic catalog.
- `d59becbf` — regression test.
