# 2026-12-05 — Reject ambiguous Automation DISPPARAMS bindings

## Implementation

`BuildAutomationDispatchParameters` now rejects ambiguous argument layouts before constructing the native-adapter payload:

- Duplicate parameter names are rejected case-insensitively across positional and named arguments.
- Distinct named parameters resolving to the same DISPID are rejected.
- An ordinary named parameter cannot use the reserved `DISPID_PROPERTYPUT` (-3).
- The dedicated property-value slot remains distinct and is emitted first with `DISPID_PROPERTYPUT`.

This prevents invalid or ambiguous DISPPARAMS from reaching a platform adapter.

## Regression coverage

- Duplicate named parameter names with different casing.
- Same parameter supplied once positionally and once by name.
- Two names mapped to one DISPID.
- Reserved property-put DISPID incorrectly assigned to an ordinary named argument.
- Valid named index plus property setter value ordering.

## Commits and validation

- Implementation: `f5bb8e995ad460678f009abe51adb6bd4cfd7eac`.
- Tests: `b659d4cd5a00cc73431113b6b288a489f126f94b`.
- CI/test execution has not been verified.

## Follow-up: deterministic name lookup

Case-insensitive lookup previously returned the first matching key encountered in a Go map. If malformed metadata supplied keys differing only by case but mapping to different DISPIDs, the selected DISPID could vary with map iteration order. Lookup now rejects conflicting folded matches. A regression covers the ambiguous map.

Additional commits:
- `11d68cae810940e2289f83c8a62cf51880b7fe37` — collision-safe lookup.
- `88a5f4788483ce3a4e156ec9e0c1d25f37cbb192` — regression test.
