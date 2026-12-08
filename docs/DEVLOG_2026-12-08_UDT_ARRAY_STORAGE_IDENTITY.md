# Development log — UDT array storage identity in array transactions

Date: 2026-12-08

## Problem

ReDim and Erase previously detected duplicate targets by comparing the address of the resolved *variable cell. Identifier targets resolve to stable cells, but UDT fields and array elements are proxy cells reconstructed for each l-value resolution. Two syntactically repeated references to the same UDT array field could therefore produce different proxy pointers and evade duplicate-target rejection.

## Implementation

- Added a comparable storage-path identity for proxy variables. A path is rooted in a stable parent cell identity and extended by a normalized UDT field name or concrete array index tuple.
- Propagated that identity through UDT field and array-element l-value construction.
- Changed both multi-target ReDim and Erase duplicate checks to compare storage identity rather than proxy allocation identity.
- Added TestArrayTransactionsDetectRepeatedUDTArrayFieldStorage, covering repeated UDT array-field targets in both operations and asserting the original bounds and element remain unchanged.

## Scope and limitations

This closes duplicate detection for root variable cells and proxy paths built from UDT fields/array elements. Host member and indexed Host-property identity still need a separate stable identity contract; this change does not claim to solve every possible aliasing form.

## Validation

- Source and regression test committed to main.
- GitHub Actions run 48039121971 for the regression commit failed before runner allocation; both Linux and Windows jobs expose steps=null and logs_url=null.
- No Go compile, gofmt, or test execution result is available. Validation remains pending.
