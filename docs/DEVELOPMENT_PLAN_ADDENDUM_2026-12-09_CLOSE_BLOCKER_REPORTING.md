# Development addendum — Close blocker reporting

Date: 2026-12-09

## Implementation

Integrated the cleanup phase blocker collector into `EvaluationContext.Close`. When a phase cannot advance, the returned error now includes the phase identifier and outstanding owner/queue counts, while wrapping the existing `ErrHostCleanupPending` sentinel so callers using `errors.Is` remain compatible.

Tracked queue entries are reported by dependency owner. Only legacy queue entries not represented by tokens are reported under queue labels, avoiding duplicate counts.

## Tests

Extended the Host lease ordering test to assert both:
- `errors.Is(err, ErrHostCleanupPending)` remains true.
- The returned error includes the blocking Host lease owner.

## Validation

The implementation and test changes were pushed to main. CI results must be evaluated from the associated workflow run; no local Go test run is claimed.

## Follow-up

Extend the same error context to environment-parent dependency failures, where a failed child Environment should identify the child and the ancestor teardown it prevents. Keep error wrapping compatible with existing sentinels.
