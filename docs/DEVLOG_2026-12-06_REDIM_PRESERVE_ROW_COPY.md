# ReDim Preserve row-copy optimization

Reworked the Preserve migration path in the Variant array runtime. The previous implementation visited each source element, converted its flat storage offset into VBA subscripts, then recalculated the destination offset. Because Preserve validation already guarantees that only the final dimension's upper bound may change, the migration can operate on contiguous row segments instead.

The new algorithm calculates the old and new final-dimension lengths, iterates each prefix row, and deep-clones only the overlapping columns into the newly allocated array. This preserves existing defaults in newly grown cells and avoids aliasing mutable UDT, nested array, or Decimal payloads. It retains the existing validation rules and does not change the public API.

A regression covers multidimensional UDT rows, verifies that copied values do not alias the source after Preserve, and checks that newly added cells retain the declared element default.

Commits:
- `a95bacae` — contiguous row-copy implementation
- `b74d2d37` — multidimensional UDT isolation regression

CI status remains unverified: recent GitHub Actions runs fail before runner allocation (`runner_id=0`), so no test pass is claimed.
