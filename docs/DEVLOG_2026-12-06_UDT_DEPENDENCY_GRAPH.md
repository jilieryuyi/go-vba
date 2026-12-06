# UDT dependency graph

## Change

- Added UDT dependency nodes keyed by project identity, module, and type name.
- Indexed UDTs across all transitively loaded project references.
- Added field-type edges for locally resolved and directly imported UDTs.
- Added cycle extraction for local and cross-project UDT dependencies.
- Added opt-in SEM019 diagnostics. The analysis is not automatically wired into project validation while recursive UDT compatibility rules are still being specified.
- Added local-cycle, cross-project-cycle, and intrinsic-field tests.

## Validation

GitHub Actions runner allocation has repeatedly failed before any job steps start (runner_id=0); this is infrastructure failure, not a passing test result. Go tests still need execution in a functioning runner or local Go environment.


## Integration follow-up

- Exposed the UDT dependency snapshot on `ProjectAnalysis.UDTDependencies`.
- `AnalyzeProjectSemantics` now constructs the graph alongside project scopes and reference exports, so downstream consumers can inspect cross-project type dependencies without rebuilding the graph.
- Cycle diagnostics remain opt-in; the analysis pass does not yet reject recursive UDTs.
- Added a project-analysis integration test for an acyclic UDT dependency.


## Graph integrity validation follow-up

- Added `(*UDTDependencyGraph).Validate()` to check complete and unique node identities, edge endpoint membership, non-empty field names, and closed cycle paths with matching field counts.
- The builder now validates its own output before returning it. This makes malformed graph state fail at the semantic boundary rather than leaking to consumers.
- Added tests for valid built graphs, dangling edge targets, and malformed cycle metadata.
- Validation checks structural integrity only; it does not decide whether a particular recursive UDT declaration is legal under every VBA dialect/host.
