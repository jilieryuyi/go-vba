# ReDim Preserve typed assignment safeguards

A post-optimization code review identified an important semantic requirement: the former Preserve migration used `SetArrayAt`, which applied the destination element declaration's coercion and identity validation. A raw contiguous copy would skip those checks and could allow malformed host-provided values or foreign UDT/Enum declarations into a typed array.

The row-copy implementation now passes each overlapping source element through `coerceDeclaredValue` using the destination array's declared default. This preserves scalar conversion, recursive nested-array coercion, and declaration identity checks while still avoiding multidimensional index translation on the normal path. The declared default is cloned once per operation rather than once per element.

The existing nested typed-array Preserve tests cover successful conversion and rejection of invalid nested values. The earlier UDT isolation regression continues to cover independent copied storage.

Commits:
- `0a0ffa04` — restore typed assignment validation in row copy
- `856d67c3` — reuse the declared default for the copy operation

CI remains blocked before runner allocation (`runner_id=0`); no successful test run is claimed.
