# Development status addendum — cross-registry Static Environment aliases

Date: 2026-12-09

## Completed

- Expanded the Static alias cleanup helper to remove references from both `moduleRuntime.staticLocals` and `EvaluationContext.staticLocals`.
- A successfully closed Environment is now removed from every procedure-Static registry that points to it. A failed Environment remains registered in all registries, preserving retry ownership.
- Extended Module reset handoff tests to cover:
  - an unvisited context-level Static alias that must survive a cleanup handoff;
  - a failed shared Environment whose Module and context-level aliases must both remain until retry;
  - successful retry removing the context-level alias;
  - ResetAllModuleStaticLocals removing context-level aliases when a shared Environment closes and a Host cleanup handoff is created.
- Commits:
  - implementation: `9962e629fda7edddb6e3529172e3e4078a5952c0`
  - Module reset shared-registry coverage: `85fbdc3c26abf375fe6f36d8162f15a9b76ad66b`
  - ResetAll shared-registry coverage: `3beb7aca2ef495ac222a06f88d69bc27ab1a2320`

## Verification

- CI status and workflow run lookup are pending for the latest commit. No local Go execution was available in this task context; compilation and tests remain unverified.

## Next

- Audit Context.Close ordering when Module and context-level Static registries share the same Environment.
- Cover mixed close failures across multiple aliases and ensure successful scopes are removed while failed scopes retain all aliases.
- Run focused interpreter tests, full `go test ./...`, `go vet ./...`, and race validation with usable logs.
