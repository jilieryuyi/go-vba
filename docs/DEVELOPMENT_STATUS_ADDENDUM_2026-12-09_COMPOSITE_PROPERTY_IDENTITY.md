# Development status — composite indexed-property identity

Date: 2026-12-09

## Change

Indexed Host and registered external property proxies derive shared alias identity from receiver, member, and evaluated index arguments. The previous implementation formatted cloned Variant values directly. Array and UDT cloning creates fresh cleanup bookkeeping, so logically equal composite index values could fail to compare as the same property location.

Added recursive canonical identity formatting for Array and UDT values, excluding ownership and cleanup metadata while preserving logical contents and array bounds. Object-valued index arguments conservatively return no identity rather than guessing from Go representation.

Added regression tests for equal/different array-valued indices and nested array-valued indices.

Commits: `3789528abfba5c2c2fbbb33d5aba53b6102b78cd`, `04fcc3407157ad69eca5acc9023795c417a2ac91`.

## Validation

Not executed locally. CI results pending; no compile, unit-test, or race-detector pass is claimed.
