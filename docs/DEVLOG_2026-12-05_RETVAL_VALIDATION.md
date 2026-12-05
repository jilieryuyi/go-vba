## 2026-12-05 — Retval validation at semantic binding boundary

- Mirrored retval cardinality and required-[out] constraints in semantic.BindExternalMember, not only typelib.Library.Validate, because callers can construct semantic symbols directly without first registering a validated library snapshot.
- Updated the Type Library validation regression so the retval+LCID conflict reaches its dedicated diagnostic after satisfying required-[out] metadata.
- Strengthened the parsed-source retval integration test to assert ReturnType Long is actually present in DispatchRequest.
- Added a semantic binding regression rejecting duplicate retval parameters.
- Test execution remains unverified; Actions jobs still fail before allocating a runner.

---
