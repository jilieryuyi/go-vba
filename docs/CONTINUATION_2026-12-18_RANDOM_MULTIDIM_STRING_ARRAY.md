# Random multidimensional dynamic String arrays — 2026-12-18

- Added a regression to the existing `internal/interpreter/vba_binary_codec_test.go`; no new test file was introduced.
- The case covers a 2-D dynamic String array with negative and non-zero lower bounds, empty and non-empty values, explicit per-dimension descriptor fields, row-major element order, and trailing Random-record padding.
- The change is test-only. It does not broaden the codec's claimed support beyond the currently implemented ASCII String subset.
- Validation is not claimed: the latest push workflow for the preceding HEAD (`9e838e7de2ede63f6193ba0a20ea3a0969c3d5f4`) failed before any job step ran. Both Linux and Windows jobs reported an empty runner name and no steps. The new commit must be validated on a functioning Go 1.23 runner.
- Next protocol audit: verify the dynamic-array descriptor against MS-VBAL §5.4.5.11–§5.4.5.12 and Office reference behavior; then continue UDT array payloads, record-length overflow/padding, and Get/Put coercion/error precedence. Do not infer conformance from round-trip tests alone.


## 2026-12-18 — Dynamic-array encoder rejection boundaries

- [x] Added negative coverage to the existing `vba_binary_codec_test.go` for array bounds outside the VBA Long range, unsupported Object elements, and element subtype/descriptor mismatches.
- [ ] Validation remains blocked until GitHub Actions assigns a functioning Go 1.23 runner. The prior workflow attempts failed before any job step ran; no test pass is claimed.
- [ ] Protocol follow-up: implement or explicitly scope UDT-contained dynamic arrays and a consumed-byte-aware dynamic-array decoder so sequential UDT members can be decoded without confusing payload bytes and Random record padding.
- Evidence: `8c185e168f08ac2b28e1473fc4e458d568412bdf`.


## 2026-12-18 — consumed-byte-aware dynamic-array decoder

- [x] Added an internal decoder variant returning exact consumed bytes; retained the existing API as a wrapper for Random record padding compatibility.
- [x] Added tests covering fixed-width numeric, length-prefixed String, and Variant element payloads followed by sentinel bytes.
- [ ] Verify the normative UDT / dynamic-array legality and field grammar before adding a UDT integration path. Do not infer UDT-contained dynamic-array support from runtime data structures.
- [ ] CI still needs a functioning runner; previous Actions failures had no runner assignment and no executed steps. No tests are reported as passing.
- Evidence: `4e795dc6c6cf398a243d7f78e7aa783c66199e70`, `b973d52969a0c3dd88005252edec21a399fcb7a0`.


## 2026-12-18 — Variant edge cases and confirmed UDT dynamic-array rule

- [x] Added tests for Empty/Null Variant elements in Random dynamic arrays and malformed nested VarType descriptors.
- [x] Normative MS-VBAL Put/Get text confirms dynamic array members are valid UDT payload members: UDT members are processed in declaration order without inter-member padding, and dynamic array members are prefixed by a 2 + 8 × rank descriptor.
- [ ] Next implementation: a declaration-order streaming UDT codec alongside the current fixed-offset codec. Preserve the current fixed layout contract; do not force variable-width members into static offsets.
- [ ] Add integrated UDT streaming tests and run Go/Windows Office validation when a runner is available.
- References: MS-VBAL Put Statement https://learn.microsoft.com/th-th/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca ; VBA Get/Put reference https://documentation.help/MS-VBA-Constants/vastmget.htm and https://documentation.help/MS-VBA-Constants/vastmput.htm.
- Test commit: `c3628f279163fd55fc28a98706ab670c92d2a2c4`.


## 2026-12-18 — descriptor validation boundary tests

- [x] Covered malformed dynamic-array rank/dimension descriptors, zero counts, and VBA Long upper-bound overflow.
- [x] Covered the maximum supported rank (60), including negative lower bounds and exact byte consumption.
- [ ] Continue with an independent declaration-order UDT streaming codec; the existing offset layout remains fixed-width by design.
- [ ] CI runners remain unavailable; tests have not been reported as executed.
- Protocol references: MS-VBAL Put <https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca>, VBA Put <https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement>, UDT declarations <https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/a5fe374b-eddf-4808-9e73-477914940dba>.
- Test commit: `3fe9ce8d6c84498984db93483d92294e0298b54b`.


## 2026-12-18 — initial UDT Random stream codec

- [x] Introduced a separate declaration-order stream layout; existing explicit-offset layout/API is untouched.
- [x] Initial Random subset supports scalar fields, variable-length String, Variant, and nested UDT members, with no inserted padding.
- [x] Decoder returns exact consumed bytes and preserves nested UDT declaration identity.
- [x] Added round-trip/wire-format and rejection tests to the existing UDT layout test file.
- [ ] Not yet implemented: UDT dynamic/fixed arrays in stream mode, Binary-mode codec, extended-length strings, and complete field/type coverage. Do not treat this subset as 100% protocol coverage.
- [ ] CI runner availability and local formatting/test execution remain to be confirmed.
- Implementation commits: `4e6fed8f9bd52fe240a763d1b1c32a5d0e774392`, `548192a68ec0fad99bab767b2cf0a864cfeab3ec`.


## 2026-12-18 — UDT dynamic-array stream support

- [x] UDT Random stream fields can now declare dynamic arrays with scalar, String, or Variant elements.
- [x] Dynamic array descriptor/payload handling delegates to the shared consumed-byte-aware codec.
- [x] Tests cover multidimensional non-zero/negative bounds, scalar/String/Variant elements, trailing member bytes, and malformed input.
- [ ] Not yet covered: fixed arrays in stream mode, nested UDT array elements, fixed-length String arrays, Binary UDT mode, and extended-length String descriptors.
- [ ] Runner availability still prevents CI execution; no pass is claimed.
- Commits: `00bf9b1d674aa488b6a99992974fbef264d5865e`, `02c422fa7ea78bb1ec50ba2c918eaeebe1da3763`, `38b49f9683f4c2097585bfe91d48c329ba85597c`, `87ed8d9d1c6d176c7144cd720fa5ba7bc6e8a8bb`.


## 2026-12-18 — fixed-array UDT stream coverage

- [x] UDT Random stream members can declare fixed arrays with explicit bounds.
- [x] Fixed arrays use no dynamic-array descriptor and consume their statically derived width.
- [x] Supports scalar elements and fixed-width ASCII String elements, retaining row-major element order and fixed String padding.
- [x] Tests added to the existing UDT layout test file for bounds, element values, padding, following member, and malformed/truncated input.
- [ ] Not yet supported: arrays of nested UDT stream layouts, dynamic arrays of UDT elements, Binary mode, extended-length strings.
- [ ] No CI pass claimed: Actions jobs are failing before runner allocation (zero steps).
- Commits: `73df0a8ef142fc5b609c0ace65212e8b2ca659d1`, `2b8024ccb0965eaf7d225baaa132998f89fba452`, `206fa418125c791581c4b6b00617c560317bc9a9`.


## 2026-12-18 — fixed arrays of nested UDT values

- [x] Fixed UDT stream arrays can now use an explicit nested VBAUDTStreamLayout as their element declaration.
- [x] Element serialization reuses declaration-order Random encoding, including variable-length child members; decoder advances by each child's exact consumed length.
- [x] Array dimensions and lower/upper bounds are retained, and every element is checked against the declared UDT identity.
- [x] Added TestVBAUDTStreamRandomRoundTripFixedNestedUDTArrayMembers and TestVBAUDTStreamRandomRejectsInvalidFixedNestedUDTArrayMembers to vba_udt_layout_test.go.
- [ ] Dynamic UDT arrays, Binary mode, extended-length strings, and full protocol conformance remain outstanding.
- Commits: 95b3faa41fd563826a7610333adaad7393856615, 5f60437a820f12cc3d465c021e010d1195f3ddad, ccbbb6f3e214b1d990192defff621ee34f09c802.


## 2026-12-18 — dynamic arrays of nested UDT values

- [x] Added ElementNested support for DynamicArray UDT members.
- [x] Dynamic arrays use the shared Random descriptor wire shape (rank, per-dimension count, lower bound); payload elements are encoded as sequential nested UDT records.
- [x] Decoder handles variable-length child fields, multidimensional bounds, and exact consumed-byte accounting.
- [x] Added TestVBAUDTStreamRandomRoundTripDynamicNestedUDTArrayMembers and TestVBAUDTStreamRandomRejectsInvalidDynamicNestedUDTArrayMembers in vba_udt_layout_test.go.
- [ ] Not yet implemented: Binary mode, extended-length strings, and complete protocol conformance.
- Commit: b4fe25b06c4f93fc898d84802568024215a271f9.


## 2026-12-18 — Binary-mode UDT member grammar

- [x] Added EncodeBinary / DecodeBinary to the declaration-order UDT stream codec.
- [x] MS-VBAL §5.4.5.11 defines Binary mode as inheriting Random member rules for UDTs; its exceptions for unprefixed variable Strings and descriptor-free arrays apply to top-level values, not members of a UDT.
- [x] Binary UDT member bytes therefore retain variable-String length prefixes, dynamic-array descriptors, and declaration-order contiguous member encoding; decoder reports exact consumed bytes and leaves following Binary data untouched.
- [x] Added Binary-vs-Random wire-equivalence and truncated-member descriptor tests to the existing vba_udt_layout_test.go.
- [ ] Remaining protocol gaps include extended-length String support, full ANSI/code-page behavior, and broader Put/Get type and error-precedence conformance.
- Protocol reference: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca


## 2026-12-18 — UDT fixed-array bound range validation

- [x] UDT stream fixed-array declarations now reject lower or upper bounds outside the signed VBA Long range, including scalar and nested-UDT fixed arrays through the shared validator.
- [x] Added lower/upper boundary regressions to the existing `vba_udt_layout_test.go`; no new test file was introduced.
- [ ] Execute focused and full Go tests on a functioning runner. The repository's recent Actions history had runner-allocation failures, so no test pass is claimed.


## 2026-12-18 — Binary variable-length String descriptor limit

- [x] Corrected `encodeVBAFileString`: the 16-bit Random-mode length limit is no longer applied to Binary-mode strings, which are emitted without a length prefix and use the destination's existing length when decoded.
- [x] Added a regression using a 65,527-byte string: Binary encode/decode round-trips it, while Random mode continues to reject values beyond the supported non-sentinel 16-bit descriptor range.
- [x] Kept the regression in the existing `vba_binary_codec_test.go` module test file.
- [ ] The MS-VBAL Put table documents `FF FF` for Random strings over 64 KB but does not describe a subsequent extended-length field in the available normative text. Do not invent an extension grammar; keep this distinct from the Binary-mode no-prefix rule until further normative evidence is found.
- Protocol reference: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca


## 2026-12-18 — Random String descriptor boundary regression

- [x] Added an explicit boundary test for the largest ordinary 16-bit Random String descriptor: 65,526 bytes must encode as `FE FF` (little-endian `0xFFFE`) and round-trip.
- [x] Added the adjacent 65,527-byte rejection case. The all-ones `0xFFFF` descriptor is reserved by the Put specification for the over-64-KB sentinel and must not be emitted as an ordinary length.
- [x] Kept the regression in the existing `vba_binary_codec_test.go`.
- [ ] The normative Put table specifies the `FF FF` sentinel for values over 64 KB but does not define an extended-length payload grammar. Decoding/encoding that extension remains unimplemented pending normative details; do not interpret the sentinel as an ordinary length.
- Protocol source: MS-VBAL §5.4.5.11, https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca


## 2026-12-18 — IEEE 754 scalar file-value coverage

- [x] Added focused Single/Double codec cases for positive and negative infinity, NaN, and negative zero.
- [x] Each case verifies encode/decode, the exact consumed byte count, and the IEEE-754 classification/sign property.
- [x] Kept all scalar codec regressions in the existing `vba_binary_codec_test.go`.
- Protocol basis: MS-VBAL data values define Single as IEEE 754 binary32 and Double as IEEE 754 binary64, including signed zeros, NaNs, and infinities: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/c86480b2-aef2-4488-b177-f55e13cc51f2
- [ ] CI execution still needs a functioning runner; no pass is claimed from queued or unallocated jobs.


## 2026-12-18 — IEEE 754 finite boundary coverage

- [x] Extended the existing floating-point file codec test with Single negative zero, smallest positive subnormal, and maximum finite value.
- [x] Added equivalent Double subnormal and maximum-finite checks.
- [x] These cases assert exact IEEE-754 bit properties after round-trip, in addition to the existing NaN and infinity classifications.
- [x] Kept the cases in the existing `vba_binary_codec_test.go`.


## 2026-12-18 — Boolean file representation strictness

- [x] Added table-driven decoding coverage for the two canonical Boolean encodings: `0000` (False) and `FFFF` (True).
- [x] Added rejection coverage for representative noncanonical 16-bit patterns, including low-bit, midpoint, and sign-boundary values.
- [x] Asserted the decoder consumes exactly the two-byte Boolean value when trailing bytes belong to the following field.
- [x] Kept the cases in the existing `vba_binary_codec_test.go`; no test file added.
- Reference: [MS-VBAL Put Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca) specifies `FFFF` for True and `0000` for False.


## 2026-12-18 — Exhaustive Boolean wire-value domain

- [x] Consolidated the overlapping Boolean decoder tests into the existing Boolean protocol test in `vba_binary_codec_test.go`.
- [x] Exhaustively tested all 65,536 possible 16-bit patterns: only `0x0000` and `0xFFFF` decode as False and True; every other pattern must fail without consuming bytes.
- [x] Kept the test in the existing binary codec test file; no new test file.
- Reference: MS-VBAL specifies Boolean file values as `FF FF` for True and `00 00` for False ([specification PDF, Get Statement](https://download.microsoft.com/download/0/a/6/0a6f7755-9af5-448b-907d-13985accf53e/%5Bms-vbal%5D.pdf#page=114)).


## 2026-12-18 — Currency and Date scalar wire boundaries

- [x] Added Currency tests for the full signed 64-bit boundary neighborhood (MinInt64, MinInt64+1, -1, 0, MaxInt64-1, MaxInt64), asserting exact little-endian wire bits and decoded values.
- [x] Added Date tests spanning the supported OLE Automation date range: year 0100 lower boundary, pre-epoch fractional date, OLE epoch, post-epoch fractional date, and year 9999 upper boundary.
- [x] Date checks assert the exact IEEE-754 OLE Automation serial stored on disk and a byte-identical encode/decode/re-encode round trip.
- [x] Tests remain grouped in `internal/interpreter/vba_binary_codec_test.go`.
- References: [MS-VBAL Data Values](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/c86480b2-aef2-4488-b177-f55e13cc51f2) and [Put Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca), which define Currency and Date file representations through MS-OAUT.


## 2026-12-18 — Reject invalid Date file serials

- [x] Added `TestVBAFileDateDecoderRejectsInvalidOADateSerials` in the existing scalar codec test file.
- [x] Verifies Date decoding rejects NaN, positive/negative infinity, a serial below the supported OLE Automation date range, and the exclusive upper bound.
- [x] This complements valid minimum/maximum civil-date and pre-/post-epoch round trips; no new test file was added.
- Reference: [MS-VBAL Data Values](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/c86480b2-aef2-4488-b177-f55e13cc51f2) defines Date as an eight-byte IEEE 754 value representing dates from year 100 through year 9999.


## 2026-12-18 — Correct the exclusive lower Date boundary test

- [x] Corrected the invalid-serial test to use `-657436.0`, strictly below the supported OLE Automation lower bound `-657435.0`.
- [x] The lower bound itself is valid (year 0100-01-01); the prior test accidentally classified the inclusive minimum as invalid. This correction prevents a false failure and preserves the actual inclusive/exclusive range contract.
- [x] Kept the correction in the existing `vba_binary_codec_test.go`.


## 2026-12-18 — fixed-length String members in declaration-order UDT streams

- [x] Added `FixedStringSize` and explicit `Encoding: "ASCII"` metadata for fixed-length String members in `VBAUDTStreamField`.
- [x] Random and Binary UDT stream codecs now write/read the declared byte width directly, space-pad shorter values, truncate overlong values per VBA fixed-String assignment semantics, preserve the next member boundary, and reject non-ASCII, truncated input records, or unsupported declarations.
- [x] Variable-length String members retain their existing length-prefixed representation when `FixedStringSize` is zero; fixed-length behavior is opt-in and does not change existing callers.
- [x] Added the regression cases to the existing `internal/interpreter/vba_udt_layout_test.go`; no new test file was added.
- [ ] Execute focused and full Go tests. GitHub Actions has repeatedly failed before allocating a runner (jobs report no runner name and zero steps), so no test pass is claimed.
- [ ] ANSI/code-page mappings remain explicitly unsupported beyond ASCII; extended-length Random String sentinel grammar remains unresolved in the available normative source.

- Protocol references: [VBA Type statement](https://learn.microsoft.com/en-us/office/vba/Language/Reference/user-interface-help/type-statement) and [String data type](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/string-data-type) document `String * length` UDT members and fixed-length assignment padding/truncation.


## 2026-12-18 — unify fixed-length String assignment across UDT layouts

- [x] Shared the fixed-length ASCII serializer between fixed-offset UDT fields, fixed String array elements, and declaration-order UDT stream members.
- [x] Overlong ASCII values are truncated to the declared width; shorter values are space-padded. Non-ASCII bytes remain rejected until a host ANSI code-page mapping is implemented.
- [x] Extended existing `vba_udt_layout_test.go` coverage for scalar and fixed-array truncation; no new test file added.
- [ ] Execute Go tests locally or on a functioning CI runner. Previous GitHub Actions failures occurred with zero runner allocation and zero test steps; results are not treated as code failures or passes.
- [ ] Protocol gap: MS-VBAL specifies `FFFF` as the Random String length marker above 64 KB but the accessible table does not define a follow-on length encoding. Keep this unresolved rather than inventing a wire format.


## 2026-12-18 — fixed-length String elements in dynamic UDT arrays

- [x] Extended the UDT stream dynamic-array metadata to represent `String*n` elements using `ElementSize` plus explicit `Encoding: "ASCII"`; variable-length String elements retain the existing per-element Random length descriptors.
- [x] Dynamic UDT array encoding writes the normal rank/bounds descriptor followed by fixed-width String payloads without per-element length descriptors; decoding uses the declared width and reports exact bytes consumed so subsequent UDT members remain aligned.
- [x] Added regression tests to the existing `vba_udt_layout_test.go` for negative lower bounds, truncation/padding, following-member alignment, and invalid width/encoding metadata.
- [ ] Full Go test execution remains pending a functioning GitHub Actions runner.
- Protocol references: [MS-VBAL variable type declarations](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/d27d3dae-ac46-4113-8927-c7f60d844dbf), [MS-VBAL declared types](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/aaee9b48-168f-4cfe-95d1-14c5cc427b69), and [MS-VBAL Put Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca).

- [x] Added malformed-payload coverage for truncated fixed-width String arrays and non-ASCII bytes/values; the decoder rejects insufficient aggregate payload before element decoding.

## 2026-12-18 — compose dynamic nested UDT arrays with fixed String members

- [x] Added a focused regression test in the existing UDT layout test file for a two-dimensional dynamic UDT array whose child records contain fixed-width `String * 4` members.
- [x] The test exercises fixed-string padding/truncation inside each nested record, preserves negative and non-zero array bounds, checks the following parent member boundary, and confirms Binary UDT encoding matches Random UDT member representation.
- [ ] Runtime/CI execution remains pending; this is protocol coverage added, not a claimed passing test run.

## 2026-12-18 — Variant subtypes inside UDT dynamic arrays

- [x] Added a regression test in the existing UDT layout test file for a dynamic `Variant()` member containing Empty, Null, Long, String, Boolean, Error, and Double values.
- [x] The test checks that subtype descriptors survive round-trip, array bounds are retained, and the following UDT member is decoded at the exact byte boundary with trailing bytes preserved.
- [ ] Runtime/CI execution remains pending; no passing test result is claimed.

## 2026-12-18 — malformed Variant descriptors in UDT dynamic arrays

- [x] Added integration-level malformed-payload cases to the existing UDT layout test file: truncated Variant descriptor, unknown descriptor, and reserved/unsupported descriptor inside a dynamic Variant array member.
- [x] Each case confirms decoding rejects the element metadata rather than consuming bytes belonging to the following UDT member.
- [ ] Runtime/CI execution remains pending; this is coverage added, not a passing test claim.

## 2026-12-18 — broaden Variant dynamic-array subtype round trips

- [x] Expanded the existing UDT Variant dynamic-array integration case with Integer, Single, Currency, and LongLong values in addition to Empty, Null, Long, String, Boolean, Error, and Double.
- [x] Kept the cases in `internal/interpreter/vba_udt_layout_test.go`; no additional test file was created.
- [ ] Execution remains pending until a runner is available.

## 2026-12-18 — Date and Decimal Variant array elements

- [x] Extended the existing UDT dynamic Variant-array round-trip matrix with Date and Decimal values, exercising their subtype descriptors and payload codecs in the containing UDT record.
- [x] Kept all related cases in the existing UDT layout test file.
- [ ] Runtime/CI verification pending.

## 2026-12-18 — Variant UDT array bounds and Binary parity

- [x] Corrected the expanded subtype matrix's declared bounds to contain all 13 elements (lower bound -3, upper bound 9); added an explicit test assertion so future subtype additions cannot silently exceed the test array bounds.
- [x] The same integration case now checks Binary-mode UDT encoding produces the same sequential member bytes as Random mode, matching the current UDT stream contract.
- [ ] CI execution is pending; the change has not yet been runtime-verified.


## 2026-12-18 — full-width Decimal coefficient wire coverage

- [x] Extended the existing Decimal wire-layout test matrix to cover the maximum unsigned 96-bit coefficient in both positive and negative forms.
- [x] Asserted the high 32-bit and low 64-bit coefficient words independently, along with the sign flag and exact decode round trip.
- [x] Kept the cases in `internal/interpreter/vba_binary_codec_test.go`; no new test file was added.
- [ ] Runtime verification remains pending. The preceding GitHub Actions run completed with failure before usable job logs/step details were available; do not treat this as a test assertion failure or a passing run.


## 2026-12-18 — exhaustive Decimal header and truncation rejection

- [x] Expanded `TestVBAFileDecimalDecoderRejectsInvalidMetadata` to test every incomplete payload length from 0 through 15 bytes.
- [x] Independently mutate both bytes of the 16-bit reserved field and verify each non-zero reserved byte is rejected.
- [x] Kept all cases in the existing `internal/interpreter/vba_binary_codec_test.go`; no new test file was added.
- [ ] Runtime verification remains pending. Earlier Actions jobs failed without useful step logs; no test pass is claimed.


## 2026-12-18 — exhaustive Decimal scale and sign metadata domains

- [x] Extended the existing Decimal malformed-metadata test to exercise all 256 possible Scale byte values; only 0 through 28 are accepted.
- [x] Exercised all 256 possible Sign byte values; only 0x00 and 0x80 are accepted.
- [x] Kept exhaustive metadata-domain checks in the existing `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Runtime/CI verification remains pending; no passing test result is claimed.


## 2026-12-18 — exhaustive Variant descriptor decoder domain

- [x] Added an integration-level exhaustive test that sends all 65,536 possible 16-bit descriptors through `decodeVBAFileVariant`.
- [x] Confirms every descriptor in the normative supported table decodes with a valid zero payload, and every other descriptor is rejected.
- [x] Kept the test in the existing `internal/interpreter/vba_variant_file_codec_test.go`; no new test file was added.
- [ ] Runtime/CI verification remains pending; no passing test result is claimed.


## 2026-12-18 — Variant Boolean and fixed-width payload rejection

- [x] Added exhaustive coverage of all 65,536 Boolean payload words through the Variant decoder; only canonical OLE Automation False (0x0000) and True (0xffff) are accepted.
- [x] Added every truncated prefix for each supported fixed-width Variant scalar payload, including Decimal's 16-byte body.
- [x] Kept both protocol tests in the existing `internal/interpreter/vba_variant_file_codec_test.go`.
- [ ] CI verification is pending; do not treat commit creation as a passing test run.


## 2026-12-18 — Variant String record length boundaries

- [x] Added Random-mode String length tests for empty, one-byte, maximum supported length, maximum-length truncation, over-limit length, and the `0xffff` extended-length sentinel.
- [x] Verified Random String decoding reports the exact record size and leaves following bytes for the next record.
- [x] Added Binary-mode String tests proving the pre-sized destination determines payload length and all shorter payloads are rejected.
- [x] Kept coverage in the existing Variant codec test file.
- [ ] Runtime/CI verification remains pending.


## 2026-12-18 — Currency and IEEE-754 scalar boundaries

- [x] Added Currency round-trip checks at signed 64-bit minimum/maximum and adjacent values, plus -1/0/1.
- [x] Added Double and Single decode coverage for positive/negative zero, positive/negative infinity, and quiet NaN encodings.
- [x] Verified signed-zero bits and infinity sign are retained; NaNs remain NaN after decoding.
- [x] Kept tests in the existing `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Runtime/CI verification remains pending.


## 2026-12-18 — OLE Automation Date negative fractions and endpoints

- [x] Added decoder checks for negative fractional serials (-1.25, -1.75, -0.75, -0.5), asserting the absolute-fraction time-of-day interpretation.
- [x] Added exact lower/upper civil-date endpoint checks for 0100-01-01 and 9999-12-31.
- [x] Kept these Date protocol cases in the existing `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Runtime/CI verification remains pending.


## 2026-12-18 — Dynamic nested UDT array descriptor exhaustion

- [x] Added every truncated prefix of a valid one-dimensional dynamic nested-UDT array record, covering all descriptor and child-payload byte boundaries.
- [x] Verified the valid record consumes exactly its descriptor plus nested UDT payload and preserves the declared lower/upper bounds.
- [x] Added signed VBA Long lower-bound endpoint decoding for MinInt32 and MaxInt32.
- [x] Kept the cases in the existing `internal/interpreter/vba_udt_layout_test.go` module test file.
- [ ] Runtime/CI verification remains pending.


## 2026-12-18 — Random String descriptor boundary inside UDT dynamic arrays

- [x] Added an integration regression to the existing `internal/interpreter/vba_udt_layout_test.go` for the maximum supported Random String length (65,526 bytes) inside a dynamic String array UDT member.
- [x] Verifies the per-element descriptor, exact record consumption, and alignment of the following UDT member; the adjacent 65,527-byte value is rejected rather than emitted with the reserved `0xFFFF` sentinel.
- [x] Kept the case in the existing UDT layout test file; no new test file was created.
- [ ] Runtime/CI verification remains pending a functioning runner; no passing test result is claimed.


## 2026-12-18 — UDT dynamic String array Binary/Random parity

- [x] Added an integration test proving Binary-mode UDT members use the same dynamic String array descriptor and payload representation as Random mode.
- [x] Exercises empty and non-empty String elements, non-zero lower bounds, exact decode consumption, trailing-record preservation, and every truncated input prefix.
- [x] Kept coverage in the existing `internal/interpreter/vba_udt_layout_test.go`; no new test file was created.
- [ ] Runtime/CI verification remains pending; no passing test result is claimed.


## 2026-12-18 — Variant Random subtype record boundaries

- [x] Added a table-driven Random-mode round-trip test for all 13 supported scalar Variant descriptors.
- [x] Verifies each descriptor byte value, decoded subtype, exact consumed length, and preservation of the next record marker.
- [x] Reuses the existing `internal/interpreter/vba_variant_file_codec_test.go`; no additional test file was created.
- [ ] CI remains unverified because the workflow jobs fail before publishing readable logs or diagnostic artifacts.

## 2026-12-18 — Random Variant dynamic-array subtype round trips

- [x] Expanded the existing mixed Variant dynamic-array round trip to cover all 13 supported scalar subtypes, including Decimal, Date, Currency, Boolean, and LongLong.
- [x] Retained a non-zero lower bound and exact per-element value equality checks after decoding.
- [x] Kept the coverage in the existing `internal/interpreter/vba_binary_codec_test.go`; no new test file was added.
- [ ] Runtime/CI verification remains pending; current GitHub Actions failures have no retrievable job logs or diagnostic artifacts.

## 2026-12-18 — UDT scalar Variant subtype integration

- [x] Added a table-driven UDT stream integration test for all 13 MS-VBAL scalar Variant file descriptors.
- [x] Verifies the exact two-byte descriptor, decoded subtype, exact payload value, record-consumption length, and preservation of following record bytes.
- [x] Kept the cases in the existing `internal/interpreter/vba_udt_layout_test.go`; no new test file was added.
- [ ] CI remains unavailable for diagnosis: recent Linux and Windows jobs terminate within seconds, publish no artifacts, and their job-log blobs return 404. No passing test result is claimed.

## 2026-12-18 — Variant truncation and empty-value record boundaries

- [x] Strengthened every fixed-width Variant truncation case to assert that malformed input consumes zero bytes.
- [x] Added Binary and Random checks proving Empty and Null consume exactly the two-byte descriptor and preserve the next record marker.
- [x] Kept all cases in the existing `internal/interpreter/vba_variant_file_codec_test.go`.
- [x] CI diagnosis: the latest GitHub Actions jobs report `runner_id: 0`, an empty runner name, and `steps: []`; both Linux and Windows jobs fail before a runner is assigned. This is a runner/Actions scheduling failure, not evidence of a Go test failure. Local test execution is still needed before claiming the changes pass.

## 2026-12-18 — fixed-size Variant arrays in UDT stream members

- [x] Extended the declaration-order UDT stream layout to accept fixed-size arrays whose declared element type is Variant (ElementKind: EmptyKind).
- [x] Each element is serialized with its own Random Put Variant descriptor; decoding consumes exactly the declared element count, allowing heterogeneous values and preserving the next UDT member boundary.
- [x] Binary UDT encoding/decoding inherits the same member grammar as Random mode.
- [x] Added mixed Empty/Long/String/Boolean round-trip, non-zero lower-bound, Binary/Random parity, every-truncated-prefix rejection, trailing-byte preservation, and invalid element-width metadata tests in the existing internal/interpreter/vba_udt_layout_test.go.
- [ ] CI/local execution remains pending; do not treat commit creation as a passing test result.
- Protocol basis: MS-VBAL §2.2 explicitly defines fixed-size arrays of Variant as valid declared types; §5.4.5.11 specifies that UDT members are written in declaration order and Variant values carry a two-byte type descriptor.
- References: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/aaee9b48-168f-4cfe-95d1-14c5cc427b69 and https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca

## 2026-12-18 — complete scalar subtype coverage in fixed Variant UDT arrays

- [x] Expanded fixed Variant array integration coverage to all 13 scalar Variant subtypes admitted by the MS-VBAL Put/Get descriptor table: Empty, Null, Integer, Long, Single, Double, Currency, Date, String, Error, Boolean, Decimal, and LongLong.
- [x] Verifies both Random and Binary UDT paths, exact decode consumption, heterogeneous element value equality, negative/non-zero lower bounds, and following-member alignment.
- [x] Reused internal/interpreter/vba_udt_layout_test.go; no new test file was created.
- [ ] CI/local execution remains pending; recent Actions runs fail before any runner is assigned, with no executed steps. No passing test result is claimed.
- Protocol reference: MS-VBAL §5.4.5.11 Variant Data File Type Descriptors and Binary File Data Formats tables; the Variant descriptor domain is limited to the 13 listed scalar kinds and rejects Object/UDT.
- Reference: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca


## 2026-12-18 — correction to fixed Variant array audit

- [x] Rechecked the complete MS-VBAL §2.2 declared-type table, including the separate row for fixed-size arrays whose declared element type is Variant: these are explicitly valid; values must be arrays with matching rank and bounds.
- [x] Reinstated fixed-size Variant array support in UDT stream members. The earlier conclusion that Variant fixed arrays were forbidden was incorrect because it considered only the homogeneous non-Variant array row.
- [x] Restored mixed-subtype and all-13-scalar-subtype integration coverage in the existing UDT layout test file.
- [ ] CI/local execution remains pending; Actions failures have not provided runner-assigned test steps, so no test pass is claimed.
- Protocol references: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/aaee9b48-168f-4cfe-95d1-14c5cc427b69 and https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca


## 2026-12-18 — Random Put/Get for resizable Variant arrays

- [x] Removed the explicit rejection of dynamic arrays whose declared element type is Variant. MS-VBAL §2.2 defines resizable arrays of Variant, and §5.4.5.11 defines the dynamic-array descriptor and per-Variant type descriptors.
- [x] Routed Random-mode Put through the existing dynamic-array codec, which writes rank/bounds metadata and independently encodes each Variant element.
- [x] Added an end-to-end source test in the existing `internal/interpreter/get_put_file_test.go`, covering heterogeneous Long/String/Boolean elements, negative lower bound, exact wire bytes, Erase/Get reconstruction, and record length.
- [ ] GitHub Actions validation pending; no test pass is claimed until a runner executes the job.
- Protocol references: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/aaee9b48-168f-4cfe-95d1-14c5cc427b69 and https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca

## 2026-12-18 — Binary Put for dynamic Variant arrays

- [x] Added a Binary-mode top-level Variant-array encoder: no array rank/bounds descriptor is emitted, while each element retains its two-byte Variant subtype descriptor.
- [x] Binary Variant String payloads follow MS-VBAL §5.4.5.11 and omit the two-byte string-length prefix.
- [x] Added exact-byte source coverage in the existing `internal/interpreter/get_put_file_test.go`.
- [ ] Binary Get for heterogeneous Variant arrays remains a follow-up: the current Get path sizes arrays from their destination elements and needs descriptor-driven streaming reads, particularly because Binary Variant Strings carry no length prefix.
- [ ] GitHub Actions validation pending.
- Protocol reference: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca

## 2026-12-18 — Binary Get for dynamic Variant arrays

- [x] Added descriptor-driven Binary Get for allocated dynamic Variant arrays.
- [x] The destination array's existing bounds determine element count; Binary stream has no dynamic-array bounds descriptor.
- [x] Each element's Variant descriptor selects its payload decoder. Binary String elements use the corresponding destination String length because the stream carries no String length prefix.
- [x] Added end-to-end heterogeneous Long/String/Boolean Put/Get coverage with a negative lower bound in the existing `internal/interpreter/get_put_file_test.go`.
- [ ] GitHub Actions validation pending. Binary String reads into Empty/non-String destination slots are rejected because no length can be inferred from the Binary stream.

### Binary dynamic Variant array Get validation

- [x] Added negative cases for unknown element descriptors, Binary String elements without a pre-sized destination, and truncated numeric payloads.
- [ ] Confirm these cases on a functioning CI runner; the previous workflow run failed without downloadable job logs.

## 2026-12-18 — Binary fixed and multidimensional Variant arrays

- [x] Generalized Binary Variant array handling to fixed-size arrays as well as dynamic arrays. Both omit the top-level array descriptor; each Variant element retains its own type descriptor.
- [x] Added fixed Variant array Put/Get round-trip coverage, including an unprefixed Binary String element.
- [x] Added multidimensional dynamic Variant array Put/Get coverage with non-zero and negative lower bounds.
- [ ] Random-mode fixed Variant arrays still require a separate audit: their array descriptor is omitted, but each element must retain Random-mode Variant encoding (including length-prefixed String payloads).

## Random fixed Variant arrays

- [x] Added per-element Variant descriptor encoding for fixed Variant arrays in Random mode.
- [x] Random String elements retain the two-byte byte-length prefix; Binary String elements remain unprefixed.
- [x] Added a fixed Variant array Random Put/Get round-trip test with mixed Long and String elements.
- [ ] Validate against a functioning CI runner; previous Actions failures have not exposed downloadable job logs.

## 2026-12-18 — exhaustive scalar subtype coverage for top-level Random Variant arrays

- [x] Added a consolidated round-trip regression for all 13 supported scalar Variant subtypes in one fixed-size top-level Variant array, including Empty, Null, Integer, Long, Single, Double, Currency, Date, String, Error, Boolean, Decimal, and LongLong.
- [x] The test uses negative lower bounds, checks the exact concatenation of all 13 per-element wire records, decoded element subtypes, and preserved bounds.
- [x] Reused `internal/interpreter/vba_binary_codec_test.go`; no new test file was created.
- [ ] Local and CI execution remain unverified; this commit is test coverage only and must not be reported as passing.
- Implementation/test commit: `917d3d606494292a55b81d41bcf397ff32f49a47`.

## 2026-12-18 — strengthen top-level Random Variant array conformance assertions

- [x] Upgraded the 13-subtype test from subtype-only checks to exact runtime Variant equality for every decoded element.
- [x] Added rejection checks for every truncated byte prefix of the complete Random Variant array stream.
- [x] Retained exact concatenated wire-byte assertions and negative-bound preservation in the existing `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Local/CI execution remains unverified; Actions jobs still fail before a runner executes Go tests.
- Test commit: `52addc6e0a665c774a2ec4c54e0e6b79db7c8c72`.

## 2026-12-18 — exhaustive scalar subtype coverage for top-level Binary Variant arrays

- [x] Added a consolidated Binary-mode round-trip regression for all 13 supported scalar Variant subtypes in one fixed-size top-level Variant array.
- [x] Verifies exact concatenated per-element wire bytes; the String payload is explicitly checked through the pre-sized destination contract because Binary Variant Strings have no length prefix.
- [x] Checks exact decoded Variant values, subtype identity, negative lower bounds, and rejection of every truncated byte prefix.
- [x] Reused `internal/interpreter/vba_binary_codec_test.go`; no additional test file was created.
- [ ] Local/CI execution remains unverified; latest Actions jobs fail before runner assignment, so no passing test result is claimed.
- Test commit: `b689d43297c0ce4659fb19d990e28bb920bbcaa2`.
