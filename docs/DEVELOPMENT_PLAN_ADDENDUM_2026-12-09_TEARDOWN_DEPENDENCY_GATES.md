# Development plan addendum — teardown dependency gates

Date: 2026-12-09

## P10-14 — cleanup dependency audit

- [x] Record the owner and dependent-resource relationship for Host leases, enumerators, transactions, class instances, files, frames, Variants, clones, l-value snapshots, Static environments, and root/module environments.
- [x] Specify retry, callback-reentrancy, error-aggregation, and dependency-order invariants.
- [x] Identify existing class/Host cleanup gates without overstating their validation.

## P10-15 — file and frame teardown dependency gates

- [x] Verify failed stream close retains the exact file slot for retry.
- [x] Continue closing independent file handles after one stream fails.
- [x] Aggregate all stream close failures rather than returning only the first.
- [x] Gate pending frame, Variant, l-value, Static, and Environment teardown on successful file closure.
- [x] Add failure-injection tests for retained streams, independent handles, frame retention, and module Environment retention.
- [ ] Verify interaction with pending Host lease/enumerator/transaction cleanup.
- [ ] Verify reentrant cleanup callbacks that enqueue new obligations.
- [ ] Verify Static cleanup failure retains its Environment and can retry.
- [ ] Run focused, full, race, vet, gofmt, and Windows Automation validation when CI provides usable runner logs.

## P10-16 — Static and environment cleanup retry audit

- [ ] Trace ResetAllModuleStaticLocals failure paths and confirm every failed Static Environment remains registered.
- [ ] Confirm moduleRuntime.staticLocals and EvaluationContext.staticLocals do not diverge after partial reset.
- [ ] Add deterministic tests for one Static Environment failing while independent Static Environments complete.
- [ ] Ensure parent module/root environments remain open while any child Static or frame cleanup is pending.
