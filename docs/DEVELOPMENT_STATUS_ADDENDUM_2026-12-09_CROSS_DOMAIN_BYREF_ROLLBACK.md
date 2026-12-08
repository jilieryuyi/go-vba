# Development status — cross-domain ByRef write and rollback failures

Date: 2026-12-09

- Strengthened `TestAutomationDispatchReferenceSetCompensatesAcrossDomainsAndRetainsRetry` with deterministic per-reference write-attempt fault injection.
- The forward write in the second domain now fails after the first domain has published; reverse compensation restores the second target, while an injected failure restoring the first target leaves exactly one pending compensation.
- The test verifies the pending target remains at its partially published value, the other target is restored, and `RetryCompensation` later restores the original value and clears the obligation.
- This closes the cross-domain write-failure plus rollback-failure/retry test gap. It does not establish native adapter conformance or successful execution on CI.
- Implementation commit: `7061e05f3f04b573bd258cb4f4d404ad3333423b`.
- Plan update: `ecb90611b4a1a7c0b0e9337e300edcf7fb16609e`.
- Validation remains pending: focused runtime test, full Go 1.23 Linux/Windows suites, gofmt, race, vet, and Windows native Automation tests must run on functioning runners.
- Next: inject batch-lease Close errors and callback panics at acquisition, write, rollback, and reverse-release boundaries; verify primary write errors and retry obligations remain observable without leaking acquired leases.
