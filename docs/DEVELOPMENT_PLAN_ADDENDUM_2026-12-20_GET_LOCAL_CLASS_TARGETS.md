# Development plan addendum — local Class instance Get targets (2026-12-20)

- [x] Add a semantic regression for Get targets on a same-project Class instance.
- [x] Cover a Public Object data member (must produce SEM031), a Public Long member (valid), and a Private Object member (must remain inaccessible/unresolved).
- [x] Assert diagnostic source spans and ensure data members are not misclassified as Property/non-variable targets.
- [x] Keep the cases in the existing `internal/semantic/project_test.go`; no new test file.
- [ ] Run the focused semantic suite and full `go test ./...`; no pass is claimed until a runner executes.
- [ ] Continue §5.4.5.12 audit for indexed/default-member and late-bound targets, using only classifications justified by static declaration binding.

Test commit: ee0ebc8cee91e335b48455eca7e4c407ebd3b480.
Status: regression committed; CI execution pending. This closes the same-project Class data-member counterpart to the referenced-Class matrix, not the full Get target grammar or overall MS-VBAL coverage.
