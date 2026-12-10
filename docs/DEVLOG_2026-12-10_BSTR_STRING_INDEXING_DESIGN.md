# VBA String storage and UTF-16 indexing design — 2026-12-10

## Problem

The current portable runtime stores VBA strings as Go UTF-8 strings. This is convenient for Go callers, but it cannot represent every legal BSTR payload: a VBA operation may produce a single unpaired UTF-16 surrogate when a string is sliced between the two code units of a supplementary-plane character.

The current implementation has already moved `Len` to UTF-16 code-unit counting and has a separate `AutomationBSTR` type for COM boundaries. However, `Left`, `Right`, `Mid`, and the start/return positions of `InStr` and `InStrRev` still need a consistent indexing model. Converting a sliced UTF-16 sequence back to a Go string with `utf16.Decode` replaces unpaired surrogates, so that conversion is lossy.

## Decision

Do not implement UTF-16 slicing by converting to []rune and do not silently replace unpaired surrogates.

The language runtime needs an internal, immutable, length-aware string payload whose canonical representation is UTF-16 code units. The public Go-facing API may continue to accept and return Go strings for ordinary well-formed text, but it must expose an explicit lossless UTF-16 accessor for values that cannot be represented as valid UTF-8.

The implementation should be staged to avoid changing every public call site at once:

1. Introduce an internal VBA string value abstraction backed by owned UTF-16 units. Provide constructors from Go string and UTF-16 units, clone, code-unit length, equality, and explicit lossless accessors.
2. Keep existing `Variant.Text()` as a compatibility conversion. Add a lossless string accessor returning UTF-16 units and document that Text cannot preserve isolated surrogates.
3. Route `Len`, `LenB`, `Left`, `Right`, `Mid`, `InStr`, and `InStrRev` through shared UTF-16 helpers. VBA positions are one-based UTF-16 code-unit positions; byte offsets in Go strings must never be used as VBA positions.
4. Preserve embedded NUL code units throughout all string operations.
5. Audit `AscW`/`ChrW`, concatenation, comparison, Replace, Split/Join, Format, and Automation conversion for lossless round trips.
6. Add compatibility tests for BMP text, supplementary-plane text, slices that split surrogate pairs, embedded NUL, empty strings, and out-of-range positions.

## Required semantic cases

| Source | Operation | Required result |
|---|---|---|
| `A😀B` | `Len` | 4 UTF-16 code units |
| `A😀B` | `Mid(s, 2, 1)` | One high-surrogate code unit |
| `A😀B` | `Mid(s, 3, 1)` | One low-surrogate code unit |
| `A😀B` | `Mid(s, 2, 2)` | The original supplementary character |
| `A\0B` | `Len` | 3; embedded NUL is data |
| `A😀B` | `InStr(1, s, "B")` | 4 |

The two one-code-unit Mid results above cannot be represented losslessly by a Go string. Tests for those cases must assert the UTF-16 payload, not a replacement-character rendering.

## Compatibility and migration constraints

- Do not change the existing COM `AutomationBSTR` ownership boundary as part of this work.
- Do not claim Windows locale collation from Unicode simple-fold matching.
- Do not change the external Host Adapter contract until the runtime value migration is complete and covered by adapter conformance tests.
- Avoid a repository-wide breaking API change. Add lossless APIs first, migrate internal built-ins, then consider public API evolution.

## Acceptance criteria

- Every VBA string intrinsic that uses character positions operates on UTF-16 code units.
- Isolated surrogates survive Variant clone, assignment, ByVal snapshots, array storage, and COM BSTR round trips.
- Existing well-formed Go string callers retain source compatibility.
- Tests prove that UTF-16 code-unit slicing is lossless even when a slice splits a surrogate pair.
- Full Go 1.23 tests, race detector, vet, and Windows Automation tests pass before this work is marked complete.

## Current status

Design record only. No runtime representation or intrinsic behavior is changed by this document. The current implementation still has code-point indexing in `Left`, `Right`, `Mid`, and string-search start positions.
