# Multidimensional nested UDT field mixed ByRef/ByVal

Added an end-to-end regression for a nested UDT field reached through a two-dimensional fixed UDT array. The array uses bounds `1 To 1` and `-1 To 0`; the same field is supplied to two ByRef parameters and one ByVal parameter, then forwarded through an intermediate procedure frame.

The expected result distinguishes the two storage contracts: both ByRef aliases observe each other's writes and leave the caller's field at 8, while the ByVal snapshot is isolated and records 103. This complements the existing one-dimensional mixed-passing test and the multidimensional duplicate-ByRef alias test.

Test: `TestMultidimensionalUDTArrayNestedFieldMixedByRefAndByVal`.

Commit: `678f9b8f`. No local Go test execution was performed; CI verification remains pending.
