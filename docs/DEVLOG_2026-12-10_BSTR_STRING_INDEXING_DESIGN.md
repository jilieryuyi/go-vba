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

## Implementation progress — 2026-12-10

The first implementation slice is now committed:

- `Variant` stores an owned UTF-16 code-unit payload for String values while retaining the existing Go string compatibility field.
- Added `StringFromUTF16`, `TextUTF16`, and `UTF16Len`.
- `Variant.Clone` deep-copies the UTF-16 payload.
- `Len` and `LenB` use the lossless UTF-16 payload.
- `Left`, `Right`, and `Mid` slice UTF-16 code units and return `StringFromUTF16`, including slices that contain an isolated surrogate.
- `VariantToAutomationBSTR` and `AutomationBSTRToVariant` preserve exact code units.
- `AscW` reads the original first UTF-16 code unit, and `ChrW` constructs the exact code unit without replacing isolated surrogates.
- `InStr` and `InStrRev` report UTF-16 code-unit positions and search the stored payload directly.
- `StrReverse`, `AscB`, and `ChrB` now operate on UTF-16 code units.
- `Replace` performs matching and replacement over UTF-16 units, preserving unmatched isolated surrogates.
- `Split` returns array elements backed by exact UTF-16 slices; `Join` concatenates exact code units and checks output-capacity overflow.
- `Trim`, `LTrim`, and `RTrim` trim their existing whitespace set without converting through Go strings.
- `Filter` searches UTF-16 payloads and clones matching values without losing isolated surrogates.
- `String(number, character)` now constructs repeated UTF-16 code units directly.
- `Variant.Equal` compares exact UTF-16 code units instead of the lossy Go string view.
- `LCase` and `UCase` map valid Unicode scalars while preserving unpaired surrogate code units.
- `StrComp` binary ordering and text folding operate on UTF-16 units; text folding uses Unicode simple-fold equivalence without merging distinct unpaired surrogates.
- Fixed-length String normalization now pads/truncates the UTF-16 payload directly, preserving isolated surrogates through assignment and ByRef/ByVal normalization.
- Runtime `Concat` now joins the UTF-16 payloads directly, preserving isolated surrogates and embedded NULs while guarding capacity overflow.
- Runtime relational string comparisons now use UTF-16 code-unit ordering; Text Compare uses Unicode simple-fold equivalence while retaining distinctions between unpaired surrogates.
- `Like` now parses and matches patterns directly against UTF-16 code units, including `*`, `?`, `#`, character classes, ranges, negation, and Text Compare folding. Isolated surrogates are no longer converted to U+FFFD during matching.
- String-to-date, string-to-Boolean, and string-to-numeric coercion now decode UTF-16 strictly before parsing. Malformed sequences containing unpaired surrogates fail with Type mismatch instead of silently parsing a replacement-character view; ordinary `CStr` remains a lossless clone of the original BSTR.
- Added regression tests for search positions, split/join, trim/filter, case conversion, StrComp, Variant equality, fixed-length strings, byte and wide-character intrinsics, replacement, and surrogate preservation.

The legacy `Text()` accessor remains source-compatible and returns a Go UTF-8 view. It cannot represent an isolated surrogate and therefore displays U+FFFD for that code unit; callers requiring exact fidelity must use `TextUTF16()`.

## Remaining work

- Audit remaining string conversions and public Go-string views for lossy round trips; validate exact VBA `Like` wildcard behavior against Microsoft-compatible fixtures, especially supplementary characters and locale-sensitive classes.
- Audit all direct Variant string construction and text access paths, especially assignment, ByRef/ByVal, arrays, and collections.
- Obtain actionable GitHub Actions diagnostics and run the full Go test suite, race detector, vet, and Windows Automation tests. Recent workflow runs report failure but expose no steps or downloadable logs through the current GitHub connection, so runtime verification remains outstanding.

- The platform-neutral Automation `VT_BSTR` payload now carries `AutomationBSTR` (owned UTF-16 code units) rather than eagerly flattening to a Go string. `AutomationValueToBSTR` remains backward-compatible with legacy string payloads, while new Variant/Automation round trips preserve embedded NULs and isolated surrogate units. Automation value cloning deep-copies BSTR storage.
- ByRef Automation reference cells now deep-copy `AutomationBSTR` payload storage on construction, reads, writes, transaction staging, and commit. This closes an aliasing hole where a caller could mutate UTF-16 units after handing a BSTR to a reference cell (or mutate a returned snapshot) and silently change the cell's stored value. SAFEARRAY BSTR tests now exercise isolated surrogates, embedded NULs, recursive conversion, and clone isolation.
- UTF-16 clone helpers now preserve the distinction between a nil unit slice and an allocated-but-empty slice, while still allocating independent storage. This keeps BSTR clone behavior consistent with the existing empty/nil shape contract.
