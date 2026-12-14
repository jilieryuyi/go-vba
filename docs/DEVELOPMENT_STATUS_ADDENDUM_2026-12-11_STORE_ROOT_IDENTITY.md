# Development status addendum — transaction store root identity

Date: 2026-12-11

Four durable file stores now capture root-directory identity at open time: mutation receipt, recovery lease, mutation-batch manifest, and commit evidence. Each exposes VerifyRootIdentity(), and primary path-resolution/acquisition paths reject missing or replaced roots. The shared errors distinguish unavailable roots from changed/non-directory roots.

This is a path-based preflight defense, not a complete defense against a concurrent directory replacement between validation and filesystem access. Directory-handle-relative operations remain a possible next hardening step.

Tests were added for replacement of all four roots and removal of a root. Tests have not been executed locally; CI validation is pending.
