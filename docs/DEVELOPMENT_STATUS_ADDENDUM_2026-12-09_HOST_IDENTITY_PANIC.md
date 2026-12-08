# Development status — Host storage identity callback panic containment

Date: 2026-12-09

## Change

`externalPropertyReferenceIdentity` now calls `HostObjectIdentity()` through `safeHostObjectIdentity`. A panic from a Host-provided identity callback no longer unwinds interpreter l-value resolution. Missing, empty, or panicking identity providers return no shared storage identity; this avoids fabricating an alias key, but cross-wrapper alias grouping is not guaranteed for such a receiver.

Added `TestExternalPropertyReferenceIdentityContainsHostIdentityPanic`.

Commits: implementation `d57c24506c7249ce82d96db335f63b7034741229`; test `035b4165afba12235dcc57e8e5e4936098cfd985`; handoff `d4b933efb871e17dea4db91c6f39d7bf026a6cc3`; inventory `7bc8b88934e733a4913b4d0955cb8a50feb82881`.

## Validation

GitHub Actions run #17537 (ID `48155747437`) failed both Go 1.23 jobs without step arrays. Direct job-log retrieval returned `BlobNotFound`. Failed jobs were re-queued; no test, compile, or race-detector pass is claimed.
