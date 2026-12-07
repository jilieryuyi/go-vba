# 2026-12-08 — Named Optional omission syntax

## Change

The call parser now accepts an omitted value after a named-argument assignment, preserving the argument name and representing its value as an AST MissingExpression. This enables forms such as `CallTarget(first:=, second:=7)`.

The existing shared argument planner already maps named arguments case-insensitively, and the execution binder now routes MissingExpression slots through the Optional binder. Together these paths apply the declaration default for the omitted named parameter while binding later named values normally.

## Regression coverage

- Parser accepts a named omitted argument followed by another named argument.
- Parser accepts a terminal named omission.
- Interpreter integration verifies a named omitted Optional Long uses its default while a later named argument supplies another parameter.

## Verification

Commits are recorded. Do not infer passing tests from source inspection; CI runner execution remains the required verification.

- An additional integration regression verifies that an explicit named argument expression still runs once and is evaluated before omitted Optional slots are initialized.
