# Development status addendum — Static parent Environment dependency gate

Date: 2026-12-09

## P10-16 — implementation

A code-level dependency gap was found in EvaluationContext.Close: ResetAllModuleStaticLocals retained a Static Environment after a failed release, but Close continued into module and project Environment teardown. A failed child could therefore outlive a parent whose owned references had already been released.

Implemented in internal/interpreter/context_lifecycle.go:

- Build a set of parent Environments that must remain alive whenever a Static child remains registered after ResetAllModuleStaticLocals.
- Preserve every lexical ancestor, not only the immediate parent.
- Skip closing protected module, project/root, and current Environments while a failed Static descendant remains pending.
- If closing a module or context-level Static Environment itself fails later in teardown, protect its parent chain as well.
- Continue cleaning independent module branches; this is a dependency gate, not a global early return.
- On the next Close, retry the retained child first. Once it closes successfully and its registry entry is removed, the parent chain becomes eligible for cleanup.

Added internal/interpreter/context_static_parent_cleanup_test.go. The failure-injection test builds a root -> module -> Static Environment chain, makes the Static-owned object fail its first Release, and verifies that neither module nor root owned references are released until the second Close succeeds.

## Validation status

The source and regression test are committed. The connected GitHub operations in this session do not provide a local Go execution environment or an Actions dispatch operation. No gofmt, go test, race, vet, Linux, or Windows test pass is claimed. Formatting of the changed lifecycle block was normalized manually; CI remains required.

## Remaining

- Run focused tests for context teardown and module Static cleanup on Go 1.23.
- Run the complete package and repository test suites, race, vet, and Windows Automation tests.
- Verify context-level Static cleanup failure and module Static cleanup failure together with pending Host lease/enumerator/transaction callbacks.
- Audit environment parent links for shared Static aliases spanning multiple modules and referenced projects.
