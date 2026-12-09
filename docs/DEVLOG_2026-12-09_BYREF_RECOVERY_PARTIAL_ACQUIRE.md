# Partial ByRef recovery lease acquisition cleanup

Date: 2026-12-09

Fixed a resource-ownership gap in both initial compensation registration and retry acquisition. An adapter may return a non-nil release callback together with an error when acquisition partially succeeds. Previously GoVBA discarded that callback, leaving the adapter's acquired resource unreachable and potentially leaked.

The interpreter now retains any returned cleanup callback even when the acquisition reports an error. The task remains failed with AcquireError diagnostics; a subsequent retry uses the retained lease, performs the Host restore, and releases the lease without acquiring a second time.

Added a regression asserting the intermediate held-lease state and final acquire/write/release counts of 1/1/1.
