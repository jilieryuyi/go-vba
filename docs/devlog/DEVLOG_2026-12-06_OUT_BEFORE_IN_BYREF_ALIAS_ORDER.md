# Native Automation ByRef alias ordering: [out] before [in]

## Scope

Add the reverse-order regression for the native DISPPARAMS ByRef alias policy. The existing mixed-direction test placed [in] before [out], while the implementation contract requires the result to be independent of argument order.

## Regression

- Pass one caller reference through two aliases, with pure [out] first and pure [in] second.
- Assert both DISPPARAMS entries point to the same native VARIANT cell.
- Assert the caller is read exactly once and the shared native cell is initialized from that input snapshot.
- Simulate the Automation server replacing the native value.
- Assert synchronization writes the caller reference exactly once and publishes the replacement.

## Compatibility invariant

Direction policy is computed across the complete argument list before native cell allocation. An early [out] alias must not erase an input snapshot supplied by a later [in] alias; the presence of any output-bearing alias enables one caller writeback for the shared identity.

## Commit

- `d9e4684b` — reverse-order regression test.

## Verification

GitHub Actions currently returns failed jobs without step summaries or downloadable logs. No local Go or Windows/amd64 execution was available for this change. The test is committed but remains unverified; do not treat CI as passing.
