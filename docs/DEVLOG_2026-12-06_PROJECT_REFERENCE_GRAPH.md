# Transitive project reference graph

## Change

- Added a host-neutral semantic graph snapshot for all loaded project references reachable from a root project.
- Preserved project identity as the graph key and reference aliases as edge metadata.
- Added deterministic depth-first cycle reporting, including self-references and transitive cycles.
- Kept cycle discovery separate from cycle policy: the graph reports cycles but does not reject projects, since host loading policy may permit mutually-referencing projects.
- Added tests for A → B → C → A, self-reference, acyclic diamond graphs, shared dependencies, duplicate aliases to one target, and nil roots.

## Validation

- Changes are committed to the repository; execution of Go tests must be confirmed by a functioning GitHub Actions runner or local Go toolchain.
