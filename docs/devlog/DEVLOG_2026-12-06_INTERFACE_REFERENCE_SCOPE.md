# External interface reference scope and CoClass flag validation

## Correctness fixes

- An unqualified `TypeReference` now resolves only inside the Type Library that declares the reference. It can no longer bind accidentally to a same-named interface elsewhere in a multi-library registration batch.
- Qualified references continue to require an explicit matching entry in `Library.References` and a target library in the same atomic registration batch.
- CoClass registration rejects more than one `ImplementedInterfaces.Default` flag, a source interface marked as default, and a default target whose type is itself marked as a source interface.
- Removed the unused batch-wide type-identity index from this registration path.

## Regression coverage

- A batch containing a foreign interface and an unqualified reference to that interface from another library is rejected.
- The failed batch publishes neither the declaring object type nor the foreign interface.
- CoClasses with multiple default flags or a source/default contradiction are rejected atomically.

## Commits

- Local-only unqualified reference resolution: `6b64bf65`
- Unqualified cross-library regression: `c647706c`
- CoClass default flag validation: `ad631926`
- Contradictory default flag regressions: `142308ac`

## Verification

No local Go test/gofmt/vet result or completed CI run is confirmed for this change.
