# VARIANTARG buffer round-trip for Decimal SAFEARRAY values

Date: 2026-12-07

## Coverage gap

The native SAFEARRAY Decimal test exercised the builder and ElementWithScope
directly. The dispatch argument path is different: BuildNativeAutomationVariantArgBuffer
transfers a SAFEARRAY pointer into a contiguous VARIANTARG, and Invoke-result
decoding reads that pointer back through automationValueFromNativeVariantWithScope.

## Change

Added TestNativeAutomationVariantArgBufferDecimalSafeArrayRoundTrip to cover
the complete buffer boundary with a two-dimensional SAFEARRAY(VARIANT) whose
elements are VT_DECIMAL. The fixture includes a negative lower bound, a
single-element second dimension, a fractional Decimal, and the maximum
representable negative Decimal magnitude.

The test verifies the argument VARTYPE and non-NULL SAFEARRAY pointer, decodes
the same VARIANTARG, checks dimension order and bounds, and compares Decimal
values numerically rather than relying on formatting.

It also closes the shared resource scope twice. This exercises the required
cleanup ordering: temporary element VARIANTs are cleared before the owning
argument VARIANT destroys the transferred SAFEARRAY, and a successful second
Close performs no duplicate cleanup.

## Validation boundary

This is a Windows/amd64 native Automation regression. It has been committed
but must not be described as executed until a Windows Actions job actually
allocates a runner and exposes test steps/logs. The repository's recent
runner-allocation failures are not test results.
