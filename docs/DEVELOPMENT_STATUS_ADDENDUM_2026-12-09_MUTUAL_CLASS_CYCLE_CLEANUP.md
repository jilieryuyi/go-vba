# Development status addendum — mutually-owned class instance cycle cleanup

Date: 2026-12-09

Added an integration test that registers and constructs two real VBA Class Modules. Each instance stores an Object reference to the other, creating a two-node ownership cycle. One side also owns a Host-like object whose first Close attempt fails.

The test explicitly releases node A and verifies the cycle unwinds without recursively disposing A while A already owns teardown: A releases its peer lease, B runs Class_Terminate and disposes, and B's back-reference decrements A's reference count without re-entering A.Dispose. The injected A-side cleanup failure leaves A retryable while B remains disposed.

A second ReleaseObject completes A's pending cleanup. Both Class_Terminate procedures must remain one-shot, and the failed resource is retried without repeating successful peer cleanup.

Validation: committed to main. No local Go test or race-detector execution is claimed in this session; check CI independently.


## Follow-up coverage

Extended the cycle suite with three real Class Module instances linked in a ring. Two independent roots are explicitly released from separate goroutines at the same time. The test verifies that nested lease decrements unwind the third node without recursive disposal, all three instances reach the disposed state, and each `Class_Terminate` executes exactly once. This supplements the two-node transient cleanup failure and retry scenario above.
