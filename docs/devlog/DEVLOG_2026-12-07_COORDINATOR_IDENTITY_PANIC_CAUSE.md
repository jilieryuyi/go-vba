

# Preserve Coordinator.Identity panic causes

Date: 2026-12-07

## Problem

Host transaction preflight recovers panics from Coordinator.Identity so a faulty adapter cannot crash the interpreter. The recovery path previously formatted every panic payload with %v, losing the original cause when the adapter panicked with an error value.

## Change

- Preserve error-valued panic causes with %w while retaining Coordinator.Identity context.
- Keep non-error panic payloads as contextual text.
- Add a regression test asserting errors.Is can identify the original cause through snapshotHostArgumentTransactions.

## Validation

The regression is committed. No local Go test, race, vet, or formatting result is claimed; CI must execute the suite before this change is considered verified.
