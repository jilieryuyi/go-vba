# Reject malformed procedure parameter declarations before binding — 2026-12-06

## Change

Hardened the shared source/Host argument planner against malformed parameter slices. It now validates every declaration entry before performing case-insensitive named lookup or allocating argument slots.

Previously, a nil parameter could be dereferenced by named-parameter lookup before the planner reached its later validation path. Positional calls could also defer detection until required-parameter preflight. Both paths now return a deterministic `ErrUnsupportedArgument` identifying the invalid declaration position and procedure.

## Regression coverage

- Source call with a named argument and a nil declaration entry.
- Host call with a positional argument and a nil declaration entry.

The tests assert the public error category rather than depending on panic text.

## Verification

Changes are committed to the default branch. No local Go execution is available in this environment; GitHub Actions must provide the actual runner and test logs before a passing test result is claimed.
