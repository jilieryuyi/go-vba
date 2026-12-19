# Fixed String sequential DBCS decoding contract — 2026-12-19

## Audit result

- Existing codec API: `Decode([]byte) (string, error)`; it cannot decode a specified number of VBA characters from a larger stream while reporting consumed bytes.
- Random variable String and fixed-length UDT String have distinct framing: Random currently passes a descriptor-bounded payload; fixed-length UDT String has no per-field descriptor.
- MS-VBAL makes external character-set mapping implementation-defined. Its file I/O rules call fixed-length String storage ANSI but do not, by themselves, settle DBCS framing across adjacent fixed fields.
- No production code or tests were changed because a byte-level runtime capture is still required before choosing framing semantics.
- Existing SBCS-only UDT fixed-string checks remain in place. Existing module tests remain consolidated.

## Plan

- [x] Audit current codec interface and callers.
- [x] Separate Random byte-bounded framing from fixed String character-count framing.
- [ ] Design a character-counted prefix decoder returning consumed byte count.
- [ ] Propagate variable encoded widths through UDT offsets, nested records, arrays and Random record sizing.
- [ ] Verify SBCS/DBCS behavior with reference-runtime captures.
- [ ] Add regression tests to existing module test files.

## CI

- Last code-bearing run #25656, commit `a8c92b6d11e35f7d3d4da80572868882c772f476`.
- Go 1.23 test job: queued.
- Windows native Automation job: queued.
- No steps or logs were available; no pass/fail conclusion can be drawn.
- Current changes are documentation-only commits `f79c4c00` and this status addendum.

## Checklist snapshot

- 3310 checked / 1877 unchecked / 5187 total (63.81% registered checklist completion).
- This is not MS-VBAL protocol coverage.
