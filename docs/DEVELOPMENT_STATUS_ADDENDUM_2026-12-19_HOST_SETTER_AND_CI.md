# Main-branch continuation — Host setter identity and CI evidence — 2026-12-19

## Snapshot

- Branch: `main`
- HEAD inspected: `e08407f464e1950ddc760a7f922657a0e21a2d3d`
- Latest change: shared Host setter reference identity regression coverage.
- Related commits: `29ac79377f2ab2db42291fdc5c617b0d5f45dc03` (test), `0477cac8914dc47b549ff067a52e501fcbefb908` (plan tracking), `e08407f464e1950ddc760a7f922657a0e21a2d3d` (status tracking).

## Progress

- [x] Extend the existing `internal/interpreter/property_test.go` test matrix for a Property Set whose final value argument shares the same Host reference as an earlier ByRef index argument.
- [x] Assert the aliased Host reference is read and written exactly once, while the non-aliased final value remains untouched under the Property Set final-value ByVal rule.
- [x] Keep the case in the existing Property module test file; do not create a one-case test file.
- [ ] Obtain executable Linux and Windows Actions results for the new test and the current main HEAD.
- [ ] Continue the P0 protocol work below; Host argument identity coverage is runtime boundary coverage and must not be counted as an MS-VBAL language feature.

## CI evidence

- Current push run: [#50507871334](https://github.com/jilieryuyi/go-vba/actions/runs/50507871334)
- Head: `e08407f464e1950ddc760a7f922657a0e21a2d3d`
- Jobs: `Test (Go 1.23)` and `Windows native Automation (Go 1.23)`; both are still `queued`, with no executable steps or logs.
- This is runner-allocation evidence only. No test pass or source-level failure is inferred.
- CI remains non-blocking for protocol development. Re-check the run after subsequent pushes and repair any actionable failure immediately.

## Next plan increments

1. **P0 — File I/O protocol closure (LP-05):** finish reference-runtime checks for Binary/Random Seek beyond EOF (`LOF`, `EOF`, implicit Put/Get), Random short-record behavior, and Random String descriptor length units. Keep host-provider failure tests distinct from normative language semantics.
2. **P0 — UDT wire layout (LP-03/LP-06):** design a consumed-byte-aware codec contract for fixed-length UDT Strings; do not enable DBCS field serialization until byte-exact reference-runtime evidence settles adjacent-field framing, arrays, nested UDTs, and Random record sizing.
3. **P0 — Random String reserved marker:** resolve the `0xFFFF` marker above 64 KiB from reference-runtime captures or normative clarification. Do not invent an extended-length header.
4. **P1 — Validation:** run focused tests, `go test ./...`, race, vet, formatting, Windows native Automation, and supported cross-compilation whenever runners provide actionable execution. Record each result against the exact commit.
5. **P1 — Consolidation:** retain Binary/Random Get/Put/Seek cases in `internal/interpreter/get_put_file_test.go`, codec cases in `internal/interpreter/vba_binary_codec_test.go`, and UDT layout cases in `internal/interpreter/vba_udt_layout_test.go`.

## Coverage accounting

The latest previously recorded checklist ratio was 3,307 / 5,180 = 63.84%. This is task-checkbox completion only, not VBA language-protocol coverage. The shared Host setter identity case does not increase protocol coverage. Do not report 100% protocol coverage until every applicable MS-VBAL clause has an implementation or an explicitly justified unsupported/deferred disposition and conformance evidence.
