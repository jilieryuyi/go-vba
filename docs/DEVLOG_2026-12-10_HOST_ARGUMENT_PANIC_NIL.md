# Development log — Host argument evaluation panic(nil) cleanup

Date: 2026-12-10

## Change

Extended the callback-boundary audit to the Host member argument evaluation path in `internal/interpreter/context.go`.

The old panic cleanup defer used `recover() != nil`. Under legacy `GODEBUG=panicnil=1`, a panic(nil) during evaluation or ownership cloning of a later Host argument could skip cleanup of previously retained argument Variants. The panic could also be swallowed by the recover call.

The path now uses an explicit `argumentEvaluationCompleted` flag:

- Normal early-return paths mark completion before performing their existing explicit cleanup, preserving their previous error behavior.
- The Host invocation handoff marks completion after transferring argument cleanup ownership to `invokeHostMemberCall`.
- An actual panic, including panic(nil), triggers cleanup of all already-evaluated argument Variants and then re-panics with the recovered value.

This keeps cleanup local to argument preparation and does not change the Host invocation cleanup owner.

## Commit

- `d098ddb5` — clean Host arguments after nil panic.

## Validation

No local Go test, race, vet, or gofmt run is claimed. The change has been inspected after commit to confirm all normal early returns in the protected argument preparation block mark completion.

## Follow-up

- Add a focused regression where a later Host argument expression panics after an earlier argument has acquired an owned object reference.
- Continue scanning callback-boundary recovery sites and validate with CI logs once GitHub makes them available.
