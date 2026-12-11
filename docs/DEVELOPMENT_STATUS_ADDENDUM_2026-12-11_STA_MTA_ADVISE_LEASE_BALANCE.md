# GoVBA — STA/MTA event Advise lease-balance coverage

Date: 2026-12-11

## Source correction

A post-migration read-back found a malformed local declaration in the MTA
wrapper (`tlease` instead of `lease`). Corrected in commit
`5bd52cda227569bb429f4fe566d9d19dc02d8f8d`. A subsequent read-back confirms
both STA and MTA wrappers compile syntactically at the source-text level and
both use AcquireLease/Release. This is not a compiler result.

## Integration regression tests

Added a shared fixture and two Windows tests:
- `TestNativeAutomationSTAAdviseEventSinkBalancesTemporaryLease`
- `TestNativeAutomationMTAAdviseEventSinkBalancesTemporaryLease`

Each test drives the public AdviseEventSink wrapper, simulates the connection
point's AddRef on successful Advise, and verifies:
1. The temporary lease is balanced immediately after Advise returns.
2. The connection point retains exactly one sink reference while subscribed.
3. Unadvise drops that connection-point reference.
4. Closing the sink owner and connection point leaves no registered native sink.

Commit: `434bebe3c43144c33791f54e2566253b43eed9ec`.

## Validation

Not executed. The tests are Windows/amd64-specific. No gofmt, compile, test,
race, vet, or native COM result is claimed. GitHub Actions jobs still need a
real runner assignment before any validation result can be accepted.
