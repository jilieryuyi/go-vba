# Development status addendum — Option Compare across project references

Date: 2026-12-11

## Change

Added source-level integration tests for module-scoped comparison semantics across independent VBA project contexts:

- A consumer project with a Binary module calls a referenced library's Text module; the library's Like and equality expressions must use Text comparison.
- Repeated calls and subsequent consumer expressions verify that the referenced module's comparison option does not leak back into the caller.
- A three-project call chain (root → middle → leaf) verifies that the leaf's Text comparison applies only while executing the leaf procedure, then unwinds through the middle and root Binary module activations.
- Assertions verify that project-level default options remain unchanged and the shared project execution depth returns to zero.

No production code change was needed: project-qualified calls already invoke the target project's procedure activation, which selects the target module's options. These tests lock down that cross-context behavior.

## Commit

- `6c9c28057a160a5d295df4f9483bd95a53c22819` — project-reference comparison integration tests.

## Validation

Actions run `48635708144` failed for both Go and Windows jobs with `steps=null`, indicating failure before test steps were initialized. No local Go test execution is available in this session; no pass is claimed.
