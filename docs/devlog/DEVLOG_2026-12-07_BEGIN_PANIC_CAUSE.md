# Preserve error causes from Host transaction Begin panics

Date: 2026-12-07

## Problem

The Host transaction coordinator boundary already recovered panics from `Begin` and converted them into invocation errors. However, the recovery path formatted every panic payload with `%v`. When an adapter deliberately panicked with an `error` value, the resulting invocation error lost the original cause and callers could not use `errors.Is` or `errors.As` to classify it.

## Change

- Preserve an error-valued panic payload with `%w` while retaining the operation context.
- Keep non-error panic payloads as contextual text.
- Add a regression test proving that a panic carrying a sentinel error remains discoverable with `errors.Is`, and that the coordinator's normal Begin implementation is not entered.

## Validation

The regression is committed. No local Go test, race, vet, or formatting result is claimed; CI must execute the test suite before this change is considered verified.
