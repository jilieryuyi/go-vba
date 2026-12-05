# 2026-12-05 — Host-neutral Type Library import builder

## Change

- Added `ImportLibrary(LibraryDescriptor)`, a portable import boundary that converts host-supplied TYPEATTR/FUNCDESC/PARAMDESC/IMPLTYPEFLAGS projections into a validated, independent `typelib.Library` snapshot.
- Added descriptor types for libraries, types, functions, parameters, and implemented-type relationships. No Windows, COM, registry, or Office dependency was introduced.
- Preserved member names, invocation kinds, DISPIDs, return and parameter types, external library qualifiers, parameter direction/ByRef/optional/default/retval/LCID/ParamArray metadata, help strings, hidden/restricted flags, and constant values.
- Added `ImplementedInterface` to preserve each CoClass/interface relationship and its Default, Source, Restricted, and DefaultVTable flags. Interface inheritance relationships are retained as well; CoClass-only flags are structurally rejected on non-CoClass types.
- Import maps the default and source relationships into the existing compatibility fields while retaining the complete flag-bearing relationship list. Unknown IMPLTYPEFLAGS bits are rejected instead of silently discarded.
- Provider-aware validation now resolves every imported implemented-interface target and requires Interface or Dispatch. Structural validation checks duplicate relationships, multiple defaults, external reference declarations, and DefaultVTable consistency.
- Deep clone now copies implemented-interface descriptors and their optional external library identity pointers.

## Tests

- Import mapping for methods, DISPIDs, parameter flags, CoClass default/source interfaces, and implementation flags.
- External identity copy isolation across import and Library.Clone.
- Interface inheritance preservation.
- Provider-aware rejection of a record used as an implemented interface.
- Rejection of multiple default interfaces, undeclared external libraries, and unknown IMPLTYPEFLAGS bits.

## Commits

- Model representation: `9b0e0410a4c6503cfd1fdaaa9b4f0a710ad68ad0`
- Structural validation: `c4d0140f61d6a1f2f7fcd16c1054ea5614bf2f0c`
- Provider-aware interface validation: `8722b8c5969e8c00e721da3206cce4f42fa398d4`
- Import builder: `8a3bb246657d725394749fcd0237e64c30c0395f`
- Import tests: `24f2fe6051719866cc7fc4a2ad889f5b95493035`
- Interface inheritance support: `aae3cbe758b0dee04271f084c541bb4df4b291d9`
- Clone regression: `7384133a46b03e04b95b0e0168738ab3865fe46d`
- Inheritance/target regressions: `945e6605445b360f85edd7375b7b7db5dcd76adc`
- Unknown flags validation/test: `1f40894ccdd43d290f771197a086d335338a3f18`, `6d9b9a934977ca5284d9564ccd7f83d710b846a1`

## Verification

- Latest Actions run `47509448488` completed as failure; the job response had `steps=null` and `logs_url=null`. There is no evidence that formatting, `go test ./...`, or `go vet ./...` executed. Do not claim a passing test run or infer a source failure from this runner response.
- Local Go execution was not available in this workflow.

## Next

Add a true importer adapter contract for VARDESC variables/constants and type aliases, then cover FUNCDESC invocation kinds, parameter flags and retval projection more exhaustively. Add a small fixture-based round-trip suite so Windows COM acquisition can be implemented separately from this portable importer.
