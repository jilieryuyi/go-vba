# Development status addendum — teardown dependency matrix

Date: 2026-12-09

## P10-14 — cleanup dependency audit

This batch records the dependency contract for retryable EvaluationContext.Close. It is an audit/design checkpoint; it does not claim that every cleanup phase is already gated or that concurrent teardown is supported.

### Resource dependency matrix

| Cleanup resource | Owner / retained state | Potential dependent resource | Required failure behavior |
|---|---|---|---|
| Host ByRef recovery leases | Context/class-instance recovery queues | Class instances, their fields, caller storage | Keep class instances and dependent environments alive until restoration and lease release complete |
| Host enumerator cleanup | Context pending enumerator queue | Enumerator-backed host objects and any values retained by the enumerator | Retain failed close callback; do not discard its retry record |
| Rejected Host transaction cleanup | Context pending transaction queue | Host storage transaction / adapter state | Retain failed rollback/abort obligation; do not treat an unknown outcome as success |
| Class instance disposal / Class_Terminate | Context class registry and per-instance queues | Class fields, owned Host references, environments | Keep failed instances registered; do not close their dependencies; do not rerun a completed Class_Terminate |
| Open file cleanup | Context file table / filesystem handles | File-backed streams and pending I/O state | Preserve failed handles for retry; do not clear the slot before successful close |
| Frame cleanup | Pending frame environments | Variables, ByRef aliases, local object references | Keep the frame and owned references alive if release fails |
| Variant / clone cleanup | Pending Variant and clone cleanup queues | Referenced object graphs and clone-owned references | Retain only failed release obligations; never silently drop a failed release |
| L-value snapshot cleanup | Pending l-value cleanup queue | Captured property/index/default-member snapshots | Preserve snapshots while their release is pending; avoid releasing parent environments first |
| Static environment cleanup | Module/procedure Static environments | Static-owned object references and module runtime metadata | Retain Static environments until owned values are released |
| Module/root/current Environment cleanup | Environment ownership graph | Any child frame, class, Static, or l-value still referencing it | Close only after all dependent resources have completed cleanup |

### Ordering rules

1. A failed cleanup callback is not equivalent to a completed release. Its obligation must remain discoverable and retryable.
2. A resource may be released only after every resource that depends on it has completed cleanup.
3. Independent cleanup branches may continue after a failure only when doing so cannot invalidate a dependency of the failed resource.
4. A retry must operate on the retained obligation, not recreate the resource or replay completed user-visible work.
5. A callback may enqueue new cleanup work. Each Close pass must detect newly registered work before marking the context closed.
6. Cleanup callbacks may re-enter host/interpreter code. Do not hold broad interpreter locks while invoking them.
7. Preserve error aggregation: return all relevant failures with errors.Join while retaining the individual retry records.

### Existing gates confirmed in the current implementation record

- Pending Host ByRef lease, enumerator, and rejected-transaction cleanup gates class teardown.
- Remaining registered class instances gate release of project files, clone/Variant/frame/l-value obligations, module environments, Static environments, and project/current environments.
- Class disposal is blocked while ByRef compensation is pending or in progress.
- Session Close is idempotent and retryable after a failed teardown.

### Gaps requiring code-level verification

- Whether CloseAllFiles retains every failed file slot and whether its errors gate frame/Environment cleanup correctly.
- Whether frame cleanup, Variant cleanup, clone cleanup, and l-value snapshot cleanup retain failed obligations without releasing parent environments.
- Whether Static cleanup is ordered after all frames and callbacks that may still reference Static cells.
- Whether module, project, root, and current Environment cleanup are gated independently rather than by one overly broad early return.
- Whether callbacks that enqueue new obligations during each of these phases are detected before the owning resource is cleared.

No source-level test, gofmt, build, race, vet, or Windows Automation pass is claimed in this addendum. Recent Actions failures with missing job steps/logs do not establish source success or failure.

## Next

P10-15 should implement the first uncovered dependency gate selected from the code audit, with deterministic failure injection and a retry test. Start with file handles and frame/environment ownership because they form clear, externally observable resource boundaries. Do not introduce a blanket teardown early return: preserve independent cleanup where the dependency graph allows it.
