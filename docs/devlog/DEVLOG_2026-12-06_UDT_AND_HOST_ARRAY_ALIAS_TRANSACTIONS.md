# Nested UDT aliases and versioned Host array alias commit

This increment adds two focused runtime regressions.

The multidimensional nested UDT array alias test now includes an outer forwarding procedure, so the same nested field element is passed to two ByRef parameters and forwarded through three procedure frames. The terminal procedure mutates through both aliases; the caller verifies the shared final value.

A new versioned Host array test passes one Host reference to two ByRef array parameters. The VBA procedure performs ReDim Preserve through one parameter and then reads and writes through the other. Assertions cover one snapshot, one CAS, coherent bounds and metadata, updated argument snapshots, and the final element value.

Commits: 2c15aa00 and e900a07c. No local Go tests, gofmt, or vet were run. CI status must be checked from the latest commit's Actions runs.
