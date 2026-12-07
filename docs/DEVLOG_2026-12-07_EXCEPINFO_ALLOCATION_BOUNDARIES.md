# 2026-12-07 — EXCEPINFO allocation-boundary regression coverage

## Change

Added `TestNativeAutomationEventExceptionInfoRollsBackAtEveryBSTRAllocationBoundary` to exercise failure at each of the three staged EXCEPINFO BSTR allocations (Source, HelpFile, Description).

For each failure position the test asserts:
- allocation stops at the failing field;
- every earlier successful allocation is freed exactly once;
- no BSTR pointer is left in EXCEPINFO;
- SCODE reports `E_OUTOFMEMORY`.

This complements the earlier focused second-allocation failure regression and makes the ownership contract explicit at all boundaries.

## Verification

The test is Windows/amd64 build-tagged. No Windows runner result is available in this session; execution remains pending. Run the focused EXCEPINFO tests and the full package suite on Windows/amd64.
