# 2026-12-05 — FUNCDESC calling metadata

## Change

- Extended the portable `Member` model and `FunctionDescriptor` importer with Automation calling convention, raw CALLCONV numeric code plus presence bit, raw FUNCFLAGS, optional-parameter count, and VTable offset plus presence bit.
- CALLCONV code is retained as int32 so adapters can preserve unknown/future enum values instead of forcing an incomplete string mapping. A semantic `CallingConvention` string is also available for known conventions.
- FUNCDESC's `cParamsOpt` is retained as int16; -1 is preserved as the Automation varargs sentinel. Structural validation rejects values below -1 and nonnegative counts greater than the declared parameter count.
- FUNCDESC's `oVft` is retained as signed int16, with a presence bit to distinguish an actual zero offset from absent metadata.
- FUNCFLAGS raw bits are retained. FHidden and FRestricted are also reflected into the convenience `Hidden` / `Restricted` member fields.
- Corrected an intermediate importer edit that had accidentally attempted to read FUNCFLAGS from TYPEATTR/TypeDescriptor; type-level Hidden/Restricted remain independently supplied by the type descriptor.
- Restored the Member struct declaration after a scripted replacement inadvertently removed it. This was caught during source inspection and corrected before the final docs update.

## Tests

- Added `TestImportLibraryPreservesFuncDescCallingAndFlagMetadata`: verifies semantic and raw CALLCONV, FUNCFLAGS, cParamsOpt=-1, oVft, hidden/restricted projections, and clone preservation.
- Added `TestValidateRejectsInvalidFuncDescOptionalParameterCount`: verifies invalid cParamsOpt rejection.

## Commits

- Member model: `1fbe820d`
- Import projection: `c1563cbc`
- Calling convention and vtable width corrections: `87bcb061`, `856246d4`
- FUNCFLAGS constants: `d11e0755`
- FUNCFLAGS convenience projection: `a69de5f0`
- Import metadata test: `49af2ad0`
- Optional parameter validation/test: `be8e889f`, `b9f84cfe`, `d8c2e260`
- Raw CALLCONV code: `63667ec2`, `4f955e93`, `7a738777`, `a99c5dfa`, `c5f8f3b8`
- Importer correction and Member declaration restoration: `4a978592`, `23599873`

## Verification

- Latest Actions run `47510665229` failed; its Go 1.23 job returned `steps=null` and `logs_url=null`. The runner response does not reveal whether gofmt/tests/vet ran. No passing test claim is made.
- Source was inspected through GitHub file reads, but no local Go toolchain/repository checkout was available to execute tests or gofmt in this session.

## Next

Add the remaining FUNCDESC parameter metadata (including parameter element flags and default-value encoding), then implement property accessor grouping with consistency checks across Get/Let/Set. Keep COM acquisition separate from the portable Type Library model.
