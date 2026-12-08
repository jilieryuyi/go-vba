# Development plan addendum — Module and Static Environment retention

Date: 2026-12-09

- [x] Verify pending Environment l-value cleanup retains the root Environment.
- [x] Verify nested active Environment and lexical parent retention.
- [x] Verify module variables, module-owned procedure Static, and context-owned procedure Static Environments remain open and registered while the token is pending.
- [ ] Verify Release callback reentrancy that registers a new Environment l-value cleanup obligation during Close.
- [ ] Verify no newly registered token or cleanup entry is overwritten by detached-batch retry logic.
- [ ] Run focused interpreter tests, full test suite, vet, and race validation.

Acceptance: root, module, and Static scopes remain alive until every l-value cleanup dependency is discharged, including obligations registered reentrantly during teardown.
