# Development Log — DISPID-Based External Member Binding

Date: 2026-12-08

## Changes

- Added `ProjectScopes.ResolveExternalMemberByQuery`, which binds external interface declarations by a combination of case-insensitive member name, COM DISPID, and Automation invocation kind.
- Added `ResolveExternalMemberByDISPID` as a focused convenience API.
- Queries traverse the same root-first, cross-TypeLib inheritance chain used by name-based member lookup.
- DISPID lookup preserves the actual declaring interface and Type Library identity.
- Unlike name-based VBA shadowing, DISPID queries intentionally do not silently prefer derived declarations: if multiple declarations match the same DISPID and invocation constraints, resolution reports ambiguity.
- Added regression coverage for inherited DISPID lookup, duplicate DISPID ambiguity across base/derived interfaces, and combined name + DISPID + InvokeKind filtering.

## Commits

- Implementation: `fad57e23c934dcf55028d65cb2b311306f5186a4`
- Tests: `bbe949d5b59f35300966c2522322e4c3fa5527ee`

## Validation

GitHub Actions run [47954744912](https://github.com/jilieryuyi/go-vba/actions/runs/47954744912) was queued at the time of inspection. No test result is available yet; no test pass is claimed.
