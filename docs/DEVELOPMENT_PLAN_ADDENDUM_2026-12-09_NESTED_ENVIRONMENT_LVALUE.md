# Development plan addendum — nested Environment l-value dependency coverage

Date: 2026-12-09

- [x] Keep the root Environment alive while context-wide Environment l-value cleanup tokens are pending.
- [x] Verify a nested active Environment and its lexical parent both remain open and attached during failed context teardown.
- [ ] Add Module Environment and procedure Static Environment retention tests.
- [ ] Add callback-enqueued Environment l-value cleanup retry coverage.
- [ ] Run focused interpreter tests, full test suite, vet, and race validation.

Acceptance: a pending Environment-owned l-value snapshot cannot outlive any Environment or lexical parent it may reference; teardown succeeds after the exact obligation is discharged.
