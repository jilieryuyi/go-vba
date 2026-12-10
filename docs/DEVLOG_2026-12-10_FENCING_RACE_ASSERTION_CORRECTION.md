# Regression-test correction — operation-aware race assertions

Date: 2026-12-10

The 64-round Host fencing barrier race test now tags each concurrent result with its operation name (`mutation` or `barrier`). The previous assertion inferred which operation had produced a nil result from the final epoch value; that was unnecessarily indirect and could mask an unexpected mutation error when the other operation succeeded.

The revised test independently requires:
- the epoch-2 barrier operation to return nil;
- the epoch-1 mutation either to succeed before the barrier linearizes or to return the stale-epoch error after it;
- every epoch-1 retry after the barrier returns to fail as stale;
- the final epoch to remain 2 and the effect count to remain at most one.

This is a test-quality correction, not a change to the Host adapter contract.

Validation is still pending because no functioning Go runner is available in the current execution environment.
