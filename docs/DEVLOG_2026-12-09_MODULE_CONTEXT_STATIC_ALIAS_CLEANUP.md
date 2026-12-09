# Devlog — module and context Static alias consistency

Date: 2026-12-09

## Change

Added two regression tests for one Environment shared by a module's procedure-Static registry and the EvaluationContext standalone-procedure Static registry.

- Immediate successful reset removes aliases from both registries and releases the Environment once.
- A transient cleanup failure retains both aliases; retrying through the module registry closes the Environment once and removes both aliases.

The tests lock down the cross-registry contract already implemented by removeStaticEnvironmentAliases. They do not change runtime behavior.

## Verification

Committed but not executed locally. GitHub Actions currently fails before runner allocation (empty runner name and no executed steps), so compilation, focused tests, full tests, vet, and race checks remain unverified.
