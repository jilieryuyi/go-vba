# Development plan addendum — Environment l-value cleanup dependency gate

Date: 2026-12-09

- [x] Include pending Environment l-value cleanup tokens in the context's general pending-cleanup predicate.
- [x] Prevent root and dependent Environment teardown while an Environment l-value token remains outstanding.
- [x] Add a regression proving failed Close retains the root Environment and a later Close succeeds after token completion.
- [x] Add nested module/Static Environment coverage proving a failed Static l-value snapshot retains both ancestors until retry.
- [ ] Add callback-enqueued Environment l-value cleanup retry coverage.
- [ ] Verify focused, full, vet, and race suites on a runner with accessible logs.

Acceptance: no Environment that may be referenced by an outstanding l-value cleanup obligation is closed; successful cleanup remains retryable and the context is marked closed only after all dependencies are discharged.
