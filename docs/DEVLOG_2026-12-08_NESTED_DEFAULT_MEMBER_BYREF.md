# Development log — nested receiver default-member ByRef capture

Date: 2026-12-08

## Change

Extended default-member ByRef argument capture for a nested indexed member receiver such as `root.Child.Item(2)`.

Previously, the l-value preflight for a CallExpression whose callee was a MemberExpression only inspected a simple identifier receiver. A nested member receiver fell through to ordinary expression evaluation and was passed as a value snapshot, even though the full expression was assignable.

The interpreter now resolves the complete nested indexed call as an l-value once, retains its property/array cell as the ByRef reference, and reads its value from that cell. This reuses the existing l-value resolver so intermediate getters and index expressions are not separately re-evaluated.

The existing aliased class indexed-property default-member test now routes through a counting Host receiver (`root.Child`). It asserts:

- the same nested indexed property supplied twice exposes one stable reference identity;
- a different index remains a distinct storage identity;
- writes through both aliases reach the underlying Property Let storage;
- the nested `Child` getter runs once for each explicit receiver occurrence, including initialization and final verification.

## Commits

- Runtime: `3eb0826246f14e79b38f8f200fa875934d8de228`.
- Regression: `80f7ff6113f36f2dc43c6b1bf6bc4db238e0f0ae`.

## Validation

Not executed locally. Actions run #16899 (ID `48094834516`) for the regression commit completed as failure. Earlier runs repeatedly failed before exposing any job steps/logs; inspect the latest job metadata before treating this as a source-level failure. Do not claim gofmt, compilation, focused/full tests, race, vet, or Windows Automation passed.

## Next

1. Inspect the exact Actions job failure metadata and obtain a runner with usable logs.
2. Add failure-path coverage for nested ByRef capture and Host invocation errors.
3. Continue reference identity through UDT array elements and nested property receivers; retain exactly-once evaluation guarantees.
4. Resume combined WAL + manifest + receipt recovery reconstruction.

Office integration remains deferred to the Host Adapter for the existing Go Office kernel.
