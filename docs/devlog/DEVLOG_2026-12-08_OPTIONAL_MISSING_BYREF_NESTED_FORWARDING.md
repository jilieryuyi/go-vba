# Optional Variant Missing storage through nested ByRef forwarding

- Added `internal/interpreter/procedure_optional_variant_missing_byref_forwarding_test.go`.
- Covers both positional omission and named omission for an `Optional Variant` ByRef parameter with no declared default.
- The omitted parameter begins as Missing, is forwarded into a required ByRef parameter, and is mutated in the nested procedure. The test verifies that the local slot changes from Missing to 42 while the unrelated caller variable remains 30.
- The same procedure is then called with an explicit caller variable; that path must retain ordinary ByRef aliasing and update the caller variable to 42.
- A separate probe verifies that a newly omitted Optional Variant remains observable through `IsMissing`, and the test checks procedure-frame restoration.
- This is regression coverage only; no runtime implementation changed.
- Validation is not confirmed. GitHub Actions jobs for the current branch have been failing before runner allocation with empty step lists, so the new test has not been compiled or executed in CI.
