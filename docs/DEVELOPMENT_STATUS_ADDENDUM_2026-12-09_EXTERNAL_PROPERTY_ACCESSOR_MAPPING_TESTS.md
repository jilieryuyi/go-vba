# Development status — external property accessor mapping regressions

Date: 2026-12-09

## Change

Added focused regression coverage for `externalPropertySetterIndexArguments`:

- Maps getter index arguments to setter index slots by visible declaration position, even when accessor parameter names differ.
- Excludes hidden LCID and retval parameters from the source-visible mapping.
- Preserves an omitted Optional getter argument as a Missing slot when the corresponding setter slot is Optional.
- Rejects an omitted getter slot when the corresponding setter slot is required.
- Rejects Property Get / Property Put ParamArray-shape drift before dispatch.

Test file: `internal/interpreter/external_property_accessor_mapping_test.go`.

Commit: `68c7713a27cc2c9ff985596fc0a440dbb62a18fe`.

## Validation

GitHub Actions run `48158813003` was queued at the time this status was recorded. Both the Go 1.23 test job and Windows native Automation job were queued; no test result is claimed. Local Go execution is unavailable in this session.
