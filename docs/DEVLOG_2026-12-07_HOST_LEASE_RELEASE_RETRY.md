# Retryable Host ByRef lease release

Date: 2026-12-07

## Problem

The legacy Host ByRef lease release closure used a one-shot boolean. It attempted every release once and then permanently reported itself as released, even when an adapter returned a transient failure. The invocation surfaced the cleanup error, but the exact release obligation was no longer reachable by context teardown.

## Implementation

- Keep only failed release callbacks after each pass; successful releases are detached.
- Preserve acquisition order in the retained set so each retry attempts releases in strict reverse acquisition order.
- Return the partially acquired cleanup closure alongside acquisition errors, allowing the invocation boundary to transfer failed obligations to EvaluationContext.
- Store failed invocation cleanup closures on the context and retry them at the beginning of EvaluationContext.Close, before class termination and dependent object cleanup.
- Preserve remaining callbacks when Close still fails, so a later Close can retry.
- Document the public contract: a release error guarantees the lease remains held and the same callback is safe to retry. Ambiguous release outcomes are not retryable and must not use this capability.

## Regression coverage

TestHostProcedureRetainsFailedLeaseReleaseUntilContextCloseRetry checks that Host writes are already committed when release fails, the lease remains held after the first attempt, Context.Close performs the second attempt successfully, and repeated Close does not release twice.

## Commits

- Retry closure: e59c99ecf818d4ab933d9eaf93b67d6684ffa644
- Partial acquisition handoff: bb30ef4748994abaefbb16a52c94feb7ae4faff2
- Context registry: 67af224300f9884080dad433d9350655f66f0547
- Invocation handoff: e066914a3c8ec21c0f47f2e42c4f3e418aa376f5
- Context teardown: 9cd2d5cd473c6e8f08d1df565173329f9a58349e
- Integration test: 2a9198e610765eae2ad12de656d44d8893495bb5
- Public contract: 5b42ce841c9252626346457c5d7b5e4690c2a590

## Validation

No local Go toolchain verification was performed in this session. Do not claim gofmt, tests, race, or vet passed. GitHub Actions must be inspected for actual runner assignment and step logs; earlier jobs frequently failed with runner_id=0 and empty steps.

## Follow-up

- Corrected Context.Close error accumulator declaration order and ensured the pending Host lease registry is cleared on successful final teardown: `5095880d361c5ca9b029c781766fbf0255bad974`.
- Current Actions run `47686221960` still has `runner_id=0` and empty steps for both Linux and Windows jobs. Container Go 1.23.2 is present, but private-repository checkout is blocked by unavailable outbound DNS; no local gofmt/test result is claimed.
