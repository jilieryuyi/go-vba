# Development log — Host member storage identity

Date: 2026-12-08

## Change

Generic Host member and indexed-member l-value proxies now use the same stable receiver/member/index identity mechanism already used for registered Automation property proxies.

- A simple Host member identity includes the comparable receiver object and normalized member name.
- An indexed Host member identity additionally includes the already-evaluated index arguments retained by the l-value.
- Non-comparable receiver implementations deliberately return no shared identity and continue to use per-proxy identity. This avoids unsafe interface comparisons and false aliasing.

## Tests added

- Same receiver and case-insensitive member names share identity.
- Different member names do not share identity.
- Distinct receiver objects do not share identity.
- Same indexed property and equal indices share identity.
- Different indices do not share identity.
- Non-comparable receiver values use the fallback path.

## Validation

The runtime and regression tests are committed to main. No Go test execution result is available yet; current GitHub Actions jobs have been failing before runner allocation and expose no step logs.
