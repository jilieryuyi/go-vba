# Development status addendum — Class_Terminate and final lease race

Date: 2026-12-09

Added an integration-level lifecycle test using a registered VBA Class Module rather than constructing the interpreter's internal class instance directly.

The test retains a real Reference Lease, starts explicit ReleaseObject, and blocks the owned object's Close callback after Class_Terminate has executed. It then closes the final lease concurrently.

Two variants cover successful cleanup and a first cleanup failure followed by explicit ReleaseObject retry. Both assert Class_Terminate runs exactly once, lease close is idempotent, and owned-resource cleanup is not duplicated after success.

Validation status: committed to main; local Go test execution is not available in this session. CI status must be checked independently.
