# 2026-12-05 — Conflicting Type Library identity rejection

## Change

- Project-level Type Library resolution now rejects two structurally different snapshots that claim the same normalized library identity.
- The single-project resolver checks duplicates already present in `Project.TypeLibraries` instead of silently keeping the first entry.
- Project-graph staging checks identity consistency across different projects before publishing any staged state.
- The transitive closure resolver also rejects conflicting roots/dependency snapshots instead of silently treating the first loaded identity as authoritative.
- Structurally identical duplicates remain deduplicated. Comparisons use `reflect.DeepEqual` over the normalized host-neutral snapshot.
- Added regressions for conflicting duplicates in one project and for the same identity carrying different metadata across two projects. Both assert failure without mutating the original project state.

## Commits

- Closure and graph conflict checks: `375e5e80e5887ce221703bd9744a7d3b3d16513b`
- Single-project duplicate handling: `36e393bc336342b736d2afa5bf46c7b668aab2bc`
- Seen-index correction: `2493a744103de38b63a6ea16fb7f074829c1a4eb`
- Regression tests: `0684a7152d2a2f480ac1ae5db8bd4e21592f0f96`
- Test import/finalization: `9156e0164bb87ee5b129608e0522b43a7da6ed67`
- Formatting follow-up: `7436dab130f270e40aa36fa91bb5cf6983a35d41`

## Verification

- Latest Go 1.23 Actions run `47508987383` completed as failure, but its job reports `steps=null` and `logs_url=null`. No evidence is available that formatting, tests, or vet ran. This is not evidence of a source failure and is not a passing test result.
- The source and tests were reviewed through repository contents; local Go execution was not available in this workflow.

## Next

Add context-cancellation and duplicate-identity tests for provider-returned transitive dependencies, then build a host-neutral metadata import layer that converts TYPEATTR/FUNCDESC/IMPLTYPEFLAGS into validated Type Library snapshots. Keep Windows COM acquisition in a separate adapter.
