# 2026-12-05 — OLE DATE negative values and Automation range

## Implemented

- Native OLE DATE decoding now accepts dates before the 1899-12-30 epoch.
- Negative DATE values use the Automation representation: the integral day offset is negative and the fractional time-of-day component is applied as an absolute value.
- Native OLE DATE encoding now emits negative day and fractional components for pre-epoch wall-clock dates.
- Both directions validate the Automation DATE calendar range (0100-01-01 through 9999-12-31), rather than accepting arbitrary float values or rejecting every negative value.

## Regression coverage

Added Windows/amd64 tests for:
- 1899-12-29 06:00 encoded as -1.25 and decoded back.
- 1899-12-29 18:00 encoded as -1.75 and decoded back.
- Positive fractional time on the epoch date.
- Minimum and maximum supported calendar dates.
- Rejection of values and dates outside the Automation DATE range, NaN, and infinity.

## Validation

The changes are committed to `main`. The tests are Windows/amd64 build-tagged and require the Windows CI job; no local Windows test result is claimed. The previous workflow run (run 47521483620) reported both jobs as failed but exposed no job steps or downloadable logs through the GitHub API, so that infrastructure failure remains unresolved pending a fresh run.

## Next

- Confirm the new Windows/amd64 CI run compiles and passes.
- Continue native Automation coverage with VT_BYREF cells and SAFEARRAY ownership.
- Then connect native Invoke to the interpreter external-dispatch boundary with explicit COM interface lifetime and panic-safe resource cleanup.
