# Development plan addendum — Environment-backed Automation write-back

Date: 2026-12-09

- [x] Route a real Environment variable reference through external DispatchRequest construction.
- [x] Snapshot the reference with `BindAutomationDispatchReferences`.
- [x] Stage a simulated native ByRef result and publish it with `WriteBack`.
- [x] Reject write-back after the declaring scope has closed.
- [ ] Verify duplicate aliases share one Automation cell and one caller write through the complete interpreter path.
- [ ] Verify typed assignment conversion failures and compensation reporting.
- [ ] Design the shared storage protocol across Environment cells, ByRef parameter aliases, and proxy l-values.
- [ ] Only expose revision/snapshot/lease capabilities after all mutation and cleanup paths use the same synchronization domain.
