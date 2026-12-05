# ParamArray composite-value regression coverage

Extended the ParamArray runtime regression suite to cover composite values beyond nested arrays:

- A UDT stored inside an array is copied recursively when the array is packed into ParamArray; mutating the packed UDT does not alter the source UDT.
- UDT declaration name and stable identity survive the copy.
- Enum name and declaration identity survive packing.

The tests exercise the public runtime value API and deliberately distinguish language-owned values from host objects: UDT/array payloads are value data, while Object Variants retain the same host reference.

Validation note: these are regression tests committed to the default branch. They should not be described as passing until the corresponding GitHub Actions run completes successfully.
