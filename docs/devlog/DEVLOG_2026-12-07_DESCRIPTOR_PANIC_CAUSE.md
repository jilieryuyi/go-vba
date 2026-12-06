# Preserve transaction descriptor panic causes

Date: 2026-12-07

## Problem

The transaction descriptor capability is called during ByRef preflight. Its panic recovery preserved a typed HostArgumentCapabilityPanicError, but an error-valued panic was only stored as a payload and was not part of the Go error chain. As a result, callers could not use errors.Is to identify the adapter's original cause.

## Change

- Retain the typed HostArgumentCapabilityPanicError for capability diagnostics.
- Join the original cause when the panic payload implements error.
- Add a regression test covering both errors.Is for the original cause and errors.As for the typed capability panic.

## Validation

The code and regression test are committed. CI execution remains required; no local test result is claimed.
