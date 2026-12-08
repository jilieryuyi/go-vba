# Development status — canonical bound property arguments

Date: 2026-12-09

## Change

External indexed-property proxy identities previously encoded source argument names and source order. Equivalent COM calls using positional arguments, named arguments, or reordered named arguments could therefore produce different identities.

When a bound Type Library member is available, identity now uses the existing semantic argument binder and serializes visible parameter slots in declaration order. It preserves Missing/Optional distinctions and ParamArray ordering, and excludes hidden LCID/retval slots. Unbound Host properties retain source-level argument identity because no declared signature is available.

Regression tests cover positional/named equivalence, reordered named arguments, and omitted Optional arguments.

Commits: `a38bd5635327a3087667e83274fbbd8f4984c344`, `4628485e6406dd32fd30d5134fb9fcb8a52f8d4d`.

## Validation

Not executed locally. CI results pending; no compile, unit-test, or race-detector pass is claimed.
