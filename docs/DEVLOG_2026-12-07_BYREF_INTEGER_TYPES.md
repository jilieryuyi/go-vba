# Native ByRef integer VARTYPE coverage

Date: 2026-12-07

## Implemented

Expanded native VT_BYREF scalar support to include VT_I1, VT_UI2, VT_UI4 and VT_UI8. The platform-neutral AutomationValue validator now enforces their exact Go payload widths, and the Windows adapter reads and writes their native little-endian storage without signedness loss.

## Regression coverage

Added Windows/amd64 round-trip cases using negative VT_I1 and high-bit unsigned values for VT_UI4 and VT_UI8. Each case builds a native ByRef cell, simulates the callee modifying its pointer target, synchronizes the result and verifies the typed value.

## Compatibility note

This extends the native COM boundary only; it does not conflate these VARTYPEs with VBA's narrower intrinsic Integer, Long, or Byte declarations. Type-library declarations remain authoritative for native argument widths.

The conversion into VBA Variant storage is also covered: VT_I1 maps to Integer, VT_UI2 to Long, VT_UI4 to LongLong, and VT_UI8 to Decimal so the complete unsigned range is preserved rather than overflowing a signed VBA integer subtype.

## VT_ERROR ByRef

Added native VT_ERROR ByRef support. SCODE values are marshalled through their exact 32-bit signed payload and round-trip without conversion to VT_I4. A Windows regression case covers a negative DISP_E_MEMBERNOTFOUND value.

## VT_DECIMAL ByRef

Added the 16-byte OLE DECIMAL ByRef cell layout (reserved/scale/sign/Hi32/Lo64), including exact rational conversion with the DECIMAL 96-bit magnitude and scale limits. The cell allocation is 16 bytes, distinct from the 24-byte VARIANT allocation. Windows regression tests cover the maximum 96-bit negative magnitude, layout bytes, round-trip decoding and rejection beyond 28 decimal places.

## VT_DECIMAL VARIANT overlay

Extended native VARIANTARG marshalling and decoding for VT_DECIMAL. DECIMAL overlays the first 16 bytes of VARIANT (including the VT_DECIMAL reserved word); it is not stored in the ordinary 8-byte union at offset 8. Regression coverage asserts the overlay header, sign/scale and numeric round trip.
