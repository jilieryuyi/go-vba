# Development status — Host receiver identity semantics

Date: 2026-12-09

## Change

Host member storage identity no longer relies on Go interface comparability. Comparable struct values compare by value and can represent distinct Host receiver instances; using them directly as alias keys could merge unrelated member storage.

The interpreter now uses a type-qualified pointer identity only for non-nil pointers to non-zero-sized values. Other receiver representations must provide the stable, unique `HostObjectIdentity()` contract. The contract documentation now explicitly includes value-backed and zero-sized adapters.

Added tests for equal comparable value receivers without explicit identity, repeated explicit identity, and distinct explicit identities.

Commits: `c7594b9ba3514e3ae4ef602bc23787cd38bd0bce`, `9b703a87ebe43169cf0fd25441a7fca40e50623d`, `81b215c4e180d191e0426145d92c209fadc4a67d`.

## Validation

Not executed locally. CI results pending; no compile, test, or race-detector pass is claimed.
