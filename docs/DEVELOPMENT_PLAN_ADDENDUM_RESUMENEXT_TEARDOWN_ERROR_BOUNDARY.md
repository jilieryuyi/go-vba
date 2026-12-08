# Development plan addendum — Resume Next / teardown error boundary

- [x] Add a regression assertion that a handled forwarded indexed Property ByRef procedure error is not re-exposed through the later independent `EvaluationContext.Close` cleanup result.
- [x] Preserve existing assertions for caller continuation, `Err.Number`, frame restoration, retained snapshot ownership, and cleanup retry.
- [ ] Execute focused interpreter tests and the full Go 1.23 Linux suite.
- [ ] Execute race, vet, and Windows native Automation validation on functioning runners.
- [ ] Continue nested indexed Property Get/Let/Set ByRef cleanup tests after runner diagnostics are restored.

Implementation/test: `8181d0938ae3d5c71afe010f0b7d2a843d268996`.
Session handoff: `6cb1a468b15cb505004d4986f28558e63be8c84d`.
