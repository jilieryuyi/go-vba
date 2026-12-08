# Property setter semantic validation hardening

## Implementation

- Added semantic diagnostics for invalid Property Let/Set final value parameter shapes:
  - `SEM026`: Optional final value parameter.
  - `SEM027`: ParamArray final value parameter.
  - `SEM028`: declared default on the final value parameter.
  - `SEM029`: ByVal array final value parameter.
- Kept ByRef array setter values valid.
- Hardened the Get/Let/Set value-type comparison against a nil final parameter. The malformed parameter is diagnosed as `SEM026` without dereferencing it during the subsequent Get-versus-Set type comparison.

## Regression tests

- Invalid Optional, ParamArray, defaulted, and ByVal-array setter values.
- Positive ByRef-array setter value.
- Nil setter value parameter paired with a Property Get, ensuring semantic analysis returns a diagnostic rather than panicking.

## Commits

- Feature: `37bf2e6dfc781028263c05d18f26453efdba4074`
- Nil guard: `45472d17a1704606acf7ad6ac6f51cefe643cf43`
- Regression tests: `7e2bc8324e0cfe2396a0953ce7b6a2c1560362d7`, `5fbf6c701f9509ed61c1836de958f58dc980a80d`, `332483340f8e2d0390e47a05326812233aabbca5`

## Validation

No local Go toolchain was available in this workflow. The first feature commit's GitHub Actions run failed before job steps were created (both Linux and Windows jobs had null step lists and no logs URL). A retry was requested; the latest follow-up commits did not yet have workflow runs when checked. No passing test result is claimed.
