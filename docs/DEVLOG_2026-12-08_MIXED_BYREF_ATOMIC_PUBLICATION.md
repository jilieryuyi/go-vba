# 2026-12-08 — Mixed owned/ordinary ByRef atomic publication

## Implementation

- Added `commitAutomationByRefTransactions` to publish concrete ordinary and owned ByRef cells under one coordinated boundary.
- The coordinator locks transaction objects, then both family commit mutexes in a fixed order, then all participating cells in stable identity order. It validates all captured versions and declared types before publishing either family.
- Publication is pointer/value assignment only. Old owned values and begin-time snapshots are released after all cell and global commit locks are released.
- Native DISPPARAMS sync now prepares and stages both families before coordinated publication. Ordinary transaction begin/stage failures roll back staged owned values and retain their cleanup obligations.
- A typed post-publication cleanup failure marks both internal cell families as already published and retains the owned transaction for cleanup retry.
- Added Windows regressions for mixed-family success and both conflict directions.

## Atomicity boundary

This coordinator covers in-process `AutomationReferenceCell` and `AutomationOwnedReferenceCell` instances. Custom `AutomationReference` implementations and caller-storage writeback callbacks remain external side effects executed after internal publication; no atomicity is claimed across arbitrary external callbacks.

## Commits

- 1c8c544efe0023c411cb335b18012a4298d5661c
- dba41869edf301bb068dfdf72ea9f5aef80badeb
- b4c74d3428a89ed03f6b0c45fe3c3234932b1444
- fa7e28c02f30096cb81ca2bb5e90202d486686ee
- 50e5b39131c4e6682689aca364f46c73c6dece40
- da7d4c5250158c8c4315e349ef7b93cea4b9db10

## Validation

Not executed. gofmt, Windows native tests, Linux full/race/vet remain pending a functioning runner.
