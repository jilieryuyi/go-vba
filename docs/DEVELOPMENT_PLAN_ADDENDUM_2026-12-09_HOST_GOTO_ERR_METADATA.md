# Development plan addendum — Host GoTo Err metadata

Date: 2026-12-09

- [x] Add parsed regression coverage for Host default-member partial ByRef publication recovered by caller `On Error GoTo`.
- [x] Assert complete VBA Err metadata: Number, Description, Source, HelpFile, and HelpContext.
- [x] Assert partial argument publication and untouched later arguments remain distinct after `Resume Next`.
- [ ] Obtain an allocated Go 1.23 runner and execute the focused test, `go test ./...`, `go vet ./...`, and Windows native Automation suite.
- [ ] Confirm the error metadata and partial ByRef visibility against Microsoft Office VBA behavior.

This addendum is a supplemental task record. It does not change the denominator of the canonical `docs/DEVELOPMENT_PLAN.md` checklist until the task is incorporated there.
