# Passing a ParamArray value as one Variant argument

Added `TestParamArrayCanBePassedAsSingleVariantArrayArgument` as an end-to-end interpreter regression.

The outer function accepts two ordinary arguments through its ParamArray. It then passes the ParamArray variable itself to an inner function whose parameter is a normal ByVal Variant. The inner function indexes that Variant array and returns its first element. The test verifies the value across both procedure frames.

This case establishes the supported array-value transfer path without conflating it with expansion/repacking into another ParamArray. No broader forwarding rule is inferred from this test.

Commit:
- `6e427fb2` — cover ParamArray array forwarding to Variant.

GitHub Actions has not allocated a runner (`runner_id=0`, `steps=0`); no test execution result is claimed.
