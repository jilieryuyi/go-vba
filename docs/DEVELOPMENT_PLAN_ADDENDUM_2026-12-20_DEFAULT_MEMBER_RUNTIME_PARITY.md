# Default-member runtime registration parity — 2026-12-20

## MS-VBAL requirement

A class default member identified by `VB_UserMemId = 0` must resolve to one public `Property Get` or `Function`. A `Sub` or a setter-only property is not a valid value-producing default member. This runtime registration rule must agree with semantic metadata collection in `internal/semantic/default_members.go`.

Reference: MS-VBAL §5.6.3 Member Resolution and the default-member expression evaluation rules in §5.6.2.

## Changes

- [x] Updated `internal/interpreter/resolveClassDefaultMember` to stop accepting `SubProcedure` as a default member candidate.
- [x] Count eligible public `FunctionProcedure` and `PropertyGetProcedure` declarations instead of accepting the first match.
- [x] Reject zero eligible candidates and ambiguous multiple eligible candidates, matching semantic metadata discovery.
- [x] Added cases to the existing `internal/interpreter/class_runtime_test.go` for a valid public Function, a public Sub-only member, a public Sub combined with a private Property Get, and multiple public getter/function candidates.
- [x] Kept runtime default-member tests in the existing class runtime test file; no new test file.
- [ ] Run focused class runtime tests and `go test ./...`.
- [ ] Inspect Linux Go 1.23 and Windows native Automation CI jobs and repair any actionable failures. Recent Actions runs are queued without runner allocation, so no pass is claimed.

## Status

Runtime default-member eligibility is now aligned with semantic discovery for callable kind and candidate uniqueness. Full test execution remains pending. This is incremental evidence for MS-VBAL §§5.6.2–5.6.3, not a claim of complete protocol coverage; the 100% target remains open.
