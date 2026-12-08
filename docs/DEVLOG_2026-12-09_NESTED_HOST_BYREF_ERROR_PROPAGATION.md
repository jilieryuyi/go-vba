# Nested Host ByRef error propagation

Date: 2026-12-09

## Change

Added `internal/interpreter/host_member_nested_byref_error_test.go` with a parsed VBA regression in which an intermediate VBA procedure forwards two ByRef parameters to a Host default-member invocation.

The Host callback publishes the first ByRef mutation and then returns a mapped Automation error. The outer caller owns an `On Error GoTo` handler, captures the full Err metadata, and resumes with `Resume Next`.

The regression checks:

- The intermediate procedure does not swallow or replace the Host error.
- The outer caller's handler receives Number, Description, Source, HelpFile, and HelpContext.
- The first completed ByRef mutation remains visible.
- The later argument remains unchanged by the failed Host callback, then is modified by the statement after `Resume Next`.
- The error handler is no longer active after continuation.
- Evaluation context and Host-owned object references are closed.

## Scope

This is focused regression coverage for a nested procedure boundary and the existing Host default-member ByRef bridge. It does not claim full VBA compatibility or alter production runtime behavior.

## Validation

Test commit: `54c84245433014c2cd3306228999c087b37e0322`.

A successful Go 1.23 runner execution is still required. Do not infer test success from the commit itself.
