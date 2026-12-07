# 2026-12-08 — Clarify ordinary Automation reference-cell ownership

## Finding

The ordinary `AutomationReferenceCell` uses `cloneAutomationValue`, which recursively copies SAFEARRAY/container structure and bounds but intentionally preserves object payloads and ByRef cells by identity. It does not AddRef, clone, or Close ordinary VT_UNKNOWN/VT_DISPATCH objects.

Several API comments called these results an "owned snapshot". That wording could lead an adapter to call `CloseOwnedAutomationValue` on a structural snapshot and release an object still borrowed from its caller.

## Change

- Document ordinary `AutomationReferenceCell` as non-owning.
- Distinguish copied Go containers from borrowed COM object payloads.
- Clarify that `AutomationOwnedReferenceCell` is the ownership-aware alternative.
- Document `cloneAutomationValue` as a structural clone, not an ownership clone.
- Add a regression proving Read copies the nested array container while preserving the borrowed object identity, and that replacing the cell does not release that borrowed object.

## Verification

Implementation/documentation commit: `24dfa89f`.
Regression commit: `416a3fba`.

Tests have not been executed in this environment. GitHub Actions currently has no accessible runner step logs; no test or CI success is claimed.
