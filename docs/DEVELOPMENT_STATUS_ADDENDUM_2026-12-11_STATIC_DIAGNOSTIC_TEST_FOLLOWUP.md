# Static diagnostic test follow-up — 2026-12-11

## Corrective work

A review of the recently added module Static ordering regression found that the prior edit had placed the next test declaration before closing the preceding context-Static test. This was corrected in commit `c551edbadaa2ef67241e0708d8609c85a3f1e752`.

The context-Static ordering test now also closes its EvaluationContext and verifies that teardown succeeds (commit `ee9c3b13300269000aa401e51ff6f38ee27b4a05`). This prevents the regression itself from leaving tracked Environment resources unclosed.

## Validation boundary

The CI run for the syntax-boundary correction still failed before runner allocation (`runner_id=0`, zero steps), so it did not compile or execute the corrected test. The newest follow-up commit triggers another workflow; inspect its job execution before treating the test as validated.

## Engineering note

Diagnostic-order tests must themselves obey the ownership contract they assert: every context that registers tracked Environment resources should be closed, and failed Close must be surfaced as a test failure.
