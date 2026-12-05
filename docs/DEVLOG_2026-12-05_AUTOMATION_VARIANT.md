# Development Log — Portable Automation VARIANT Conversion

## Implemented

Added `AutomationVARTYPE`, portable COM VARTYPE constants, and `AutomationValue`. Added conversion helpers:

- `VariantToAutomationValue`
- `AutomationValueToVariant`

Supported scalar values include Empty, Null, Missing, CVErr, Boolean, Byte, Integer, Long, LongLong, Single, Double, Currency, Decimal, Date, String/BSTR, and opaque Dispatch object references/Nothing.

Variant arrays are represented as `VT_ARRAY | VT_VARIANT` with flattened element payloads and the original inclusive dimension bounds. Array decoding validates that bounds and element count agree.

ByRef values are intentionally rejected by the value converter; they require an explicit reference adapter so caller storage identity and writeback semantics are not lost. VBA-only or ambiguous types such as UDT and LongPtr are rejected rather than silently coerced.

## Tests

Added scalar round-trip coverage, multidimensional array-bound preservation, malformed payload and ByRef rejection, and unsupported UDT rejection.

## Native adapter boundary

This is an owned, platform-neutral value representation, not a native VARIANT implementation. The Windows adapter still owns BSTR allocation/freeing, SAFEARRAY creation/access, VARIANT clear/copy, COM AddRef/Release, and ByRef reference wrappers.

## Next

Implement native Windows VARIANT conversion and Invoke, with explicit ownership rules and tests for resource cleanup on every failure path.
