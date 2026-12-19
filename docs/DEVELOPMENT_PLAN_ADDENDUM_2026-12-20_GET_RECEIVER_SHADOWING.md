# Development plan addendum — qualified Get receiver shadowing (2026-12-20)

- [x] Add a semantic regression where a module-level variable named `Storage` shadows the standard module `Storage` in a qualified Get target.
- [x] Use conflicting declared member types as a discriminator: `Storage.Payload` is a safe module-level Long, while the shadowing class instance's `Payload` is Object and must produce SEM031.
- [x] Assert exactly one forbidden-target diagnostic and preserve the Get target source span.
- [x] Keep the regression in `internal/semantic/project_test.go`; no new test file.
- [ ] Execute the focused semantic test and full Go suite; CI execution evidence is pending.
- [ ] Continue §5.4.5.12 with ambiguous qualified module/member names and property/default-member/late-bound target classification.

Test commit: `2e1951e2077abe2eafe0d65add5b8a22bb27a81c`.
Status: regression committed; test execution and CI result are not yet verified. Overall MS-VBAL protocol coverage remains unmeasured; 100% is the target.
