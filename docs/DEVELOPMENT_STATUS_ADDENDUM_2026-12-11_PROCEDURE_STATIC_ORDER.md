# Procedure Static cleanup ordering — 2026-12-11

## Finding

The Context-level procedure Static environment registry is keyed by procedure pointers. Its teardown and diagnostics previously sorted entries only by procedure name and kind. Two procedures with the same name and kind therefore compared equal, leaving their relative order dependent on the source map's iteration order.

## Change

- Added `procedureStaticLess` as the shared ordering rule for both Context.Close and CleanupDiagnostics.
- Preserve name and procedure-kind ordering, then use valid source-span offsets as a deterministic tie-breaker.
- Prefer valid source spans to unknown spans; use end offset, Erl line, access, and Static metadata as further tie-breakers.
- Added tests for same-name/same-kind source ordering and valid-versus-unknown spans.

The source-span tie-breaker improves deterministic behavior when procedures carry distinct source coordinates. Synthetic declarations with identical names, kinds, spans, and remaining metadata are still equivalent under this comparator; no pointer-address ordering is introduced.

## Commits

- `e000a2fcb047d3701c948fee204ee0552ccf24dc`: shared deterministic procedure Static ordering.
- `229a3f09c8f313e1a11d62a11ab044339feca672`: ordering regression tests.

## Validation

Not run locally. GitHub Actions status must be checked after the documentation commits; prior runs failed before runner allocation (runner ID 0, no steps), which is not evidence of a code test failure or pass.

## Next

- Inspect whether Context-level procedure Static entries can contain same-name/same-kind synthetic declarations with identical or invalid spans.
- If that case is reachable, attach a stable declaration identity at registration time rather than ordering by pointer address.
- Continue auditing cleanup callbacks for map-derived ordering, preserving explicit dependency edges and phase order.
