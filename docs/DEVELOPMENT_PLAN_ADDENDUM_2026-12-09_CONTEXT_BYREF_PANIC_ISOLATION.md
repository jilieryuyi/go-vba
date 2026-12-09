# Development addendum — context recovery panic isolation

Date: 2026-12-09

- [x] Add a context-level regression test with two registered class instances.
- [x] Make the first instance's Host ByRef restore callback panic once.
- [x] Verify the context coordinator still attempts the later instance in the same pass.
- [x] Verify the panic remains observable through errors.As and only the panicking task remains Failed.
- [x] Verify a subsequent context retry completes the retained task without replaying the already-completed later instance.
- [ ] Obtain executable Go test output from a functioning GitHub Actions runner.

Implementation/test commit: `e4cbeb06025b2f8b5ddc0a0f4da5391ca516456a`.

CI run: https://github.com/jilieryuyi/go-vba/actions/runs/48244184803

The run is queued at the time this note was written. No test result is claimed until the Go 1.23 job actually executes.

Acceptance: one class instance's Host callback panic must be isolated to that instance's retained compensation task; it must not prevent recovery attempts for later registered instances, and successful tasks must not be replayed on the next context retry.
