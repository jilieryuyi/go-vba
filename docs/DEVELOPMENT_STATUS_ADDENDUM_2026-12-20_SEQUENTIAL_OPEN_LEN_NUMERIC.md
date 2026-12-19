# Development status — Sequential Open Len numeric coercion (2026-12-20)

- Added sequential-mode tests for Input, Output, and Append in the existing `internal/interpreter/builtin_file_io_test.go`.
- Midpoint-to-even conversion cases: 1.5 -> 2, 2.5 -> 2, 3.5 -> 4.
- Numeric string `"5"` converts to Integer 5.
- Nonnumeric string fails with VBA error 13; 32767.5 rounds to 32768 and fails Integer conversion with VBA overflow 6.
- Invalid conversions are asserted to occur before provider stream creation and file registration.
- Random mode retains its existing equivalent coverage; Binary is excluded because the Len clause is ignored there.
- Test commit: `23bd2521a82ff2e071043ba7d212476e35a1d876`.
- Test execution has not been confirmed; CI runners have remained queued in recent observations.
- Next: audit Open evaluation/validation precedence, including path, file number, mode/access/lock, and Len failures.
