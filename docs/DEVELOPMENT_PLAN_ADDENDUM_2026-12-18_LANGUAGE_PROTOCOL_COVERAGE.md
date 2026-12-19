# Language protocol coverage plan update — 2026-12-18

## Baseline and accounting

- Repository: `jilieryuyi/go-vba`; development branch: `main`.
- Baseline HEAD reviewed before this increment: `1e103c192cf1dc7ad4707aa8fb4feececd6f14da` (`docs: track partial Put stream state semantics`). Subsequent implementation commits are recorded below.
- The existing `docs/DEVELOPMENT_PLAN.md` contains 4,356 registered checkbox tasks: 2,722 complete (62.49%). This is a task-delivery ratio only. It is **not** VBA language-protocol coverage or Office compatibility.
- The protocol-coverage target remains 100%. No overall protocol percentage is claimed until every applicable normative clause is mapped to an implementation, tests, and validation evidence.
- Test ownership rule: extend the existing module test file; do not create another file when the same module already has a test file.

## Completed in this update

- [x] Reviewed the latest `main` commits through `1e103c19` before starting this increment.
- [x] Confirmed the recent Binary/Random array work includes dynamic Variant arrays and fixed Variant arrays, with their tests consolidated in `internal/interpreter/vba_binary_codec_test.go`.
- [x] Audited the MS-VBAL §5.4.5.11 Put table for Random variable-length Strings: ordinary lengths use a two-byte descriptor; values over 64 KB use the reserved `FF FF` marker. The normative text reviewed does not define a subsequent extended-length payload grammar. Keep the sentinel distinct from an ordinary 65,535-byte length; do not invent an extension format.
- [x] Confirmed the specification describes external file character encoding as host-defined, while Put's String representation is ANSI form. Therefore a universal hard-coded Windows code page would be an unsupported compatibility assumption.
- [x] Inspected Actions push run #24337 (`50261922723`): both Go 1.23 Linux test and Windows native Automation jobs concluded failure with `steps: null` and no job logs. This is runner/CI evidence only; it is neither a source-level test failure nor a passing test result.

## Active development plan

| ID | Work item | Priority | Status | Completion evidence |
|---|---|---:|---|---|
| LP-01 | Build a clause-by-clause MS-VBAL coverage matrix, separating implemented, partially implemented, unsupported, and unverified clauses. | P0 | In progress | Matrix must cite normative clause, implementation entry point, tests, and validation state. |
| LP-02 | Add an explicit host-configured ANSI/code-page conversion policy for variable Strings, fixed Strings, arrays, and UDT fields. Preserve ASCII as the code-page-independent subset; never silently guess a code page. | P0 | In progress | Added EvaluationContext.SetFileTextCodec and opt-in VBAWindows1250FileTextCodec, VBAWindows1251FileTextCodec, and VBAWindows1252FileTextCodec; threaded codec through actual Put/Get scalar String, Variant String, homogeneous arrays, dynamic arrays, fixed-layout UDTs, and their nested/array fields. Added codec-aware VBAUDTStreamLayout Random/Binary APIs for variable/fixed Strings, fixed/dynamic String arrays, Variant arrays, and nested UDT arrays. Remaining: host ACP detection/injection policy, additional code pages (including multibyte encodings), context integration for sequential stream layouts, reference-runtime validation, and full executed test evidence. |
| LP-03 | Complete Put/Get type and shape coverage: fixed/dynamic arrays, Variant descriptors, UDT declaration-order members, and all legal combinations. | P0 | In progress | Wire-format tests and negative cases remain grouped in existing binary-codec and UDT-layout test files. |
| LP-04 | Resolve Random String `FF FF` extended-length semantics only if normative or reference-runtime evidence defines the bytes following the sentinel. | P1 | Audited; implementation deferred | Current decoder rejects the sentinel instead of misreading it as an ordinary length. Revisit when evidence exists. |
| LP-05 | Audit and implement record-length bounds, padding, file-pointer movement, Get/Put coercion, and error-code precedence (including error 59 and file-number errors). | P0 | In progress | Table-driven boundary and precedence tests in the existing file-I/O module test file. |
| LP-06 | Expand protocol tests across UDT field types, nested UDTs, array element kinds, String encoding, malformed descriptors, truncation, and exact consumed-byte accounting. | P0 | In progress | No new test files for already-tested modules. |
| LP-07 | Obtain actionable Linux and Windows runner execution for focused tests, `go test ./...`, race, vet, formatting, and native Automation. | P1 | CI infrastructure degraded; non-blocking | A job counts as validation only when executable steps and outcomes are available. Continue development despite runner-allocation failures. |
| LP-08 | Audit the MS-VBAL revision 3.0 major-change list against existing implementations/tests, then close each affected clause and record revision-specific evidence. | P0 | In progress | Revision 3.0 change tracking identifies Print, numeric Let-coercion, and relational comparison changes; each requires a focused conformance audit. |

## Execution order and exit criteria

1. Finish the host-configurable ANSI/code-page design and wire it through every file-string serialization path (LP-02). Reject unrepresentable input deterministically; preserve existing ASCII behavior.
2. In parallel, continue the Put/Get protocol matrix and implement the next complete type/shape combination (LP-03, LP-06), keeping tests in the existing module files.
3. Close record-length and error-precedence gaps (LP-05), including boundary behavior and state/file-pointer preservation after failure.
4. Keep LP-04 explicitly deferred until the `FF FF` continuation grammar is supported by authoritative evidence.
5. Recalculate task-delivery accounting after plan edits, but report protocol coverage separately and only from the clause matrix.

A task is complete only when implementation, same-module regression tests, normative mapping, and available execution evidence are recorded. Adding a test without executing it is recorded as implemented/unverified, never as test-passing.

## 2026-12-18 implementation increment — codec wired through Put/Get

- [x] Add a context-scoped codec with `SetFileTextCodec`; nil codecs are rejected and reads use a synchronized snapshot.
- [x] Route actual `Put`/`Get` String values through the configured codec for Binary and Random modes.
- [x] Route scalar Variant String descriptors and Variant arrays through the configured codec.
- [x] Route homogeneous String arrays and Random dynamic String arrays through the configured codec.
- [x] Add `VBAUDTLayout.EncodeWithCodec` / `DecodeWithCodec`; fixed String metadata now distinguishes `Encoding: "ASCII"` (invariant codec) from `Encoding: "ANSI"` (context-selected host codec), including fixed String arrays, nested UDTs, and nested UDT arrays.
- [x] Route top-level UDT values, fixed UDT arrays, and dynamic UDT arrays in `Put`/`Get` through the context codec while preserving existing declaration-identity merge behavior.
- [x] Measure Binary String destination widths and consumed String payloads in UTF-16 code units, consistent with VBA String length semantics and the single-byte file encoding contract.
- [x] Add regressions to existing `vba_udt_layout_test.go`, `vba_binary_codec_test.go`, and `get_put_file_test.go`; includes actual Binary/Random scalar String, Variant String, String array, and UDT Put/Get paths. No new test files.
- [x] Add an explicit Windows-1252 codec adapter with strict unmappable-character and undefined-byte rejection; it is opt-in and never auto-selected.
- [ ] Add/validate adapters for other host-selected code pages and define the platform host's active-ACP discovery/injection policy; never assume Windows-1252 globally.
- [ ] Run focused and full Go tests on a functioning runner; no successful execution evidence is available yet.

## 2026-12-18 implementation increment — sequential UDT stream codec policy

- [x] Added `EncodeRandomWithCodec` / `DecodeRandomWithCodec` to `VBAUDTStreamLayout`; existing methods preserve the ASCII default.
- [x] Added `EncodeBinaryWithCodec` / `DecodeBinaryWithCodec` and kept Binary member representation aligned with the Random UDT member grammar.
- [x] Accept explicit `Encoding: "ANSI"` for fixed-length String members, fixed String array elements, and fixed-width dynamic String array elements; `ASCII` remains code-page invariant.
- [x] Propagate the codec through variable Strings, fixed Strings, Variant descriptors/arrays, fixed and dynamic String arrays, nested UDT members, fixed nested UDT arrays, and dynamic nested UDT arrays.
- [x] Extend the existing `vba_udt_layout_test.go` with host-codepage round-trip tests for fixed/variable Strings, fixed/dynamic String arrays, Binary/Random APIs, and nested UDTs/arrays.
- [ ] Connect the sequential stream layout API to the evaluation-context file I/O entry points if/when that layout becomes the selected runtime UDT representation; currently context Put/Get uses registered fixed-offset `VBAUDTLayout`.
- [ ] Validate all new paths on an executable Go runner and against a VBA-compatible reference runtime.

## 2026-12-18 implementation increment — ANSI UDT array Put/Get coverage

- [x] Add end-to-end Binary and Random Put/Get tests for fixed UDT arrays containing ANSI fixed-length String fields.
- [x] Add end-to-end Random Put/Get coverage for dynamic UDT arrays containing ANSI fixed-length String fields, including descriptor bounds and byte-level payload checks.
- [x] Keep both additions in the existing `get_put_file_test.go` module test file.
- [ ] Execute the interpreter test suite on a functioning Go runner; push run #24398 (`50265529293`) is queued for Go tests, while Windows native Automation completed as failed with no steps/logs. No test pass is claimed.

## 2026-12-18 implementation increment — Windows-1251 host code page

- [x] Add an explicit opt-in `VBAWindows1251FileTextCodec`; it is never selected from locale or OS defaults.
- [x] Cover all 256 byte values, including rejection of undefined byte `0x98`, and representative Cyrillic, punctuation, Euro, and non-breaking-space mappings.
- [x] Keep codec tests in the existing `vba_binary_codec_test.go` module test file.
- [ ] Execute the full interpreter test suite and validate the mapping against a reference code-page implementation/runtime.

## Validation log

- 2026-12-18: push runs #24400 (`50265718947`), #24401 (`50265739271`), and #24402 (`50265763998`) report both Go and Windows native Automation jobs failed with `steps: null` and no logs. This provides no evidence that source tests ran or failed; no test pass is claimed.

- 2026-12-18 baseline: Actions run #24337, both jobs failed before publishing any steps or logs. No test execution is claimed. The new commits have no associated push workflow run yet.
- 2026-12-18: push run #24362 (commit `3be094cb`) and #24366 (plan commit `fd524ff8`) both reported Go and Windows native Automation jobs as failed with `steps: null`; no executable test output was available. Later commits have no associated successful run in the queried push-run results.
- 2026-12-18: push runs #24391 (`50264853753`), #24393 (`50264923298`), and #24394 (`50265001314`) completed Go and Windows native Automation jobs as failed with `steps: null` and no logs. No test execution is claimed.
- CI failures do not block implementation or plan progression. Re-run validation when a functioning runner is available and record each stage independently.

## 2026-12-18 implementation increment — exhaustive Windows-1252 mapping

- [x] Extend the existing `vba_binary_codec_test.go` module test file with a 256-byte Windows-1252 decoder/encoder matrix.
- [x] Verify exact round-trip for every defined byte and explicit rejection of the five undefined C1 byte positions (`81`, `8D`, `8F`, `90`, `9D`).
- [ ] Execute focused codec tests and the full Go suite on a functioning runner; this test has not been executed in this session.
- Scope: validates the adapter's mapping table only. Host ACP detection/injection, other code pages, reference-runtime checks, and overall LP-02/LP-03 work remain open.

## 2026-12-18 implementation increment — Windows-1252 strict rejection regressions

- [x] Extend the existing `vba_binary_codec_test.go` with offset-specific checks for all five undefined C1 bytes.
- [x] Verify decoding fails atomically (no partial text is returned) when an undefined byte follows valid input.
- [x] Verify unmappable Unicode characters and invalid UTF-8 are rejected by the opt-in Windows-1252 encoder.
- [ ] Execute the focused codec tests and full Go suite on a functioning runner; these new regressions remain unverified until executable test output is available.
- Scope: this hardens strict error behavior for the existing adapter; it does not claim host ACP discovery, additional code pages, or overall protocol coverage.

## 2026-12-18 implementation increment — Windows-1251 strict rejection regressions

- [x] Extend the existing `vba_binary_codec_test.go` with atomic decode failure and byte-offset assertions for undefined byte `0x98`.
- [x] Verify Windows-1251 rejects unmappable Unicode and malformed UTF-8 input.
- [x] Keep the tests in the existing binary-codec test file.
- [ ] Execute focused codec tests and the full Go suite on a functioning runner; no passing test result is claimed.

## 2026-12-18 implementation increment — sequential text statements use the host codec

- [x] Route sequential `Print #` text and generated line terminators through the evaluation context's configured `VBAFileTextCodec`; width accounting remains in VBA characters, not encoded byte count.
- [x] Route `Line Input #` byte records through the configured codec for CR, LF, CRLF, and EOF-terminated lines.
- [x] Make Print encoding failure atomic: no partial bytes are written and the line-column state is unchanged.
- [x] Reject undefined host-code-page bytes during Line Input without returning partial decoded text.
- [x] Add Windows-1252 round-trip and strict-failure regressions in the existing `builtin_file_io_test.go`; no new test file.
- [ ] Execute focused sequential file-I/O tests and the full Go suite on a functioning runner; code changes are committed but remain execution-unverified.
- Scope: the default remains strict ASCII until the host explicitly selects a codec. This increment does not implement automatic ACP detection or multi-byte code-page adapters.

## 2026-12-18 implementation increment — sequential text statement mode validation

- [x] Restrict `Print #` output to files opened in Output or Append mode; reject Input, Binary, and Random modes with the file-mode error.
- [x] Restrict `Line Input #` to readable Input-mode files; reject Output, Append, Binary, and Random modes.
- [x] Add mode-matrix regressions to the existing `builtin_file_io_test.go` module test file.
- [x] Correct the Print API comment: text is encoded through the explicitly configured host file codec, not UTF-8.
- [ ] Execute focused tests and the full Go suite on a functioning runner; current push CI jobs have repeatedly failed before publishing executable steps/logs.
- Rationale: these are sequential text statements; Binary/Random streams use byte-oriented Get/Put and must not silently pass through line-oriented text handling.

## 2026-12-18 implementation increment — Print control helpers enforce sequential mode

- [x] Audited the lower-level `Print #` control helpers in addition to the main text writer.
- [x] Require Output or Append mode in `PositionPrintFileNumber`, `WritePrintSpacesFileNumber`, and `AdvancePrintZoneFileNumber`, including no-op cases such as `Spc(0)` and `Tab` at the current column.
- [x] Added regression coverage to the existing `builtin_file_io_test.go`; verifies Binary and Random streams reject sequential Print control operations.
- [ ] Execute focused file-I/O tests and full suite on a functioning runner; current CI failures have no executable job steps/logs and remain non-blocking.
- LP-05 note: this closes a mode-validation hole where a no-op Print control operation could previously succeed on a Binary/Random stream even though actual text output was rejected.

## 2026-12-18 implementation increment — Input # string fields use the host text codec

- [x] Decode completed `Input #` field payload bytes through the evaluation context's explicitly configured `VBAFileTextCodec`, after byte-level field boundary recognition.
- [x] Apply decoding to both quoted and unquoted String fields and to untyped/Variant string fallbacks; numeric/date/special-value parsing remains on the same decoded field text.
- [x] Preserve strict codec errors and avoid assigning a partially decoded String when the field contains an undefined code-page byte.
- [x] Add Windows-1252 quoted/unquoted round-trip and undefined-byte/no-assignment regressions to the existing `get_put_file_test.go`; no new test file.
- [ ] Execute focused Input # tests and the full Go suite on a functioning runner; no passing execution result is claimed.
- LP-02/LP-05 scope: sequential `Input #` no longer treats ANSI field payload bytes as UTF-8. Delimiter recognition remains byte-oriented for ASCII syntax. Multi-byte code-page compatibility (including CP932 delimiter-byte edge cases) still requires a dedicated design and reference-runtime validation.

## 2026-12-18 implementation increment — Input # mode validation

- [x] Restrict `Input #` field reads to files opened `For Input` with `Access Read`; Output, Append, Binary, and Random modes are rejected with `ErrBadFileMode`.
- [x] Add non-Input mode regressions to the existing `get_put_file_test.go` module test file; no new test file.
- [ ] Execute focused Input # tests and the full suite on a functioning runner; code remains execution-unverified.
- LP-05: closes a mode-validation gap where the Input statement's field reader previously accepted readable Binary/Random files and could interpret byte-oriented payloads as delimited text.

## 2026-12-18 implementation increment — Binary/Random Get short-read state

- [x] Preserve the bytes actually consumed by `io.ReadFull` in `GetFileBytes` and `GetFileRecord` when a short read returns an error, rather than discarding the partial buffer.
- [x] Keep the read error authoritative (`io.ErrUnexpectedEOF`/`io.EOF` wrapping and VBA error 62 mapping); callers must not commit a partial VBA value.
- [x] Extend the existing `binary_file_io_test.go` tests to assert partial bytes, exact stream position at EOF, and existing error mapping for Binary and Random reads.
- [ ] Execute focused Binary/Random tests and the full suite on a functioning runner; no passing execution result is claimed.
- LP-05 note: short reads consume the available stream bytes and leave the stream at the resulting position. This change makes the low-level Go API accurately expose that consumed data without converting an incomplete record into success. Higher-level Get statement assignment remains error-gated.

## 2026-12-18 implementation increment — Binary/Random Put partial-write state

- [x] Audited Binary `Put` and Random-record `Put` error paths: both preserve the provider's written-byte count/error and do not attempt unsafe rollback after a partially completed stream write.
- [x] Added a prefix-writing stream double to the existing `binary_file_io_test.go`; it really writes a prefix before returning a provider error.
- [x] Verify Binary `Put` retains the written prefix and leaves the stream at the actual post-write position.
- [x] Verify Random `Put` retains the written prefix and leaves the stream at the actual post-write position; it does not advance to the next record boundary after a failed write.
- [ ] Execute focused Binary/Random tests and the full Go suite on a functioning runner; no passing execution result is claimed.
- LP-05 note: stream writes are not transactional. On provider failure after partial progress, already-written bytes and the resulting stream position remain observable. A rollback would require reliable seek/truncate/restore semantics that `VBAFileStream` does not guarantee; do not imply atomicity.

## 2026-12-18 implementation increment — explicit Windows-1250 host code page

- [x] Add `VBAWindows1250FileTextCodec` as an explicit single-byte Windows-1250 adapter; do not infer the host code page from OS or locale.
- [x] Include the complete high-byte mapping, including the five undefined byte positions (`81`, `83`, `88`, `90`, `98`) and strict rejection with byte offsets.
- [x] Extend the existing `internal/interpreter/vba_binary_codec_test.go` module test file with a complete 256-byte round-trip matrix, Central European characters, Euro, NBSP, malformed UTF-8, unmappable Unicode, and atomic decode failure.
- [ ] Execute focused codec tests, the full Go suite, race, vet, formatting, and Windows Automation on a functioning runner; no passing test result is claimed.
- LP-02 remains in progress: Windows-1250/1251/1252 are opt-in adapters, but host ACP discovery/injection policy, additional code pages (including multibyte CP932), and reference-runtime validation remain open. The single-byte codec interface must not be used to pretend multibyte encodings are supported.

## Validation log — Windows-1250 increment

- Push runs #24444 (`50269187663`), #24445 (`50269222959`), #24446 (`50269245935`), and #24447 (`50269272817`) all report both Go 1.23 Linux and Windows native Automation jobs failed with `steps: null` and no log URLs. These results do not show source/test execution and are not classified as code failures or passes.
- Windows-1250 implementation commit: `eed41f3d181733ec0785c083e0796f4d7c284d03`.
- Windows-1250 byte-table regression commit: `eaa419c9a7ed14cd6b9f995b75a2d9218415f343`; corrected Czech byte vector: `cdc057bf21b378676e3e62928fc288f07d55146d`.
- Plan/status update commits: `c40cb828e3f0c3117a09141781cd000bd332386d`, `e83b5b0ea158a143399f0e406aea13e4737a330d`.

## 2026-12-18 implementation increment — Windows-1250 Put/Get integration coverage

- [x] Add end-to-end Binary scalar String Put/Get coverage using explicit Windows-1250, checking exact encoded bytes and decoded Unicode value.
- [x] Add end-to-end Random Variant String Put/Get coverage using Windows-1250, checking the Variant String descriptor's byte length and exact payload bytes.
- [x] Extend the existing `internal/interpreter/get_put_file_test.go` module test file; no additional test file created.
- [ ] Execute focused Get/Put tests and full Go suite; this increment is implementation/test-authored but execution-unverified until a runner exposes real steps and logs.
- LP-02 progress: Windows-1250 now has standalone exhaustive byte-table tests plus integration assertions through scalar and Variant Binary/Random serialization. Windows-1251/1252 remain covered by their existing paths; CP932 and other multibyte host encodings remain explicitly out of scope until a decoder-aware field parser and reference-runtime cases are specified.

## Validation log — Windows-1250 Put/Get integration increment

- Push run #24450 (`50269517042`) for the integration test commit and run #24451 (`50269549964`) for the follow-up test-source commit both failed before exposing executable job steps; both Linux and Windows jobs have `steps: null` and no log URLs.
- No source-level test result is inferred from these runner failures. The new integration cases remain execution-unverified.
- Integration test commit: `c02b6915d0cda9c1bf5655da644aa3196f6f8a76`; plan update commit: `4f4d13b591b1331cf6e8d99921e7f74201f86870`.

## 2026-12-18 implementation increment — Print Tab column overflow safety

- [x] Guard `PositionPrintFileNumber` against converting an unrepresentable 64-bit Tab column to Go `int` when no Width # modulus applies; return VBA overflow classification instead of allowing wraparound or architecture-dependent behavior.
- [x] Preserve the existing Width # modulo behavior before checking representability, so large valid Tab targets remain reduced by the configured width.
- [x] Add regressions to the existing `builtin_file_io_test.go`: unrepresentable target returns overflow without writing or changing line-column/stream position; width-limited large target remains valid.
- [ ] Execute focused Print/Tab tests and full Go suite on a functioning runner; implementation and tests remain execution-unverified.
- LP-05: this closes an integer-boundary hole in Print positioning. It does not alter ordinary Tab semantics or claim complete Print grammar coverage.

## 2026-12-18 implementation increment — Seek current-position overflow safety

- [x] Guard the one-based position returned by `SeekFileNumber(number, nil)` against `int64` overflow for byte-oriented modes.
- [x] Guard Random-mode one-based record reporting after dividing by the configured record length; preserve the existing record calculation and reject only the unrepresentable increment.
- [x] Add both regressions to the existing `builtin_file_io_test.go`, asserting `runtime.ErrOverflow` and unchanged underlying stream position.
- [ ] Execute focused file-I/O tests and the full Go suite on a functioning runner; implementation and test cases remain execution-unverified.
- LP-05: complements the prior `Tab(n)` guard by covering the other one-based file-position conversion boundary. It does not claim full Seek/Loc/record semantics completion.

## 2026-12-18 implementation increment — invalid stream transfer-count validation

- [x] Validate `VBAFileStream.Read` counts in sequential `ReadFileNumber`; negative and larger-than-buffer counts are rejected and sanitized to zero rather than exposed to callers.
- [x] Validate `VBAFileStream.Write` counts in sequential `WriteFileNumber`; invalid counts are rejected before they can be mistaken for a successful or ordinary short write.
- [x] Apply the same invalid-count guard to Binary `Put` and Random-record `Put`, preserving provider errors and short-write handling for valid counts.
- [x] Add regressions in the existing `builtin_file_io_test.go` and `binary_file_io_test.go` for negative and oversized provider counts; no new test files.
- [ ] Execute focused file-I/O / Put tests and the full Go suite on a functioning runner; implementation and tests remain execution-unverified.
- LP-05: treats a malformed stream provider as an I/O failure without propagating impossible transfer counts. Normal `io.Reader`/`io.Writer` behavior and partial-progress semantics for valid counts remain unchanged.

## Follow-up — Line Input provider count validation

- [x] Validate both the primary one-byte read and CR look-ahead read in `ReadLineFileNumber`; malformed negative/oversized counts now return a contextual I/O error instead of risking an unbounded retry or invalid byte handling.
- [x] Add negative and oversized count regressions to the existing `builtin_file_io_test.go`.
- [ ] Execute focused tests and full Go suite on a functioning runner; no execution result is claimed.

## 2026-12-18 implementation increment — Binary/Random Get provider count validation

- [x] Replace implicit `io.ReadFull` use in Binary `Get` and Random-record `Get` with a bounded full-read loop that rejects negative and larger-than-remaining-buffer provider counts before treating the transfer as complete.
- [x] Preserve full-read behavior for valid providers: partial progress is returned with EOF/error context, EOF after partial data is classified as `io.ErrUnexpectedEOF`, and repeated empty reads terminate with `io.ErrNoProgress`.
- [x] Add Binary and Random Get regressions to the existing `binary_file_io_test.go`; no new test files.
- [ ] Execute focused Binary/Random Get tests and the full Go suite on a functioning runner; implementation and tests remain execution-unverified.
- LP-03/LP-05: closes the malformed-provider read-count gap across both Get modes; it does not claim full VBA type serialization or all file protocol semantics complete.

## 2026-12-18 implementation increment — absolute seek result validation

- [x] Add a shared absolute-seek guard that checks the provider's returned position against the requested `io.SeekStart` offset.
- [x] Apply the guard to Binary Get/Put, Random-record Get/Put/record advancement, sequential explicit Seek, and Line Input CR look-ahead rewind.
- [x] Add regressions for mismatched-successful seeks in Binary Get/Put and Random Get/Put in the existing `binary_file_io_test.go`.
- [ ] Execute focused file-I/O tests and the full Go suite on a functioning runner; implementation and tests remain execution-unverified.
- LP-05: prevents a provider that returns nil error but reports the wrong absolute position from silently redirecting VBA file operations. Relative/current-position query semantics and the complete Seek/Loc/EOF contract remain under audit.
- [x] Extend the mismatched-seek regression to sequential `SeekFileNumber` in the existing `builtin_file_io_test.go`; all absolute `SeekStart` calls in the interpreter file-I/O paths now go through the shared validator.

## 2026-12-18 implementation increment — current-position validation

- [x] Add a shared `SeekCurrent` helper that rejects negative absolute positions returned by a stream provider.
- [x] Apply it to `EOF`, `Loc`, implicit/current `Seek`, and `Line Input` carriage-return look-ahead positioning.
- [x] Add negative-position regressions for all four paths in the existing `builtin_file_io_test.go`; no new test files.
- [ ] Execute focused file-I/O tests and the full Go suite on a functioning runner; implementation and tests remain execution-unverified.
- LP-05: prevents negative provider offsets from being treated as valid VBA file positions. Append `SeekEnd`/size consistency and remaining error/state semantics remain to be audited.

## 2026-12-18 implementation increment — append position and stream size validation

- [x] Validate `SeekEnd`'s returned append position and require it to match the provider's logical `Size()`.
- [x] Centralize non-negative stream-size validation and apply it to `EOF` and `LOF`.
- [x] Add append seek mismatch, negative append size, and negative `EOF`/`LOF` size regressions in the existing `builtin_file_io_test.go`.
- [ ] Execute focused file-I/O tests and the full Go suite on a functioning runner; implementation and tests remain execution-unverified.
- LP-05: rejects invalid negative lengths and providers that report a successful append seek to a position inconsistent with the logical file size. Additional `Size`/position race and host-provider semantics remain to be audited.

## 2026-12-18 implementation increment — append cursor postcondition

- [x] After `SeekEnd` and `Size()` agree, query the actual current cursor and require it to equal the reported append position.
- [x] Add a regression for a provider that reports the correct end offset without moving its cursor; verify the invalid stream is closed.
- [ ] Execute focused file-I/O tests and the full Go suite on a functioning runner; implementation and tests remain execution-unverified.
- LP-05: enforces the `io.Seeker` postcondition for Append providers, rather than trusting a successful but non-moving `SeekEnd` implementation. Remaining work includes broader state/error transition conformance.


## 2026-12-18 implementation increment — Append seek failure cleanup

- [x] Add same-module regressions for Append SeekEnd failure and current-position verification failure.
- [x] Assert the original provider error remains discoverable through wrapping, the invalid stream is closed, and the file number is not registered.
- [x] Keep coverage in the existing internal/interpreter/builtin_file_io_test.go; no new test file.
- [ ] Execute focused file-I/O tests and the full Go suite on a functioning runner; test source is committed but execution remains unverified.
- LP-05: closes the explicit error-path coverage gap for both positioning calls used by Append Open. Successful positioning, negative/mismatched positions, size consistency, and cursor postconditions are covered by adjacent regressions; broader Open/Close/error-precedence conformance remains in progress.


## Validation log — Append seek failure cleanup

- Regression commit: b71f472a445760226576175d5d96df720f372436.
- Plan/progress commit: 57b6594e77fb24e9f6000a5bf4b869076296cbe6.
- Push workflow run #24491 (run ID 50271659278) was queued when checked. No test execution or pass is claimed; CI remains non-blocking.

- Follow-up for run #24491: both Go 1.23 Linux and Windows native Automation jobs completed as failed with steps=null and no log URLs. This is a runner/job-startup failure signal, not a source-test result. The new regressions remain execution-unverified; development continues under the non-blocking CI policy.


## 2026-12-18 implementation increment — Line Input CR look-ahead provider failures

- [x] Add same-module regressions for negative and oversized provider read counts on the CR look-ahead read (the second read after CR).
- [x] Add a persistent empty-read regression for the CR look-ahead loop and assert bounded termination with io.ErrNoProgress.
- [x] Keep all cases in internal/interpreter/builtin_file_io_test.go; no new test file.
- [ ] Execute focused Line Input tests and the full Go suite on a functioning runner; source is committed but execution remains unverified.
- LP-05/LP-06: closes malformed-count and no-progress error-path gaps in CR/CRLF handling. Normal CR, LF, CRLF and look-ahead rewind behavior remain covered by existing tests; this does not claim complete Input/Line Input grammar or code-page conformance.

## Validation log — Line Input CR look-ahead

- Test commit: e2f23b329986b630ed68f48c2ecd5ad9a1ffb111.
- Fixture correction commit: a94b5d4510efb59f2d3cc09e024cb1ed70494b5f.
- No CI result is claimed yet; test execution remains unverified. CI failures remain non-blocking.

- Follow-up fixture refinement: persistent CR look-ahead no-progress is now modeled by a dedicated stream that returns the initial CR byte and then repeatedly returns `(0, nil)`; test commit `f3cfb8378f10bffaf83079b400207660a3d445f0`.

- Push workflow run #24498 (run ID 50272001496) completed with both Go 1.23 Linux and Windows native Automation jobs failed; both returned `steps: null` and no log URLs. This is not a source-test result. The regressions remain execution-unverified and CI remains non-blocking.


## 2026-12-18 implementation increment — Line Input CR position-query failure

- [x] Add a same-module regression for `SeekCurrent` failure when Line Input inspects the byte following a carriage return.
- [x] Assert the provider error remains discoverable with `errors.Is` and receives the operation-specific `locate after carriage return` context.
- [x] Keep the regression in `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused Line Input tests and the full Go suite on a functioning runner; execution remains unverified.
- LP-05/LP-06: covers the remaining explicit seek failure immediately before CRLF look-ahead. Rewind failure, negative position, invalid read counts, and persistent no-progress have adjacent coverage. Full file-input protocol conformance remains in progress.

## Validation log — Line Input CR position-query failure

- Test commit: `b18ef377dadf4cbed90d2ccf94100d0a1ba6360d`.
- Push workflow #24501 (run ID `50272206071`) was still in progress when checked: Go 1.23 test job queued; Windows native Automation job completed as failure with no steps/logs. No test pass or source failure is inferred. CI remains non-blocking.


## 2026-12-18 implementation increment — Windows ANSI codec byte-domain regressions

- [x] Add focused normative-byte spot checks for Windows-1252, Windows-1251, and Windows-1250 representative mappings.
- [x] Assert the documented undefined-byte sets are rejected for all three code pages.
- [x] Exhaust all 256 byte values per codec: every defined byte must Decode then Encode to the identical byte; undefined bytes must fail Decode.
- [x] Assert unrepresentable Unicode input is rejected for each codec.
- [x] Keep tests in the existing `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused tests and the full Go suite on a functioning runner; source is committed but execution remains unverified.
- LP-02/LP-06: strengthens code-page mapping and malformed-byte coverage. These codec adapters remain explicit opt-ins; this test does not claim automatic host ACP detection or complete MS-VBAL text-file conformance.

## Validation log — Windows ANSI codec byte-domain regressions

- Test commit: `bbe1564c583e62406f1a38e084e35c27e32208cc`.
- Push workflow #24504 (run ID `50272374995`) was queued when checked. No test execution or pass is claimed. CI remains non-blocking.

- Follow-up for workflow #24504: both Go 1.23 Linux and Windows native Automation jobs completed as failures with `steps: null` and no log URLs. This indicates job startup/runner failure rather than a reported test assertion. The codec regressions remain execution-unverified; CI remains non-blocking.


## 2026-12-18 implementation increment — partial write error precedence

- [x] Add a Binary-mode provider regression returning a positive partial byte count together with a provider error.
- [x] Assert `WriteFileNumber` preserves the provider-reported count and wraps the provider error for `errors.Is`.
- [x] Assert the provider error takes precedence over synthesizing `io.ErrShortWrite` when the provider already returned an error.
- [x] Keep the test and stream fixture in the existing `internal/interpreter/builtin_file_io_test.go`.
- [ ] Execute focused tests and the full Go suite; no successful runner execution is currently available.
- LP-05/LP-06: records partial-write/error precedence at the shared file-write boundary. This does not establish atomic rollback of bytes already accepted by a host stream; the file provider owns that behavior.

## Validation log — partial write error precedence

- Test commit: `ee6d2d83711bcc39b79b3a43180b80689dce0dbe`.
- Push workflow #24508 (run ID `50272572725`) completed with both Go 1.23 Linux and Windows native Automation jobs failed; both returned `steps: null` and no log URLs. This is consistent with the previously observed runner/job startup failure and supplies no test result. The regression remains execution-unverified; CI remains non-blocking.


## 2026-12-18 implementation increment — Random Put partial-write position

- [x] Add a Random-mode Put regression whose provider physically accepts a prefix and then returns an error.
- [x] Assert only the accepted prefix changes in the backing file.
- [x] Assert a failed partial Put leaves the stream at the actual post-write position and does not perform the success-only seek to the next record boundary.
- [x] Keep the scenario and stream fixture in the existing `internal/interpreter/get_put_file_test.go` module test file.
- [ ] Execute focused Put/Get tests and the full Go suite on a functioning runner; execution remains unverified until CI provides real steps/logs.
- LP-03/LP-05/LP-06: distinguishes provider-accepted partial writes from successful record completion; no rollback guarantee is asserted.

## Validation log — Random Put partial-write position

- Test commit: `ea93d3d6829319aaeab0cba6dfec388397b85051`.
- Push workflow #24511 (run ID `50272741527`) completed with Go 1.23 Linux and Windows native Automation jobs failed; both exposed `steps: null` and no log URLs. No test result can be inferred. The regression remains execution-unverified; CI remains non-blocking.


## 2026-12-18 implementation increment — Binary/Random Get partial EOF

- [x] Add a shared partial-read provider fixture that returns a valid byte prefix together with EOF.
- [x] Cover both Binary `GetFileBytes` and Random `GetFileRecord` through the existing `get_put_file_test.go` module test file.
- [x] Assert incomplete reads surface `io.ErrUnexpectedEOF`, expose only bytes actually consumed, and leave the stream at the actual consumed position.
- [ ] Verify at the statement/serialization layer that failed Get does not commit partial decoded values to scalar, array, Variant, or UDT destinations; this remains a separate higher-level coverage item.
- [ ] Execute focused tests and full suite on a functioning runner; no successful execution evidence yet.
- LP-03/LP-05/LP-06: expands truncated-input behavior coverage for both file modes.

## Validation log — Binary/Random Get partial EOF

- Test commit: `81e89281b467c712b6eef07da4e4b9167ef2d870`.
- Push workflow #24514 (run ID `50272895039`) completed with Windows native Automation and Go 1.23 test jobs failed; both report `steps: null` and no log URLs. This provides no compiler or test assertion output. The new regression is execution-unverified; CI remains non-blocking.


## 2026-12-18 implementation increment — failed Get destination atomicity

- [x] Exercise the parsed/executed VBA `Get` statement in Binary and Random modes with a provider that returns a two-byte prefix followed by EOF for a four-byte `Long` destination.
- [x] Assert both statements return `io.ErrUnexpectedEOF` and preserve the destination's pre-existing value rather than assigning a partial scalar.
- [x] Keep the regression in the existing `internal/interpreter/get_put_file_test.go` module test file.
- [ ] Extend the same atomicity matrix to arrays, Variant, and UDT destinations; those cases remain open.
- [ ] Execute focused tests and full suite on a functioning runner; no successful execution evidence yet.
- LP-03/LP-06: statement-level regression for scalar destination commit behavior on truncated Binary/Random reads.

## Validation log — failed Get destination atomicity

- Test commit: `52b42f85d5b1c44e444c53bb0b1db7c974a1508c`.
- Push workflow #24518 (run ID `50273092207`) was observed with the Go 1.23 test job still queued and the Windows native Automation job failed with `steps: null` and no log URL. There is no test execution result yet; the new regression remains execution-unverified. CI remains non-blocking.

- Follow-up observation: workflow #24518 later showed both Go 1.23 test and Windows native Automation jobs completed as failures, each with `steps: null` and no log URL. This still supplies no compiler/test output and does not establish a regression failure; execution remains unverified.


## 2026-12-18 implementation increment — array destination atomicity on partial Get

- [x] Add one shared table-driven regression for Binary and Random `Get` into an existing fixed Integer array.
- [x] Make the provider deliver exactly the first element's bytes, then EOF while the second element remains incomplete.
- [x] Assert `io.ErrUnexpectedEOF` and verify both original array elements remain unchanged, preventing partial destination commit.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Extend failure atomicity coverage to Variant and UDT destinations and dynamic-array descriptor/bounds replacement.
- [ ] Execute focused tests and full suite on a functioning runner; no successful execution evidence yet.
- LP-03/LP-06: expands statement-level destination atomicity from scalar to fixed arrays in Binary and Random modes.

## Validation log — array destination atomicity on partial Get

- Test commit: `18cb01a2b766709722c04ec040b03f3e6723438b`.
- Push workflow #24522 (run ID `50273248664`) completed with both Go 1.23 test and Windows native Automation jobs failed; both expose `steps: null` and no log URL. No build or test output is available, so the new regression remains execution-unverified. CI remains non-blocking.


## 2026-12-18 implementation increment — Random dynamic-array destination on truncated record

- [x] Add a regression using an existing dynamic Integer array with bounds `5 To 5` and value `777`.
- [x] Supply a Random record containing a valid replacement array descriptor and element bytes, but make the stream return a prefix and EOF before the complete record is available.
- [x] Assert `Get` returns `io.ErrUnexpectedEOF` and preserves the original dynamic-array bounds and value.
- [x] Reuse `internal/interpreter/get_put_file_test.go`.
- [ ] Add equivalent Variant/UDT malformed-payload cases and Binary dynamic-array failure coverage.
- [ ] Execute focused tests and full suite on a functioning runner; no successful execution evidence yet.
- LP-03/LP-06: verifies Random Get does not replace a dynamic-array destination when the containing record cannot be read completely. This does not claim decoder-level rollback after a complete record has been read.

## Validation log — Random dynamic-array partial record

- Test commit: `6828a642a9df253ddd768077e47c0f106e23a11e` (follow-up test fixture/helper correction: `bb25ea4e8942f479c20217979b10a3a4b487c057`, comment clarification: `07740f50ea8375fb6a585653cf64d52f11c2e990`).
- Push workflow #24525 (run ID `50273452059`) completed with both Go 1.23 test and Windows native Automation jobs failed; both expose `steps: null` and no log URL. No compiler/test output is available; execution remains unverified. CI remains non-blocking.


## 2026-12-18 implementation increment — Variant and UDT destination atomicity on partial Get

- [x] Add a Random-mode Variant String regression with a valid descriptor and a truncated payload; assert `io.ErrUnexpectedEOF` and preserve the pre-existing Variant value.
- [x] Add Binary and Random UDT regressions that truncate the record after the first field and assert every destination field remains unchanged.
- [x] Keep all cases in the existing `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute the focused Get tests and full Go suite on a functioning Go 1.23 runner; no test pass is claimed.
- LP-03/LP-05/LP-06: extends failed-Get destination atomicity from scalar/fixed arrays/dynamic Random arrays to Variant and UDT destinations. Decoder errors after a complete record, Binary dynamic-array replacement, and additional malformed Variant/UDT descriptors remain open.

## Validation log — Variant and UDT partial Get destination atomicity

- Test commit: `29db45da69049d20ff18c7a6d13dd718c5b40250`.
- No push workflow run was returned when queried immediately after the commit. The new regressions are unexecuted and must not be described as passing; CI remains non-blocking.


## 2026-12-18 implementation increment — Binary dynamic Variant array partial Get

- [x] Add a Binary dynamic Variant-array regression with a complete first element and truncated second element payload; assert `io.ErrUnexpectedEOF` and preserve every original destination element.
- [x] Keep the regression in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused Get tests and full Go suite on a functioning Go 1.23 runner; no pass is claimed until an actual result is available.
- LP-03/LP-05/LP-06: extends incomplete-Get atomicity to top-level Binary dynamic Variant arrays. Remaining gaps include malformed complete-element descriptors/payloads, homogeneous dynamic arrays where supported, and complete audit of nested destination commit points.

## Validation log — Binary dynamic Variant array partial Get

- Test commit: `a0dd49dc178d3677fc04dffa2fa0acfadf0e55e9`.
- Workflow result pending at the time of documentation update; test remains unexecuted locally and must not be reported as passing.


## 2026-12-18 implementation increment — Binary dynamic Variant array malformed-element atomicity

- [x] Add a statement-level Binary Get regression with a valid first Long Variant element followed by an unknown 16-bit Variant descriptor in a fully available payload.
- [x] Assert decoder failure does not commit the already-decoded first element or modify the second destination element.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute the focused Get tests and full Go suite on a functioning Go 1.23 runner; no test pass is claimed.
- LP-03/LP-05/LP-06: closes one complete-payload decoder-failure atomicity gap for top-level Binary dynamic Variant arrays. Remaining work includes malformed supported-descriptor payloads, destination-shape/bounds validation, and broader nested array/UDT commit-point audit.


## 2026-12-18 implementation increment — Binary dynamic Variant array invalid supported payload

- [x] Add a statement-level Binary Get case with a valid first Long element and a complete second Boolean Variant payload containing the invalid value `0x0001` (valid Boolean file encodings are `0x0000` and `0xffff`).
- [x] Assert the decoder rejects the invalid payload and leaves every destination element unchanged.
- [x] Keep the case in `internal/interpreter/get_put_file_test.go`; no additional test file.
- [ ] Run focused Get tests and the full Go suite on a functioning Go 1.23 runner; no pass is claimed before execution.
- LP-03/LP-05/LP-06: adds semantic-payload validation coverage after a successfully decoded array element. Remaining audit: all supported Variant subtype payloads, Random-mode parity, and nested array/UDT destination commit points.


## 2026-12-18 implementation increment — Random dynamic Variant array invalid payload atomicity

- [x] Add a Random-mode dynamic Variant-array record containing a valid Long element followed by a complete Boolean Variant descriptor with invalid payload `0x0001`.
- [x] Exercise the statement-level `Get #, record, array` path and assert that failure leaves every destination element unchanged.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; keep related Get/Put regressions consolidated.
- [ ] Run focused Binary/Random Get tests and the complete Go suite on a functioning Go 1.23 runner; no test pass is claimed.
- LP-03/LP-05/LP-06: extends invalid supported-payload atomicity coverage from Binary to Random dynamic Variant arrays. Remaining: malformed Random array descriptors/bounds, all subtype payloads, record-position behavior on failure, and nested UDT/array commit points.


## 2026-12-18 implementation increment — Random dynamic Variant array malformed descriptor atomicity

- [x] Add a Random record with a valid dynamic-array rank/bounds header, a valid first Long element, and a complete unsupported second Variant descriptor.
- [x] Execute statement-level Random `Get` and assert failure preserves every pre-existing destination element.
- [x] Consolidate the regression in `internal/interpreter/get_put_file_test.go`.
- [ ] Execute focused tests and the full Go suite on a functioning Go 1.23 runner; the current Actions workflow is failing, and no pass is claimed.
- LP-03/LP-05/LP-06: adds Random-mode parity for complete malformed element descriptors. Remaining: malformed array rank/bounds/count cases, truncated Random element payloads, file-position semantics after failure, all supported subtype payloads, and nested UDT/array commit-point audit.


## 2026-12-18 implementation increment — Random dynamic Variant array truncated payload atomicity

- [x] Add a Random record with valid array metadata and a complete first Long Variant, followed by a complete Boolean descriptor and a one-byte truncated Boolean payload.
- [x] Exercise statement-level Random `Get`, require `io.ErrUnexpectedEOF`, and verify all destination array elements retain their pre-Get values.
- [x] Keep the regression in the existing consolidated `internal/interpreter/get_put_file_test.go`.
- [ ] Run focused tests and full Go suite on a functioning Go 1.23 runner; latest Actions attempts are failing, so no pass is claimed.
- LP-03/LP-05/LP-06: Random Variant dynamic-array failure matrix now covers unsupported descriptors, semantically invalid Boolean payloads, and truncated Boolean payloads. Remaining: invalid rank/bounds/count headers, additional subtype payload boundaries, and failure-position semantics.


## 2026-12-18 implementation increment — Random dynamic Variant invalid rank and failure-position semantics

- [x] Add statement-level Random `Get` coverage for a zero-rank dynamic Variant-array descriptor.
- [x] Assert malformed rank rejects the record without modifying any pre-existing destination array element.
- [x] Assert Random `Get` has consumed the fixed-length record before semantic descriptor validation, leaving the stream at the next record boundary.
- [x] Reuse `internal/interpreter/get_put_file_test.go` for the related Get/Put protocol regressions.
- [ ] Run focused and full Go tests on a functioning Go 1.23 runner; recent Actions workflows have failed, and this change has not yet been verified by CI.
- LP-03/LP-05/LP-06: begins explicit coverage of malformed Random array header and post-read decode failure positioning. Remaining: zero/overflow dimension counts, upper-bound overflow, rank truncation, record read failures versus decode failures, and additional subtype payload boundaries.


## 2026-12-18 implementation increment — malformed Random dynamic-array dimension headers

- [x] Add focused codec tests for a zero dimension element count.
- [x] Add focused codec tests for an upper bound exceeding signed VBA Long.
- [x] Add focused codec tests for a truncated rank-two descriptor.
- [x] Add a three-dimensional descriptor test that reaches and rejects uint64 element-count multiplication overflow.
- [x] Keep codec-level dimension tests in the existing `vba_binary_codec_test.go` module test file.
- [ ] Execute focused interpreter tests and the full Go suite on a functioning runner; no local test result or CI pass is claimed in this increment.
- LP-03/LP-05: decoder validation branches for zero counts, upper-bound overflow, truncated dimension metadata, and product overflow now have direct regression cases. Continue with malformed Random record-read boundaries, destination-shape compatibility, and scalar subtype payload matrix.


## 2026-12-18 implementation increment — dynamic-array rank and signed lower-bound boundaries

- [x] Reject rank 61 explicitly (the decoder's supported SAFEARRAY rank ceiling is 60).
- [x] Verify the minimum signed VBA Long lower bound is accepted for a one-element array.
- [x] Verify the maximum signed VBA Long lower bound is accepted for a one-element array.
- [x] Verify decoded array element access retains the exact signed lower bound and payload.
- [x] Keep these codec boundary cases in the existing `vba_binary_codec_test.go` file.
- [ ] Run focused and full Go tests on a functioning Go 1.23 runner; this increment has not been executed locally and CI has not reported success.
- LP-03/LP-05: adds the upper rank rejection edge and both legal signed lower-bound endpoints, complementing malformed count, upper-bound, descriptor truncation, and product-overflow cases.


## 2026-12-18 implementation increment — Decimal payload canonical boundaries

- [x] Accept the maximum legal Decimal scale (28) with the canonical negative sign byte (0x80), verifying the exact rational value.
- [x] Reject every nonzero value of both reserved Decimal header bytes (all 510 invalid byte cases).
- [x] Keep the tests in the existing `vba_variant_file_codec_test.go` module test file.
- [ ] Execute focused and full Go tests on a functioning runner; no local test execution is available in this workflow and latest CI runs remain failed.
- LP-05/LP-06: expands Decimal payload validation beyond truncated payload, scale 29, and invalid sign 0x01, covering reserved-field canonicality and the legal scale/sign edge.


## 2026-12-18 implementation increment — Decimal encoder precision limits

- [x] Verify the largest unsigned 96-bit coefficient (<2^96) encodes and round-trips exactly.
- [x] Reject a coefficient equal to 2^96 (97-bit magnitude).
- [x] Reject a rational value requiring decimal scale 29.
- [x] Keep encoder boundary tests alongside Decimal decoder tests in `vba_variant_file_codec_test.go`.
- [ ] Run focused and full Go tests; no execution result is available yet. CI failures remain non-blocking.
- LP-05/LP-06: adds encoder-side limits complementary to the decoder's reserved-field, scale, and sign validation.


## 2026-12-18 implementation increment — IEEE-754 payload preservation

- [x] Verify Single and Double Binary scalar decoders preserve negative-zero bit patterns.
- [x] Verify Single and Double decoders preserve positive-infinity encodings.
- [x] Verify Single and Double decoders preserve noncanonical NaN payload bits through decode/re-encode.
- [x] Assert exact byte-for-byte payload round trips, not floating-point equality (which is unsuitable for NaN and signed zero).
- [x] Keep scalar codec cases in the existing `vba_binary_codec_test.go` module test file.
- [ ] Run focused and full Go tests; execution is pending, and CI failures remain non-blocking.
- LP-05/LP-06: adds IEEE-754 special representation preservation coverage for the floating scalar branches; Date remains separately validated through OLE Automation date conversion.


## 2026-12-18 implementation increment — exhaustive scalar Boolean payload domain

- [x] Exhaust all 65,536 possible 16-bit payloads through the scalar `decodeVBAFileValue(Boolean)` path.
- [x] Accept only OLE Automation canonical encodings: `0x0000` (False) and `0xffff` (True); reject every other bit pattern.
- [x] For both canonical values, verify decoded Boolean value, exact two-byte consumption, and byte-for-byte re-encoding.
- [x] Verify the following record marker remains untouched and malformed payloads report zero committed bytes.
- [x] Keep the regression in the existing `internal/interpreter/vba_binary_codec_test.go`; no new test file.
- [ ] Execute the focused scalar codec test and full Go suite on a functioning runner; implementation is committed but execution remains unverified.
- Normative mapping: MS-VBAL §5.4.5.11/§5.4.5.12 Binary File Data Formats table specifies the Boolean representation as two bytes, `FF FF` for True and `00 00` for False. The corresponding Random-mode table uses the same canonical Boolean values.
- LP-03/LP-06: closes exhaustive scalar Boolean payload-domain coverage; Variant Boolean descriptor coverage already exists separately and is not a substitute for this scalar path.


## 2026-12-18 implementation increment — Error/HRESULT scalar wire boundaries

- [x] Verify Error scalar values at `MinInt32`, `-1`, `0`, `1`, `MaxInt32`, and a representative VBA runtime error code.
- [x] Assert exact four-byte little-endian payloads, preserving the complete signed 32-bit HRESULT bit pattern.
- [x] Decode each payload and verify the original signed error code and four-byte consumption.
- [x] Verify decode/re-encode is byte-for-byte stable.
- [x] Keep the regression in the existing `internal/interpreter/vba_binary_codec_test.go` module test file.
- [ ] Run focused and full Go tests on a functioning Go 1.23 runner; execution remains unverified.
- Normative basis: MS-VBAL §5.4.5.11 Binary File Data Formats specifies Error as the error-code value and references HRESULT; its scalar width is four bytes in the existing implementation contract. See Microsoft [MS-VBAL File Statements](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/2fd9c1be-0d9a-4b29-b5ac-c9d51ce483cf) and the specification's Binary File Data Formats table.
- LP-03/LP-05/LP-06: strengthens Error scalar wire-format evidence at signed boundaries; this does not claim complete HRESULT semantic validation, which is a separate question from preserving the wire payload.


## 2026-12-18 implementation increment — LongLong signed 64-bit wire boundaries

- [x] Verify LongLong minimum/maximum signed 64-bit values and their adjacent values, plus -1, 0, and 1.
- [x] Assert exact eight-byte little-endian two's-complement payloads.
- [x] Verify decoded signed value, exact eight-byte consumption, and byte-for-byte re-encoding.
- [x] Keep the regression beside Currency and other scalar Binary codec tests in `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Execute focused and full Go tests on a functioning Go 1.23 runner; no test pass is claimed.
- LP-03/LP-05/LP-06: strengthens LongLong scalar boundary evidence. This is separate from Currency coverage because the two VBA types have distinct semantics despite sharing an eight-byte wire width.


### Normative review note — LongLong file representation

The MS-VBAL §5.4.5.11 Put Statement descriptor table includes the LongLong Variant descriptor (`20 00`), while the published Binary File Data Formats value-width table enumerates Integer, Long, Single, Double, Currency, Date, String, Fixed-length String, Error, Boolean, and Decimal without a separate LongLong row. MS-VBAL §2.1 defines LongLong itself as a signed 64-bit two's-complement value and limits its declared-type availability to 64-bit VBA environments. The new test therefore records the repository's eight-byte LongLong codec behavior and bit-preservation boundary; it does NOT by itself establish that every host's Binary/Random LongLong persistence semantics are fully specified. Keep this discrepancy explicit in LP-01 until the specification's Put/Get semantics and target compatibility are resolved.


## 2026-12-18 implementation increment — Variant LongLong descriptor/payload integration

- [x] Exercise the declared-Variant `LongLong` path end-to-end, including the exact `20 00` descriptor and eight-byte little-endian payload.
- [x] Cover signed 64-bit minimum/maximum, adjacent endpoints, -1, 0, and 1.
- [x] Verify subtype, signed value, and exact complete-record consumption after decoding.
- [x] Keep this integration regression in the existing `internal/interpreter/vba_variant_file_codec_test.go` module test file.
- [ ] Execute focused and full Go tests on a functioning Go 1.23 runner; execution remains unverified.
- Normative basis: MS-VBAL §5.4.5.11 explicitly lists LongLong Variant descriptor bytes `20 00`; the published Binary File Data Formats width table does not separately enumerate LongLong. This test verifies the repository's current eight-byte payload mapping, while compatibility with target VBA hosts remains tracked as an open specification/implementation question rather than silently treated as settled.
- LP-01/LP-03/LP-06: closes the missing end-to-end Variant LongLong boundary regression; scalar LongLong coverage remains separately maintained in `vba_binary_codec_test.go`.


## 2026-12-18 implementation increment — UDT decode failure preserves destination

- [x] Add a regression with a valid first Long field followed by a complete but non-canonical Boolean payload.
- [x] Verify `decodeVBAUDTInto` rejects the malformed later field and leaves all pre-existing destination fields unchanged.
- [x] Keep the case in the existing `internal/interpreter/vba_udt_layout_test.go` UDT layout test file.
- [ ] Execute focused UDT layout tests and the full Go suite on a functioning Go 1.23 runner; execution remains unverified.
- LP-03/LP-05/LP-06: covers transactional destination preservation for malformed UDT member payloads, complementing scalar malformed-payload and Get/Put array preservation tests.

- CI follow-up for commit `48e8c929c8765bb28bce2eb0783334cc48cc89a5`: GitHub Actions run `50276768371` completed with failure for both the Go 1.23 Linux test job and Windows native Automation job. The job log endpoint returned BlobNotFound, so the failure cause could not be diagnosed from logs in this pass. Per project direction, this CI failure does not block further protocol work; local test execution remains unverified.


## 2026-12-18 implementation increment — UDT Variant scalar truncation matrix

- [x] Exercise every supported scalar Variant subtype used by the UDT Random stream path: Empty, Null, Integer, Long, Single, Double, Currency, Date, String, Error, Boolean, Decimal, and LongLong.
- [x] For each encoded record, test every strict prefix from zero bytes through one byte short; each must fail decoding and report zero consumed bytes.
- [x] Keep the regression in the existing `internal/interpreter/vba_udt_layout_test.go` module test file alongside UDT stream Variant coverage.
- [ ] Execute focused UDT stream tests and the full Go suite on a functioning Go 1.23 runner; execution remains unverified.
- LP-03/LP-05/LP-06: closes the exhaustive truncation-prefix gap for scalar Variant members in sequential UDT streams; does not substitute for array descriptor and nested UDT truncation matrices already tracked separately.


## 2026-12-18 implementation increment — fixed Variant array truncation matrix

- [x] Cover every supported scalar Variant subtype as an element of one fixed heterogeneous UDT Variant array.
- [x] Exercise every strict encoded prefix in both Random and Binary UDT modes; require failure and zero consumed bytes.
- [x] Keep the regression in `internal/interpreter/vba_udt_layout_test.go`, alongside fixed Variant array round-trip and truncation coverage.
- [ ] Execute focused UDT tests and the full Go suite on a functioning Go 1.23 runner; execution remains unverified.
- LP-03/LP-05/LP-06: extends scalar Variant truncation coverage to heterogeneous fixed-array members and verifies both file modes; dynamic Variant arrays remain tracked separately.


## 2026-12-18 implementation increment — dynamic Variant array truncation matrix

- [x] Cover all 13 supported scalar Variant subtypes in a one-dimensional dynamic Variant array with a non-zero negative lower bound.
- [x] Exercise every strict prefix of the complete UDT member stream, including the array descriptor, all element descriptors/payloads, and the following Long member.
- [x] Run the same truncation expectations through both Random and Binary UDT APIs; every prefix must fail and report zero consumed bytes.
- [x] Keep the regression in `internal/interpreter/vba_udt_layout_test.go` beside dynamic Variant array descriptor and round-trip tests.
- [ ] Execute focused UDT tests and the full Go suite on a functioning Go 1.23 runner; execution remains unverified.
- LP-03/LP-05/LP-06: closes the exhaustive dynamic Variant-array stream truncation gap for the supported scalar subtype matrix; multidimensional dynamic Variant arrays and host compatibility remain subject to separate protocol/spec review.


## 2026-12-18 implementation increment — multidimensional dynamic Variant arrays

- [x] Add a 2-D dynamic Variant array case with asymmetric dimension sizes and non-zero/negative lower bounds.
- [x] Pin the rank and per-dimension (count, lower-bound) descriptor bytes, then verify row-major element order across mixed Variant subtypes.
- [x] Verify Random/Binary stream parity, decoded bounds, following-member boundary, and trailing sentinel preservation.
- [x] Keep coverage in the existing `internal/interpreter/vba_udt_layout_test.go` module test file.
- [ ] Execute focused and full Go tests on a functioning Go runner; not yet verified.
- LP-03/LP-06: multidimensional dynamic Variant-array ordering now has an explicit wire-level regression; full host/spec compatibility review remains open.


## 2026-12-18 implementation increment — multidimensional Variant truncation

- [x] Extend the asymmetric 2-D dynamic Variant array case to test every strict prefix of the complete member stream.
- [x] Apply the prefix matrix to both Random and Binary decoders; every incomplete descriptor/element/following-member prefix must fail with zero consumed bytes.
- [x] Reuse the existing multidimensional Variant-array test in `internal/interpreter/vba_udt_layout_test.go`; no new test file.
- [ ] Focused and full Go test execution remains unverified pending a usable runner.
- LP-03/LP-06: multidimensional Variant arrays now have both exact descriptor/order assertions and exhaustive stream-prefix rejection assertions.


## 2026-12-18 implementation increment — multidimensional array cardinality limits

- [x] Extend the existing shared array-bounds validation test with a two-dimensional case exactly at the supported 2^24-element ceiling (4096 × 4096).
- [x] Add a neighboring over-limit multidimensional product (4097 × 4096) and a case where the first dimension alone exceeds the limit before later dimensions are processed.
- [x] Keep cases in `internal/interpreter/vba_udt_layout_test.go`; no test-file proliferation.
- [ ] Execute focused and full Go tests on a functioning runner; not verified in this environment.
- LP-03/LP-06: multidimensional cardinality boundary coverage added; wire descriptor malformed-input matrix and specification rationale remain under review.


## 2026-12-18 implementation increment — signed VBA Long array-bound endpoints

- [x] Extend the existing shared TestVBAUDTStreamArrayBoundsValidation table with the minimum signed VBA Long lower bound and maximum signed VBA Long upper bound as legal one-element dimensions.
- [x] Add a full signed 64-bit range case to prove invalid external bounds are rejected before unsigned span arithmetic can wrap.
- [x] Keep all cases in the existing internal/interpreter/vba_udt_layout_test.go; no new test file.
- [ ] Execute focused UDT layout tests and the full Go suite on a functioning Go runner; no passing test result is claimed.
- LP-03/LP-06: complements the existing rank and aggregate cardinality matrix with both legal signed Long endpoints and a hostile full-width integer range. This validates the shared descriptor/layout bounds gate; it does not claim complete VBA array descriptor coverage.

## Validation log — signed VBA Long array-bound endpoint tests

- Test commit: `7f8d80ac4ca36a5be88fb79798d5868b8c32ea72`.
- Push workflow #24588 (run ID `50277979448`) completed with both Go 1.23 and Windows native Automation jobs failed; both report `steps: null` and no log URL. No compiler or test output is available, so execution remains unverified. This is not evidence of a source-level test failure; CI remains non-blocking.
- Plan update commit: `34e217a438d28ddb108433941446a71542d2b64e`.


## 2026-12-18 implementation increment — dynamic array descriptor rank endpoints

- [x] Reject a zero-rank Random dynamic-array descriptor explicitly.
- [x] Exercise the maximum supported 60-dimensional descriptor with a minimal valid one-element payload and verify all decoded bounds and element access.
- [x] Test every strict prefix of the maximum-rank descriptor; all incomplete descriptors must fail before consuming bytes.
- [x] Keep the cases in the existing `internal/interpreter/vba_binary_codec_test.go` module test file.
- [ ] Run focused `TestVBAFileDynamicArrayDecoder*` tests and the full Go suite on a functioning runner; no passing result is claimed yet.
- LP-03/LP-06: closes the missing zero-rank and exact maximum-rank descriptor endpoint cases, plus exhaustive descriptor truncation at rank 60. It does not close the full malformed dynamic-array payload/spec matrix.

## Validation log — dynamic array descriptor rank endpoints

- Test commit: `f805a2089011a43ea5f4fe6d5224d18f7bc703cb`.
- Push workflow #24591 (run ID `50278241994`) completed with both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` failed. The GitHub job records expose neither step details nor log URLs (`steps: null`, `logs_url: null`); source compilation/test execution cannot be diagnosed from available evidence and is not marked passed.
- Plan update commit: `9f48be4a2cfc8f0ec5c4fbfbfc0e3affffe51165`.
- CI remains non-blocking; next protocol-coverage increment proceeds independently.


## 2026-12-18 implementation increment — dynamic array payload truncation and record boundary

- [x] Add every strict prefix of a 4-byte Long element payload and assert that the decoder rejects each truncated payload without reporting consumed bytes.
- [x] Verify a valid dynamic array followed by a sibling record field reports exactly the array extent and leaves all following bytes untouched.
- [x] Verify the decoded Long element retains its little-endian value.
- [x] Keep the cases in the existing `internal/interpreter/vba_binary_codec_test.go` module test file.
- [ ] Execute focused dynamic-array decoder tests and the complete Go suite on a functioning runner; no passing result is claimed.
- LP-03/LP-06: adds payload-boundary and containing-record consumption coverage to the existing rank/dimension descriptor matrix. Variable-length String and Variant element truncation remain open.

## Validation log — dynamic array payload truncation and record boundary

- Test commit: `6933ece59a5a30dfacdcf7a8d0d2bb2a7a416c15`.
- Push workflow #24594 (run ID `50278404681`) completed with both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` failed. GitHub exposes no step details or log URLs (`steps: null`, `logs_url: null`), so no source-level diagnosis or passing test claim is possible.
- Plan update commit: `7967a6e07d6ca3db8ec16c85b84ea4022429f36e`.
- CI remains non-blocking; variable-length String and Variant payload boundary coverage remains the next dynamic-array task.


## 2026-12-18 implementation increment — dynamic array String element boundaries

- [x] Exercise every strict prefix of a one-element Random String record, including partial length prefixes and truncated character payloads.
- [x] Require all truncated String records to fail without reporting consumed array bytes.
- [x] Verify a complete String element is decoded and the following sibling field remains untouched.
- [x] Keep the test in `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Run focused dynamic-array tests and the full Go suite on a functioning runner; no passing result is claimed.
- LP-03/LP-06: extends dynamic-array truncation coverage from fixed-width Long to length-prefixed String. Variant-element payload boundaries remain open.

## Validation log — dynamic array String element boundaries

- Test commit: `d128cc63386125135aff0738780b392d2f51bbc6`.
- Push workflow #24597 (run ID `50278544467`) completed with `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` failed. Both job records expose no step details or log URLs (`steps: null`, `logs_url: null`); no test-pass or source-failure diagnosis is claimed.
- Plan update commit: `76c3558f01aa6f590b4b59284342d885cbbc3d26`.
- CI remains non-blocking; next increment targets Variant-element truncation and consumption boundaries.


## 2026-12-18 implementation increment — dynamic array Variant element boundaries

- [x] Encode a valid Random Variant(Long) fixture and test every strict prefix, covering incomplete type descriptor and incomplete scalar payload.
- [x] Require every truncated Variant element to fail without reporting consumed array bytes.
- [x] Verify a complete Variant element retains its runtime subtype/value and that following sibling record bytes remain untouched.
- [x] Keep the test in `internal/interpreter/vba_binary_codec_test.go` alongside the other dynamic-array protocol cases.
- [ ] Execute focused dynamic-array tests and the complete Go suite on a functioning runner; no passing result is claimed.
- LP-03/LP-06: adds Variant element descriptor/payload truncation and record-consumption boundaries. Multiple Variant elements with differing subtype widths and variable-length String Variant elements remain additional matrix cases.

## Validation log — dynamic array Variant element boundaries

- Test commit: `eea4684566276ee8c72e60ef54e887ed3aa660bf`.
- Push workflow #24600 (run ID `50278708065`) completed with both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` failed. The job records expose no step details or log URLs (`steps: null`, `logs_url: null`); compilation/test outcome cannot be diagnosed and no pass is claimed.
- Plan update commit: `64f88dadf70d0b40c70b37aca88bc37837a4765e`.
- CI remains non-blocking. Next work should expand Variant coverage to multiple sequential elements with different subtype widths and String subtypes, then examine fixed-length String dynamic arrays.


## 2026-12-18 implementation increment — mixed sequential Variant array elements

- [x] Add one declared-Variant dynamic array fixture containing Long, String, Double, Boolean, and Empty subtypes with different encoded widths.
- [x] Test every strict prefix of the combined element stream; each incomplete array must fail atomically with zero consumed bytes.
- [x] Verify subtype/value round-trips in sequence and exact consumption before a following sibling field.
- [x] Keep coverage in `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Execute focused tests and the full Go suite on a functioning runner; no passing result is claimed.
- LP-03/LP-06: mixed subtype sequencing now covered in addition to single Variant(Long) truncation. Non-ASCII/UTF-16 Variant String lengths, zero-length strings, and fixed-length String array edges remain open.

## Validation log — mixed sequential Variant array elements

- Test commit: `07bc9b12efcb66a8e3f825389a0bfe99afecda66`.
- Push workflow #24603 (run ID `50278858295`) completed with both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` failed. GitHub exposes no job steps or log URLs (`steps: null`, `logs_url: null`); the failure cannot be attributed to this test and no passing result is claimed.
- Plan update commit: `1710c4467eceadcd6e36e5d0dd85046f71708cc3`.
- CI remains non-blocking. Next increment: test UTF-16/non-ASCII and zero-length Variant String elements, then inspect fixed-length String array boundary semantics.


## 2026-12-18 implementation increment — Variant String codec boundaries

- [x] Cover zero-length Random Variant String payloads (zero length prefix, no data bytes).
- [x] Cover a non-ASCII single-byte host-codepage value (`café`) through Variant encoding/decoding.
- [x] Reject every strict prefix of each Variant String element with zero reported array bytes consumed.
- [x] Verify exact element-stream consumption and preservation of following sibling bytes.
- [x] Keep the cases in `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Execute focused tests and full Go suite on a functioning runner; no passing result is claimed.
- LP-02/LP-03/LP-06: covers codepage-aware Variant String framing and zero-length boundary. UTF-16 surrogate semantics are not applicable to this single-byte VBA ANSI codec; fixed-length String array edges remain open.

## Validation log — Variant String codec boundaries

- Test commit: `22ac8b702c474d331b20d0511c6a667ca6724a81`.
- Push workflow #24606 (run ID `50279016978`) completed with `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` failed. GitHub exposes no job steps or log URLs (`steps: null`, `logs_url: null`); root cause is unknown and no pass is claimed.
- Plan update commit: `8d5f16642b55f85840089350bc96f9a6b0befaec`.
- CI remains non-blocking. Next increment: fixed-length String dynamic-array bounds/truncation and record-consumption tests.


## 2026-12-18 implementation increment — fixed-length String dynamic arrays

- [x] Cover fixed-width String elements with lower bound `-2`, including padding, exact-width content, truncation, and empty-to-space-filled values.
- [x] Reject every strict payload prefix before the complete fixed-width element stream; failures report zero consumed array bytes.
- [x] Verify the decoded fixed-width values retain their declared spaces and that a following sibling field remains untouched.
- [x] Cover invalid fixed-width settings: width above the supported maximum and width applied to a non-String element type.
- [x] Keep all cases in `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Execute focused tests and full Go suite on a functioning runner; no passing result is claimed.
- LP-03/LP-06: fixed-length String dynamic-array serialization/deserialization boundaries are now explicitly covered. Multidimensional fixed-String arrays and host-codepage malformed input remain additional matrix items.

## Validation log — fixed-length String dynamic arrays

- Test commit: `01a0bbc55bb33b56a26b5a5a02954aaf0c877a3b`.
- Push workflow #24609 (run ID `50279165213`) completed with both `Windows native Automation (Go 1.23)` and `Test (Go 1.23)` failed. Job details contain no step records or log URLs (`steps: null`, `logs_url: null`), so the cause is unknown and no passing result is claimed.
- Plan update commit: `30b655e7085303e9d0535bcd49012727e4f16372`.
- CI remains non-blocking. Next increment: multidimensional fixed-length String arrays and malformed host-codepage decode cases, then continue the broader Put/Get protocol matrix.


## 2026-12-18 implementation increment — multidimensional fixed-length String arrays

- [x] Cover a two-dimensional fixed-String array with mixed lower bounds (`-1`, `3`) and row-major element order.
- [x] Verify per-element space padding/truncation, exact descriptor bytes, and reconstructed values at original indices.
- [x] Reject every strict payload prefix with zero reported consumed array bytes; preserve a following sibling record field.
- [x] Cover malformed host-codepage bytes and nil codec rejection for fixed-String decoding.
- [x] Use a codec that accepts fixed-width padding in fixed-String round-trip tests; retain the strict single-byte test codec for malformed input.
- [x] Keep tests consolidated in `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Execute focused tests and full Go suite on a functioning runner; no passing result is claimed.
- LP-02/LP-03/LP-06: multidimensional fixed-String descriptors, row-major framing, and malformed codec paths now have explicit tests. Remaining work includes broader protocol matrix audit and actual runner diagnostics.

## Validation log — multidimensional fixed-length String arrays

- Test commit: `eb68018763408e585ca60134a429ca1b6cff9508`; follow-up test-fixture correction: `b2d52f5a7925b667e41b4ae9e9d146f2c4e9a8cb` (fixed-width padding round trips now use an ASCII codec that accepts spaces).
- Push workflow #24613 (run ID `50279311320`) completed with `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` failed. GitHub exposes no job steps or log URLs (`steps: null`, `logs_url: null`); root cause remains unknown and no pass is claimed.
- Plan update commit: `ddfa3512ae705c304c22b47091cd742c2b70c313`.
- CI remains non-blocking. Next work: continue auditing scalar/array Put/Get record framing and identify a path to actionable CI diagnostics.


## 2026-12-18 implementation increment — fixed-array scalar Put/Get truncation atomicity

- [x] Exhaust every strict prefix of a three-element fixed Long array payload; all incomplete payloads must be rejected.
- [x] Verify decode failure leaves the caller's destination array values unchanged.
- [x] Verify successful decoding preserves non-zero lower bounds, element order, and bytes belonging to a following sibling field.
- [x] Keep the regression in `internal/interpreter/vba_binary_codec_test.go` alongside other Binary/Random array protocol tests.
- [ ] Execute focused tests and full Go suite on a functioning runner; no passing result is claimed.
- LP-03/LP-06: add atomic-failure and sibling-boundary coverage for fixed-size Put/Get arrays. Next: audit scalar/string array trailing data semantics and inspect CI runner diagnostics.

## Validation log — fixed-array scalar Put/Get truncation atomicity

- Test commit: `20ca5b29d29e2adc94053373ef4e90c68c6afd06`.
- Push workflow #24616 (run ID `50279489671`) completed with `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` failed. Both jobs expose no step records or log URLs (`steps: null`, `logs_url: null`); cause is unknown and no passing result is claimed.
- Plan update commit: `c17f4632a9a6feb807a9a803efe5d3d86a4a06a0`.
- CI remains non-blocking. Repeated no-log failures across consecutive commits are tracked as a runner/diagnostic investigation item, not assumed to be a source-code regression.


## 2026-12-18 implementation increment — Random malformed Variant descriptor record boundary

- [x] Extend the existing malformed Random Variant-array Get atomicity regression to assert that the stream position advances to the next fixed-record boundary after a complete record is read and its Variant descriptor is rejected.
- [x] Keep the assertion in `internal/interpreter/get_put_file_test.go`; no additional test file is introduced.
- [ ] Execute focused Get tests, `go test ./...`, race, vet, and gofmt on a functioning Go 1.23 runner. CI failures without assigned runners/step logs remain non-blocking and are not test-pass evidence.
- LP-03/LP-05/LP-06: closes one record-pointer observation gap for malformed complete Random Variant-array records. It does not establish full Get/Put protocol coverage.


## Validation log — Random malformed Variant descriptor record boundary

- Test commit: `28ec673e529e3a0039bf9e07950229fa0996b98a`.
- Push workflow #24628 (run ID `50280487286`) completed with both Go 1.23 jobs failed. GitHub returned `steps: null` and `logs_url: null` for both jobs; this does not establish a source-level test failure or a passing test result.
- Plan commits: `99a76168b12b17b8592769d9cbaf387404753bcf` and `309a1877565f394a0c3b6575e4bcd3c984399bc0`.
- CI remains non-blocking. Next: extend Random Get record-boundary checks to nested UDT/dynamic-array fields and continue the MS-VBAL §5.4.5.11 descriptor matrix audit. Keep all related Get/Put regressions in `internal/interpreter/get_put_file_test.go`.


## 2026-12-18 implementation increment — nested UDT Random Get decode failure

- [x] Add a Random Get regression for a parent UDT containing a nested UDT with a fixed ANSI String whose bytes fail the configured default ASCII codec.
- [x] Assert the nested String, nested scalar sibling, and parent trailing field all remain unchanged after decode failure.
- [x] Assert the complete fixed-length record has been consumed and the stream remains at the next record boundary.
- [x] Keep the regression in `internal/interpreter/get_put_file_test.go`; do not add another test file.
- [ ] Execute focused Get tests, `go test ./...`, race, vet, and gofmt on a functioning Go 1.23 runner; no passing result is claimed until execution is observed.
- LP-03/LP-05/LP-06: adds nested-UDT malformed text/atomicity/record-pointer evidence. This is one targeted matrix case, not complete UDT or VBA protocol coverage.


## 2026-12-18 implementation increment — Random dynamic UDT array decode failure

- [x] Add an integration regression for a Random dynamic UDT array whose first element contains an invalid fixed-String byte.
- [x] Assert descriptor-derived bounds, all existing element fields, and UDT declaration identity remain unchanged after decode failure.
- [x] Assert the complete descriptor-plus-payload record is consumed and the stream reaches the next record boundary.
- [x] Keep the case in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Run focused test, full Go suite, race, vet, and gofmt on a functioning Go 1.23 runner; do not claim a pass without execution evidence.
- LP-03/LP-05/LP-06: adds one dynamic UDT-array malformed-element atomicity and pointer case. Descriptor rank/bounds matrix and nested dynamic UDT array combinations remain open.


## Validation log — Random dynamic UDT array decode failure

- Test commit: `9efd8843127b289687c946378cc449d26bd5c8d7`.
- Push workflow #24636 (run ID `50280938536`) completed with both Go 1.23 jobs failed. GitHub again returned `steps: null` and `logs_url: null`; the failure cause is unavailable and must not be attributed to the source change without logs.
- Plan commits: `25c4485ed9088bca644f6576b06354b5938f558a` and `da2a20ef526db03470e169c31588dda23f40a11c`.
- CI remains non-blocking; no test pass is claimed. Next: add malformed/truncated descriptor and multi-dimensional bounds cases for dynamic UDT arrays, then cover Binary UDT array behavior where supported.


## 2026-12-18 implementation increment — dynamic UDT array descriptor matrix

- [x] Add malformed descriptor cases for short rank, zero rank, rank above the supported limit, truncated dimension metadata, zero-sized dimensions, VBA Long upper-bound overflow, and truncated element payload.
- [x] Add a two-dimensional dynamic UDT array decode case with non-zero/negative lower bounds and verify all decoded element values and both dimensions.
- [x] Keep descriptor and Random Get regressions consolidated in `internal/interpreter/get_put_file_test.go`.
- [ ] Execute focused tests, full Go suite, race, vet, and gofmt on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05: strengthens descriptor validation and multidimensional dynamic UDT array evidence. It does not close Binary UDT array parity or the complete VBA protocol matrix.


## Validation log — dynamic UDT array descriptor matrix

- Test commit: `826cf68b2b36d9ceda5d1c9b4d542e47b1d5ff58`.
- Push workflow #24641 (run ID `50281106009`) completed with both Go 1.23 jobs failed; GitHub returned `steps: null` and `logs_url: null` for both jobs. The cause remains unavailable. No test pass is claimed.
- Plan commits: `75ce428ce31bed7eb6f54ebbc5f0fa0b90eb0efd` and `de1ca28dd8e52cd770d1252e7ead585f95b91f31`.
- CI remains non-blocking. Next: audit Binary-mode UDT arrays and test malformed descriptor behavior through the public Get path, then revisit whether the current descriptor representation is a documented compatibility behavior or an implementation-specific extension.


## 2026-12-18 implementation increment — Binary/Random fixed UDT array partial-read atomicity

- [x] Add a shared-mode integration regression for Binary and Random Get of a fixed UDT array with a stream that returns a partial payload and then EOF.
- [x] Assert the destination array retains its original negative lower bound and every field of every element after the failed read.
- [x] Keep the test in `internal/interpreter/get_put_file_test.go`, beside the existing UDT Get/Put protocol cases.
- [ ] Execute the focused test and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: adds fixed UDT array short-read atomicity evidence for both Binary and Random. Malformed value decoding after a complete array payload and public dynamic UDT descriptor Get cases remain open.


## Validation log — Binary/Random fixed UDT array partial-read atomicity

- Test commit: `ece00c38aa851da43eaf5d9d8742b5b906e1f71e`.
- Push workflow #24646 (run ID `50281342763`) completed with both Go 1.23 jobs failed. GitHub returned `steps: null` and `logs_url: null` for both; cause unavailable, no test pass claimed.
- Plan commits: `57759aa4d3ae0a8b833ed959698d4d2f16836491` and `ff82b47873f87b4e7b2c5f80d23ab5d9bb455d07`.
- CI remains non-blocking. Next: verify Binary and Random dynamic UDT-array error behavior through public Get statements, including malformed descriptors and complete-payload field decode errors.


## 2026-12-18 implementation increment — public Random Get malformed dynamic UDT descriptor

- [x] Exercise a zero-rank dynamic UDT-array descriptor through the public Random `Get` statement, not only the decoder helper.
- [x] Assert malformed input leaves existing array bounds, element values, and UDT declaration identities unchanged.
- [x] Assert the complete fixed-length Random record is consumed and the stream reaches the next record boundary despite decode failure.
- [ ] Run focused and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: closes one public Random malformed-descriptor case. Binary dynamic UDT-array support/semantics and the remaining malformed descriptor matrix through public Get remain open.


## Validation log — public Random malformed dynamic UDT descriptor

- Test commit: `34162966c8a692412e09d0fa23c2dfe20903436b`.
- Push workflow #24651 (run ID `50281602811`) completed with both Go 1.23 jobs failed. GitHub returned `steps: null` and `logs_url: null`; failure cause unavailable and no test pass is claimed.
- Plan commits: `6b27b9806f9874a2d7a481fe7e594514f18ba30c` and `50bb915d4983a8ddf1f139d3475f41cccdb03401`.
- CI remains non-blocking. Next: public Get coverage for additional descriptor corruption (rank truncation, excessive rank, dimension overflow/truncation), then investigate Binary dynamic-array protocol semantics before asserting parity.


## 2026-12-18 implementation increment — public Random dynamic UDT descriptor corruption matrix

- [x] Cover truncated rank, rank above 60, truncated dimension descriptor, zero dimension count, and VBA Long upper-bound overflow through the public Random `Get` statement.
- [x] For each malformed descriptor, assert the pre-existing dynamic array bounds, element values, and UDT identities remain unchanged.
- [x] For each malformed descriptor, assert the fixed-length Random record is consumed to its record boundary.
- [ ] Run focused and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: extends public Random descriptor failure coverage. Other dimension/product overflow cases, Binary dynamic UDT array semantics, and normative specification confirmation remain open.


## Validation note — descriptor overflow fixture correction

- Test commit: `06f00c3552c32a34f796b3f3cfed885f30e4e1e1`; follow-up fixture correction: `387287a00decc4b2bb826906193af6ae7394e6ab`.
- Corrected the upper-bound overflow fixture to use a dimension count of 2 with lower bound `INT32_MAX`; count 1 would end exactly at `INT32_MAX` and would not exercise overflow.
- Workflow #24656 (run ID `50281808581`) for the initial matrix commit failed in both Go 1.23 jobs; GitHub exposed no steps/logs. The fixture correction commit has no associated workflow run in the returned push runs, so validation remains unverified.


## 2026-12-18 implementation increment — public Random multidimensional UDT element-count overflow

- [x] Add a public Random `Get` malformed descriptor case with two individually valid dimensions whose product exceeds the host slice capacity.
- [x] Keep the declared destination array intact and verify original bounds, values, UDT identities, and record-boundary advancement on failure.
- [ ] Run focused and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: adds public-path coverage for descriptor-derived element-count overflow. Binary dynamic UDT member semantics are now covered in both modes; full normative clause-by-clause mapping remains open.


## 2026-12-18 implementation increment — public multidimensional dynamic UDT Random round trip

- [x] Exercise a two-dimensional dynamic UDT array through public Random `Put` and `Get` statements.
- [x] Assert the serialized rank/count/lower-bound descriptor bytes, including non-zero and negative lower bounds.
- [x] Verify reconstructed bounds, all four element values, and each element's UDT declaration identity.
- [ ] Run focused and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: extends public protocol-path coverage from one-dimensional to multidimensional dynamic UDT arrays.

## Binary versus Random dynamic UDT array audit

- [x] Confirm existing public-path coverage for fixed-layout UDT arrays in both Binary and Random modes.
- [x] Confirm the specialized dynamic UDT rank/bounds descriptor encoder/decoder is documented and exercised as a UDT-member representation in both Random and Binary modes.
- [ ] [x] Determine and document normative Binary-mode dynamic UDT array behavior; UDT-contained dynamic arrays retain their descriptor in Binary mode, unlike top-level arrays.
- [ ] Map these behaviors to authoritative VBA/VBA file-I/O protocol clauses; implementation tests alone do not establish normative 100% coverage.

## Validation log — multidimensional dynamic UDT descriptor overflow

- Test commit: `dd56393b2b3f742b07f43acfe5b6795807f13102`; Workflow #24662 (run ID `50282050070`) completed with both Go 1.23 jobs failed. GitHub returned no job steps or logs; failure cause is unknown.
- The follow-up multidimensional round-trip test commits are `af72e08c3b7878a15e2ab399f2979903ddc91a2c` and `0ba43fc31afd39619b5121b225e983907586d4fe`. No push workflow was returned for the latest test commit; validation remains unverified.
- CI failures remain non-blocking; no passing test run is claimed.


## 2026-12-18 implementation increment — nested UDT fields in dynamic Random arrays

- [x] Add a public Random `Put`/`Get` round trip for a dynamic array whose UDT element contains a nested UDT field and a trailing scalar field.
- [x] Assert descriptor bytes and negative lower-bound reconstruction.
- [x] Verify nested child values, parent scalar values, and parent UDT identity for every element.
- [ ] Run focused and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: extends dynamic UDT record coverage to nested UDT fields. Nested dynamic-array fields and authoritative clause mapping remain open.


## 2026-12-18 implementation increment — Binary dynamic nested-UDT array member parity

- [x] Extend the existing dynamic nested-UDT array stream-layout test to exercise both Binary and Random encoding/decoding.
- [x] Assert identical UDT member bytes, including the rank/bounds descriptor and nested UDT payloads.
- [x] Verify multidimensional bounds, nested element values, following-member values, exact consumed-byte count, and preservation of trailing Binary bytes.
- [x] Reject every truncated Binary prefix; retain the test in `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Execute focused tests, `go test ./...`, race, vet, and gofmt on an assigned Go 1.23 runner. No passing result is claimed until execution is observed.
- Protocol basis: MS-VBAL §5.4.5.11 specifies that UDT members are written in declaration order for Binary and Random, and the member values use the corresponding Binary File Data Formats / Variant Data File Type Descriptors. The Office VBA Put remarks explicitly state that Binary mode inherits the Random rules except for file positioning/padding and top-level array/string differences; UDT-contained dynamic arrays retain their descriptor.
- References: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca and https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement
- Test commit: `94e47730867a4c16fcc5f18ccff60f2a9c844da8`.


## 2026-12-18 implementation increment — malformed dynamic nested-UDT descriptors in both file modes

- [x] Reuse the existing malformed dynamic nested-UDT descriptor matrix; run every case through both `DecodeRandom` and `DecodeBinary`.
- [x] Cover missing/zero/excessive rank, truncated dimension metadata, zero dimension size, VBA Long upper-bound overflow, excessive dimension product, absent child payload, and truncated child payload.
- [x] Keep all related cases in `internal/interpreter/vba_udt_layout_test.go`; no additional test file.
- [ ] Runtime execution remains unverified because the current GitHub Actions jobs fail before runner allocation; no test pass is claimed.
- Protocol basis: UDT member dynamic arrays carry a descriptor of `2 + 8 * NumberOfDimensions` bytes in both Random and Binary modes; Binary inherits Random UDT member rules. See MS-VBAL Put/Get and the VBA language specification.
- References: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca ; https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement ; https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/get-statement
- Test commit: `40a27cd662e35c69f3e48492238696b2a84410da`.


## 2026-12-18 implementation increment — Binary dynamic Variant arrays inside UDT members

- [x] Extend the existing dynamic Variant-array UDT test to decode the Binary stream, not merely compare Binary/Random encoded bytes.
- [x] Verify all 13 supported scalar Variant subtypes, subtype identity and values, original array bounds, following UDT member, exact consumed byte count, and trailing sentinel preservation.
- [x] Run malformed Variant element descriptor cases through both Binary and Random UDT decoders (truncated descriptor, unknown descriptor, reserved unsupported descriptor).
- [x] Keep all related cases consolidated in `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Runtime validation remains pending; GitHub Actions currently fails before runner allocation. No passing test result is claimed.
- Normative basis: MS-VBAL §5.4.5.11 says UDT members are serialized in declaration order in both Binary and Random modes; the Office VBA Get remarks state Binary mode inherits Random rules, with exceptions for arrays and variable-length strings that are *not* UDT elements. Dynamic arrays within UDT members therefore retain their descriptor; Variant elements retain their two-byte subtype descriptor. References: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca and https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/get-statement
- Test commit: `ae7482ff189b8c1480a77fc5955b1677745cee23`.


## 2026-12-18 implementation increment — multidimensional Binary dynamic Variant UDT arrays

- [x] Extend the existing multidimensional dynamic Variant-array UDT test to execute a successful Binary decode, not only Binary truncation rejection.
- [x] Verify two-dimensional bounds, row-major element values and subtypes, following UDT member, exact consumed byte count, and trailing sentinel preservation.
- [x] Retain exhaustive truncated-prefix checks for both Binary and Random decoders in the same test.
- [x] Keep all related cases in `internal/interpreter/vba_udt_layout_test.go`; no new test file.
- [ ] Runtime validation remains unverified; recent Actions jobs fail before runner allocation. No passing test result is claimed.
- Protocol basis: MS-VBAL Put Statement specifies the Binary exceptions for top-level arrays and strings, while explicitly retaining the descriptor for a dynamic array inside a UDT. See <https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement> and <https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/aaee9b48-168f-4cfe-95d1-14c5cc427b69>.
- Test commit: `16d13b9b9be4f03ccb12a51965b7ff0fa616c4c4`.


## 2026-12-18 implementation increment — dynamic String arrays in UDTs, Binary and Random

- [x] Extend the existing dynamic String-array UDT boundary test to round-trip the maximum supported ordinary 16-bit length through Binary mode, verifying the following UDT field and exact stream consumption.
- [x] Extend dynamic String-array parity/truncation coverage to both Random and Binary decoders, checking every truncated prefix is rejected without reporting partial consumption.
- [x] Verify successful Random decoding, array bounds, element values, and trailing sentinel preservation alongside the existing Binary decode.
- [x] Keep the cases consolidated in `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Runtime test execution remains unverified; CI runner failures do not block further protocol work.
- Normative basis: Microsoft VBA Put/Get documentation states that Binary mode inherits Random rules for strings that are elements of UDTs; the no-length-prefix exception applies only to variable-length strings that are not UDT elements. The UDT string array's element-level 16-bit length prefixes therefore remain in Binary mode. See https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement and https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/get-statement.
- Test commit: `dfca161bab641ed5ddf5c5ee8ef5919d16bc30ae`.


## 2026-12-18 implementation increment — Binary Variant String length descriptor correction

- [x] Correct Variant String serialization so the two-byte string-length descriptor is retained in both Random and Binary modes, after the two-byte VarType descriptor.
- [x] Correct Variant String decoding to consume the length-prefixed payload in both modes; keep the no-length Binary exception scoped to standalone variable-length String variables.
- [x] Add codec-level Binary/Random wire-format, round-trip, exact-consumption, and trailing-sentinel coverage.
- [x] Update public source-level Binary Put/Get expectations, including a pre-sized destination and Windows-1252 payload; preserve the distinct top-level String Binary test that has no length prefix.
- [x] Remove a duplicate Go test function declaration in the same public file while retaining both destination initialization scenarios under distinct test names.
- [ ] Runtime validation remains unverified. GitHub Actions jobs have been failing before runner allocation; CI failure does not block continued implementation.
- Normative basis: Microsoft VBA Put/Get documentation separately specifies the Variant VarType descriptor and the two-byte String length for a Variant of VarType 8. The Binary exception removes the length descriptor for a variable-length String variable that is not a UDT element; it does not remove the Variant String payload's own length field. References: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement and https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/get-statement.
- Implementation commits: `d06f0f4b865efdc6e1d283a36a7ed065999ca2c7`, `41f636c741e45052ec46098177aad02af65681c4`, `878966b9769eb780a411ef47bcb5c759954a46f9`, `623ff6d94b3d4b7f7fe03f4814bde7e918d7f844`, `a31cfad24e98f4afe8e4243646c20f4aee3df87f`.


## 2026-12-18 protocol clarification — Variant String mode-specific framing (supersedes prior increment)

- [x] Reconcile the Office VBA Put/Get help text with the normative MS-VBAL §5.4.5.11 Variant Data File Type Descriptors and Binary File Data Formats table.
- [x] Apply the normative mode-specific rule: Variant String emits/consumes the two-byte VarType descriptor in both modes; its String payload has a 16-bit length prefix in Random mode and no length prefix in Binary mode.
- [x] Restore the Binary Variant String codec behavior; retain Random length-prefixed behavior.
- [x] Add a focused codec test asserting both exact wire layouts, round-trip values, exact consumption, and trailing sentinel preservation.
- [x] Align public Binary Put/Get and Windows-1252 fixtures with the normative Binary layout; keep the Random Windows-1252 fixture length-prefixed.
- [x] Rename a duplicate public test function so both destination initialization cases remain covered without duplicate Go declarations.
- [ ] Runtime validation is still pending; CI jobs fail before runner allocation. No passing test result is claimed.
- Normative authority: MS-VBAL §5.4.5.11 explicitly tables the Variant String payload as length-prefixed in Random and unprefixed in Binary. The earlier increment's claim that Binary Variant String retains the length prefix is superseded and must not be used as protocol guidance. See https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca.
- Corrective commits: `b13dc259c7d78836640324285c354be25c7aeb54`, `85ef5118ad2a4a0018353e9a85437dfbe09f168f`, `85d75a5cad3a4505b0aef72526f69c43dfa52a4a`, `e949e6a81461a7ef831311f742c805b82c4144d8`.


## 2026-12-18 test refinement — Binary Variant String destination sizing

- [x] Ensure the public Binary Variant String Get test initializes a String-valued Variant destination with the known payload width before reading, because Binary framing has no payload length descriptor.
- [x] Preserve the separate Random Variant String case that can initialize from Empty because Random framing carries the 16-bit length.
- [x] Keep the public test in `internal/interpreter/get_put_file_test.go`; no additional test file.
- [ ] Runtime execution remains pending a functioning CI runner.
- Follow-up commit: `bb13111a3c9b031fd06c956743be5021a5c407b8`.


## 2026-12-18 implementation increment — Variant String truncation matrix

- [x] Extend the existing `TestVBAFileVariantStringUsesModeSpecificLengthDescriptor` to exhaust every strict prefix of the exact Binary and Random wire records.
- [x] Verify all truncated prefixes fail without reporting partial byte consumption.
- [x] Retain exact mode-specific wire bytes, successful round-trip, exact consumed length, and trailing sentinel checks.
- [x] Keep tests consolidated in `internal/interpreter/vba_variant_file_codec_test.go`; no new test file.
- [ ] Runtime test execution remains unverified because Actions jobs fail before runner allocation.
- Normative basis: MS-VBAL §5.4.5.11 Variant String file representation and the Binary/Random exceptions. See https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca.
- Test commits: `a5e8ca8274f27975b2a740cd8a734dedea1d06fa`, `671a2dc5318b6997086b5fdc8d9477a7fa80eeaf`.


## 2026-12-18 implementation increment — Variant String array mode framing

- [x] Add a two-element Variant-array fixture with non-zero lower bound and unequal String lengths.
- [x] Assert exact Binary element records: each element has its own two-byte VarType descriptor and no String length prefix.
- [x] Assert exact Random element records: each element has its own two-byte VarType descriptor and 16-bit String length prefix.
- [x] Decode both modes and verify row-major element values and preserved destination bounds via non-zero lower bound lookups.
- [x] Exercise every strict prefix of each encoded array and require decode failure.
- [x] Consolidate coverage in `internal/interpreter/vba_variant_file_codec_test.go`; no new test file and no runtime behavior change.
- [ ] Runtime test execution remains unverified; previous Actions jobs failed before runner allocation.
- Normative basis: MS-VBAL §5.4.5.11 Variant String payload framing differs between Random and Binary; array elements use per-element Variant descriptors. https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca.
- Test commit: `c2de146e88e5ca01d8d2daa485b124a6dc0fddb0`.


## 2026-12-18 implementation increment — Multidimensional Variant String arrays

- [x] Add 2-D Variant String array fixtures with mixed lower/upper bounds and four unequal String lengths.
- [x] Verify Binary and Random round trips at every coordinate, exercising row-major traversal and destination-bound preservation.
- [x] Truncate the final element in each mode after an earlier prefix has decoded; require the decoder to return an error.
- [x] Verify the caller's destination array remains unchanged after a late-element failure (no partial result is published).
- [x] Keep tests in `internal/interpreter/vba_variant_file_codec_test.go`; no new test file and no runtime code change.
- [ ] Runtime execution remains unverified; recent Actions jobs have failed before runner allocation.
- Test commit: `d1caa09f903316d24d17a4dc1ee0128b3caded77`.


## 2026-12-18 implementation increment — Adjacent Variant String array records

- [x] Add adjacent, differently sized Variant String array records in a single byte stream.
- [x] Exercise Binary and Random framing with distinct lower bounds and unequal String lengths.
- [x] Decode each record from its exact byte range and verify the following record remains independently decodable.
- [x] Verify the encoded byte ranges are unchanged; this is a codec-level boundary test, not a claim about stream cursor behavior in the public Get statement.
- [x] Reuse `internal/interpreter/vba_variant_file_codec_test.go`; no additional test file or runtime change.
- [ ] Runtime test execution remains unverified pending a functioning Actions runner.
- Test commit: `542e8cfe5fee8992d87a6470c130f0db7a3f4014`.


## 2026-12-18 implementation increment — Successful Random Get cursor boundary

- [x] Add a successful Random Get cursor test for out-of-order explicit record reads (2, 1, 3).
- [x] Verify each read returns exactly the selected fixed-length record.
- [x] Verify the stream cursor after each successful read is the byte offset immediately following that record, i.e. the next record boundary.
- [x] Reuse `internal/interpreter/binary_file_io_test.go`; no new test file and no runtime behavior change.
- [ ] Runtime execution remains unverified until a GitHub Actions runner executes the test jobs.
- Test commit: `52c52a82bf57b807e24586357a1841df1de9576b`.


## 2026-12-18 implementation increment — partial Random Get cursor boundary

- [x] Extend the existing `internal/interpreter/binary_file_io_test.go` with a truncated second-record read (record 2 of a 4-byte Random stream).
- [x] Assert the returned partial payload contains only bytes actually read and the stream cursor remains at the actual EOF position, rather than being reset to the record start or advanced to a synthetic next-record boundary.
- [x] Keep the regression alongside the existing Random Get cursor and short-read tests; no new test file.
- [ ] Execute the focused test and full Go suite on a functioning runner. No test pass is claimed until executable output is available.
- Protocol scope: this verifies provider-consumed stream position for a failed Random Get. It does not claim that an incomplete record is successfully decoded or assigned.
- Test commit: `efcc5603052f41e85b03e9a7039f2920ef8e6f5e`.


## 2026-12-18 implementation increment — implicit Random record progression

- [x] Add a source-level regression proving Random Put with an omitted record number uses the current record and advances to the following record.
- [x] Verify a mixed explicit/implicit three-record write produces the exact little-endian Long payloads at consecutive fixed-length boundaries.
- [x] Rewind with Random Seek and perform three omitted-record Gets; verify values are read in order and the underlying byte cursor finishes at the third record boundary.
- [x] Consolidate the test in `internal/interpreter/get_put_file_test.go`; no additional test file.
- [ ] Runtime execution remains unverified until a functioning Go runner is available.
- Normative basis: MS-VBAL §5.4.5.12 specifies that an omitted Get record number behaves as the current file-pointer-position; §5.4.5 defines Random files as fixed-size numbered records. See https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca and https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/2fd9c1be-0d9a-4b29-b5ac-c9d51ce483cf.
- Test commit: `c998e4744ab7852d7b9d04d3c12c603a5012f84d`.


## 2026-12-18 implementation increment — explicit-to-implicit Random Get progression

- [x] Add a source-level test that writes three numbered Random records, explicitly Gets record 2, then omits the record number on the next Get.
- [x] Verify the omitted Get selects record 3 (the record following the explicit selection), not record 1 or record 2.
- [x] Verify the stream ends at the byte boundary after record 3.
- [x] Consolidate in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Runtime execution remains unverified pending a working CI runner.
- Test commit: `65253e99f010bb75a0108a21d1be2cc0cb2ac2cb`.


## 2026-12-18 implementation increment — Random Seek and implicit Get

- [x] Add a source-level fixture with three fixed-length Random records and seek directly to record 2.
- [x] Verify the first omitted-record Get reads record 2 and the following omitted Get reads record 3.
- [x] Verify the final byte cursor is exactly the boundary after record 3.
- [x] Keep the regression in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Runtime execution remains unverified pending a functioning CI runner.
- Test commit: `66ce43ad2b9597c1b5734fa70bd9b14f1f99fc8f`.


## 2026-12-18 implementation increment — Random sparse extension and EOF boundary

- [x] Add a source-level regression that seeks beyond the current end of a Random file and performs an omitted-record Put at record 4.
- [x] Verify the file extends to the full fixed-record boundary and the intervening unwritten records read as zero-filled bytes.
- [x] Verify a Get of the immediately following record returns `io.EOF` without moving the stream beyond the actual EOF.
- [x] Consolidate the regression in `internal/interpreter/binary_file_io_test.go`; no additional test file.
- [ ] Runtime execution remains unverified pending a functioning CI runner.
- Test commits: `2aa5c53d637d2add824d57981c7b926c96f38835`, `0cfb05223a3ce7f4a42d439a7f3f67d4cf156ee3`.


- Fixture correction: source-level implicit Put and required runtime import were finalized in `ec611a443d41c0d39b1b3bd5774116cb86b25860`; this supersedes the intermediate direct-API fixture in the earlier test commits.


## 2026-12-18 implementation increment — Random access-mode enforcement

- [x] Cover Random Get rejection when the file is opened write-only.
- [x] Cover Random Put rejection when the file is opened read-only.
- [x] Assert both failures preserve the interpreter's `ErrBadFileMode` classification.
- [x] Keep both subtests in `internal/interpreter/binary_file_io_test.go`; no new test file.
- [ ] Runtime execution remains unverified because no Actions runner has executed the commit.
- Test commit: `1b42c322061fa3c712eed8a1e194faa254d2b561`.


## 2026-12-18 implementation increment — Random record-length bounds

- [x] Cover zero and negative record lengths as invalid values.
- [x] Cover the minimum supported length (1).
- [x] Cover the maximum signed 16-bit length (`math.MaxInt16`).
- [x] Cover rejection immediately above the maximum.
- [x] Consolidate boundary cases in `internal/interpreter/binary_file_io_test.go`; no new test file.
- [ ] Runtime execution remains unverified; no Actions runner result is available.
- Test commit: `b05b37befc6c808fe09c9ff55f18fb813fec26d0`.


## 2026-12-18 implementation increment — Random record EOF versus truncation

- [x] Distinguish a Get beginning in an empty file from a Get beginning exactly at EOF: both return `io.EOF` with no payload.
- [x] Distinguish a record with a non-empty truncated suffix: it returns `io.ErrUnexpectedEOF` and preserves the consumed prefix.
- [x] Assert the stream cursor remains at the actual EOF for all three cases.
- [x] Consolidate cases in `internal/interpreter/binary_file_io_test.go`; no new test file.
- [ ] Runtime execution remains unverified because no Actions runner result is available.
- Test commit: `6995217d2f6fc1115b17e55ba94963a4e8020590`.


## 2026-12-18 implementation increment — Binary/Random error-mapping parity

- [x] Add a shared matrix proving Binary Get and Random Get both classify a read beginning at EOF as `io.EOF` and a truncated read as `io.ErrUnexpectedEOF`.
- [x] Assert both read modes map both EOF forms to VBA error 62 (Input past end of file).
- [x] Add a shared short-write matrix proving Binary Put and Random Put both preserve `io.ErrShortWrite` and map it to VBA error 61 (Disk full).
- [x] Keep parity coverage in `internal/interpreter/binary_file_io_test.go`; no new test file.
- [ ] Runtime execution remains unverified; no Actions run is attached to the current main commits.
- Test commits: `9bf6c7f6dcef89cac6cbb71787c926632ef2a1ed`, `66495e0ca4b9418c7fb9e1fa7c563fc9f6f95575`.


## 2026-12-18 implementation increment — Random short Put at file boundaries

- [x] Add a consolidated table test for short payload writes into an existing record, verifying the unwritten remainder and later records remain unchanged.
- [x] Cover a short payload written at the current EOF, verifying file length grows only by the payload while the stream cursor advances to the next fixed-record boundary.
- [x] Cover a sparse write beyond EOF, explicitly recording the current memory-provider zero-filled gap as implementation behavior rather than asserting it as a VBA language guarantee.
- [x] Assert final file bytes and stream cursor for every boundary case.
- [x] Keep the cases in `internal/interpreter/binary_file_io_test.go`.
- [ ] Runtime execution remains unverified; no Actions run is attached to this commit.
- [ ] Protocol mapping follow-up: compare the exact Random padding and record-buffer rules with the Microsoft Get/Put statement documentation before changing serialization or buffer semantics.
- Test commit: `95b36d21992a2da596e88f63a16869a13269d987`.
- Reference: [Microsoft VBA Put statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement) and [Get statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/get-statement).


## 2026-12-18 implementation increment — Random Get/Put/Seek record-number Long range

- [x] Enforce the positive signed 32-bit VBA Long range for Random record numbers in the shared `randomRecordOffset` validation path used by Get, Put, and Seek.
- [x] Add boundary coverage for record 1, the maximum legal record number, the maximum Len value, and values above the VBA Long limit, including MaxInt64 and non-positive values.
- [x] Add public API regressions proving Get, Put, and Seek reject an out-of-range record before changing the stream cursor or file contents.
- [x] Keep all Random file-position tests in the existing `internal/interpreter/binary_file_io_test.go`; no new test file.
- [ ] Run focused Random file-I/O tests and the full Go 1.23 suite on a functioning runner. Actions run #24746 fails before runner assignment (`runner_id=0`, `steps=[]`); this is infrastructure failure evidence, not a test result.
- Protocol basis: MS-VBAL defines Get/Put `recnumber` as Variant (Long), and Seek positions are Let-coerced to Long; file-pointer positions are in the inclusive range 1..2,147,483,647. References: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/get-statement ; https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement ; https://download.microsoft.com/download/0/a/6/0a6f7755-9af5-448b-907d-13985accf53e/%5Bms-vbal%5D.pdf#page=102 and #page=200.
- Implementation commit: `853cc2e908e35ed778a3c57819f6fb5b528e37bc`; test commit: `3a429fb00712c4596a1f2fc745bc6aefff45fc9e`.


## 2026-12-18 implementation increment — Random Put record-length mismatch matrix

- [x] Consolidate short, exact, and overlong Random Put payload cases into one table-driven regression in the existing `internal/interpreter/binary_file_io_test.go`.
- [x] Verify a short payload preserves the existing remainder of its fixed-size record and advances the stream to the next record boundary.
- [x] Verify an exact-length payload replaces the full record and advances to the next record boundary.
- [x] Verify an overlong payload returns `ErrBadRecordLength` / VBA error 59 before seeking or mutating the file; the pre-existing stream cursor and all file bytes remain unchanged.
- [x] Keep the cases in the existing Binary/Random file-I/O module test file; no new test file.
- [ ] Execute the focused test and full Go 1.23 suite when a runner is available. Latest known Actions runs fail before runner assignment (`runner_id=0`, `steps=[]`); no test pass is claimed.
- Normative basis: Microsoft VBA Put statement specifies that Random-mode payloads shorter than Len advance on fixed record boundaries, preserve intervening file-buffer contents, and payloads longer than Len cause an error. https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement
- Test commit: `092f00cd232ae6b9ad34ea0ed44df5baf25c4c82`.


## 2026-12-18 implementation increment — Random Loc/Seek record-position semantics

- [x] Add one grouped regression in `internal/interpreter/binary_file_io_test.go` for the distinct Random-mode meanings of Loc and Seek.
- [x] Verify Loc reports the last completed/read record (0 before the first record, 1 at the start of record 2, 2 after reading record 2).
- [x] Verify Seek with no position reports the next record to be read/written (1 initially, 2 at the start of record 2, 3 after reading record 2).
- [x] Verify explicit Random Seek positions the stream at the requested 1-based record and a subsequent Get consumes that record.
- [ ] Execute focused and full Go 1.23 tests when a runner is available; no test pass is claimed.
- Normative references: Microsoft VBA Loc function (Random returns the last record read/written) https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/loc-function ; Seek function (Random returns the next record) https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/seek-function .
- Test commit: `b848e6ae3de1371676dae1760e42dcd8aadee736`.


## 2026-12-18 implementation increment — Random Put explicit-to-implicit record progression

- [x] Add statement-level coverage for explicit `Put #file, 3, value` followed by implicit `Put #file,, value`.
- [x] Verify the second Put targets record 4, preserving sparse zero-filled records 1–2 and the first payload in record 3.
- [x] Verify the final stream cursor is byte offset 16, the start of record 5.
- [x] Keep the regression in the existing `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused Random Get/Put tests and the full Go suite on a functioning runner; no pass is claimed.
- LP-03/LP-05: closes this explicit-to-implicit statement-level pointer case only. Full Random protocol coverage, record padding, remaining coercion/type combinations, and reference-runtime validation remain open.


## Validation log — explicit Random Put record progression

- Test commit: `5105a07443f1349eb6d7b3e50cc08376d4e3e2fc`.
- Push Actions run #24756 (`50288428195`) completed with both Go 1.23 Linux test and Windows native Automation jobs failed; both jobs returned `steps: null` and no log URLs. This is runner/job-startup evidence only, not a source-level test result.
- The new regression remains execution-unverified. CI remains non-blocking; continue with the next protocol gap and retry validation when a runner exposes executable steps.


## 2026-12-18 implementation increment — exhaustive Variant file descriptor domain

- [x] Exhaust all 16-bit Variant file descriptor values (0x0000 through 0xFFFF).
- [x] Verify only the explicitly defined descriptor map is recognized; undefined and reserved descriptors must produce the unknown-descriptor error.
- [x] Keep the test in the existing `internal/interpreter/vba_variant_file_codec_test.go`; no new test file.
- [ ] Execute focused Variant codec tests and the full Go suite on a functioning runner; no test pass is claimed.
- LP-03/LP-06: exhaustive descriptor recognition only; recognized subtype payload conformance remains a separate matrix.


## Validation log — exhaustive Variant descriptor domain

- Test commit: `75885bb2b520e9c501e8ee8d5b1bccb9f1c0acc4`.
- Push Actions run #24762 (`50288747394`) completed with both Go 1.23 test and Windows native Automation jobs failed; both jobs exposed `steps: null` and no log URLs.
- This is runner/job-startup evidence, not a source-test result. The exhaustive regression remains execution-unverified; no pass is claimed and CI remains non-blocking.


## 2026-12-18 implementation increment — exhaustive Windows-1250 byte-domain validation

- [x] Add a complete 0x00..0xFF codec test to the existing `internal/interpreter/vba_binary_codec_test.go`.
- [x] Require exact byte-for-byte round trips for every defined Windows-1250 byte and strict rejection of every undefined byte.
- [x] Verify unmappable Unicode scalars (including supplementary-plane input) and malformed UTF-8 are rejected.
- [ ] Execute the focused codec test and full Go suite on a functioning runner; source-level test execution is not yet verified.
- LP-02 progress: Windows-1250 now has exhaustive byte-domain regression coverage alongside Windows-1251/1252. Host ACP discovery, multibyte code pages, reference-runtime validation, and context integration for any remaining serialization paths remain open.
- Test commits: `03dba8b4755d222eca981292af3e9fb16c457ba7`, `b148ac03afa56972aff04f904906e38161003605`.


## 2026-12-18 implementation increment — reject malformed Unicode from host text codecs

- [x] Validate that host codec Decode results are valid UTF-8 before constructing a VBA String value.
- [x] Add malformed-codec regression to the existing `internal/interpreter/vba_binary_codec_test.go`.
- [x] Remove the redundant Windows-1250 exhaustive test added in the preceding increment; the existing `TestVBAWindows1250FileTextCodecRoundTripsCompleteByteTable` already covers all 256 byte values and malformed/unmappable cases.
- [ ] Execute focused and full Go tests on a functioning runner; no pass is claimed.
- LP-02: closes a host-codec boundary validation hole; does not claim complete host ACP discovery or multibyte code-page support.
- Commits: `4230f706e59180024ae507d5ef68dc27882a6a6f`, `21b5645585292c17a23c6faad031848f369a1658`, `cd0cebe6fc1c8b9b4683a3adc3962e1cc7ade9c7`.

## Protocol clarification — Random string 0xFFFF length marker

- MS-VBAL Put Statement §5.4.5.11 says Random-mode String values longer than 64 KB use the two-byte marker `FF FF`; the published table does not define the subsequent extended-length byte layout.
- The current implementation limit of 65,526 characters follows the MS-VBAL recommendation that an implementation string limit be no greater than 2^16-10, so values requiring the extended marker are outside this implementation limit. The decoder explicitly rejects `0xFFFF`.
- [ ] Keep extended-length wire-format support open until an authoritative source or reference-runtime observation establishes the exact trailing descriptor layout and interoperability behavior. Do not guess a length width or endianness.
- Normative reference: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca

- [x] Apply the same valid-UTF-8 boundary to fixed-length UDT String decoding; add regression in the existing `internal/interpreter/vba_udt_layout_test.go`.
- Additional commits: `dfa23cca434bc9a6b39a832e9715c9188c3a8499`, `3b605763366da1cc624df335a8dfcc8187fd2a20`.

## 2026-12-18 implementation increment — Binary scalar Variant descriptor round-trip matrix

- [x] Extend the existing `internal/interpreter/vba_variant_file_codec_test.go` with Binary-mode round-trip coverage for every currently supported scalar Variant subtype: Empty, Null, Integer, Long, Single, Double, Currency, Date, String, Error, Boolean, Decimal, and LongLong.
- [x] Assert each exact 16-bit descriptor, decoded subtype/value, exact consumed extent, and preservation of a following-record sentinel.
- [x] Initialize the Binary String destination to the known payload width because Binary Variant String has no length prefix.
- [x] Keep the test in the existing Variant file-codec test module; no new test file.
- [ ] Execute the focused Variant codec tests and full Go suite on a functioning Go runner; source is committed but execution remains unverified.
- LP-03/LP-06: closes the Binary successful-round-trip matrix for all scalar descriptors already supported by the codec. It does not claim full array/UDT/type-coercion or normative protocol coverage.
- Test commit: `9f17414eea44c60ef101626f62ca334f80645a05`.

## 2026-12-18 implementation increment — Random scalar Variant descriptor round-trip matrix

- [x] Add a consolidated Random-mode scalar Variant round-trip matrix to the existing `internal/interpreter/vba_variant_file_codec_test.go`.
- [x] Cover all 13 currently supported scalar subtypes and assert each exact 16-bit descriptor.
- [x] Verify decoded subtype/value, exact consumed bytes (including Random String's 16-bit byte-length prefix), and preservation of following-record sentinel bytes.
- [x] Keep the tests beside Binary Variant descriptor cases; no new test file.
- [ ] Execute focused codec tests and full Go 1.23 suite on a functioning runner; source committed, execution not verified.
- LP-03/LP-06: closes successful scalar descriptor round-trip coverage in both Binary and Random modes. Does not establish all array/UDT combinations, malformed payload coverage, or 100% protocol conformance.
- Test commit: `f5bf4f1a9fff5d22712e07640aa4609f2d8872d6`.

## 2026-12-18 implementation increment — malformed complete Variant array element atomicity

- [x] Add `TestVBAFileVariantArrayDecodeIsAtomicOnMalformedCompleteElement` to the existing `internal/interpreter/vba_variant_file_codec_test.go`.
- [x] Cover Binary and Random arrays where the first Variant element is fully valid and the second element has an undefined 16-bit descriptor.
- [x] Assert a failed decode leaves every pre-existing destination element unchanged; no new test file.
- [ ] Execute the focused Variant codec test and full Go suite on a functioning runner; this regression is committed but not execution-verified.
- Next: extend the same destination-atomicity matrix to malformed but recognized descriptors (invalid Boolean/Decimal/Date payloads) and nested Variant arrays, then verify Get statement commit boundaries.

## 2026-12-18 implementation increment — recognized malformed Variant array payload atomicity

- [x] Extend the existing Variant array atomicity test module with malformed-but-recognized Boolean, Decimal, and Date payload cases.
- [x] Exercise Binary and Random element streams with a valid first element followed by the malformed scalar payload.
- [x] Assert failed array decode preserves all pre-existing destination elements; no new test file.
- [ ] Execute focused and full Go 1.23 tests on a functioning runner; source is committed but execution is unverified.
- Next: inspect array decoder staging/commit behavior for nested Variant arrays and add nested failure atomicity coverage; then verify Get statement assignment and cursor boundaries.


## 2026-12-18 implementation increment — complete recognized Variant payload atomicity matrix

- [x] Expand the existing `TestVBAFileVariantArrayDecodeIsAtomicOnMalformedRecognizedElement` in `internal/interpreter/vba_variant_file_codec_test.go` to cover truncated Integer, Long, Single, Double, Currency, String, Error, and LongLong payloads, plus invalid Date, Boolean, and Decimal payloads.
- [x] Exercise each malformed recognized payload in both Binary and Random Variant arrays after a valid first element.
- [x] Assert every pre-existing destination element remains unchanged after decode failure; keep all cases in the existing Variant codec test file.
- [ ] Execute focused Variant codec tests and the full Go suite on a functioning runner; this commit's source-level tests remain unverified until executable output is available.
- LP-03/LP-06: this closes a broad recognized-scalar malformed-payload atomicity matrix, not nested UDT/array coverage or overall protocol conformance.


## Validation log — complete recognized Variant payload atomicity matrix

- Test commit: `16d9ff8004f19c6ae8abaddd1c0c6b16f2c9332d`; plan/progress commit: `61b7173aae0468c1aec434e86655c544cb1c9ecc`.
- Push Actions run #24797 (`50291610311`) completed both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` as failed; both jobs expose `steps: null` and no log URLs. No executable test output was produced, so this is runner/job-startup evidence rather than a source-test failure or pass.
- Continue development per policy. Re-run focused Variant tests and the full suite when a runner provides executable steps/logs; no test pass is claimed.


## 2026-12-18 implementation increment — Random Get dynamic Variant array failure atomicity

- [x] Add a statement-level Random Get regression to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Supply a valid first Variant Long element followed by a recognized Boolean descriptor with an invalid payload in a fixed-length Random record.
- [x] Assert the failed Get preserves both pre-existing destination elements and the original array bounds.
- [x] Assert the Random stream advances to the end of the fixed-length record despite the malformed element.
- [x] Keep the test in the existing Get/Put statement test module; no new test file.
- [ ] Execute the focused regression and full Go suite on a functioning runner; source is committed but execution remains unverified pending Actions output.
- LP-03/LP-06: adds statement-level evidence for Random dynamic Variant array failure atomicity and record cursor behavior; nested arrays, additional malformed subtypes through public Get, and full protocol mapping remain open.


## Validation log — Random Get dynamic Variant array failure atomicity

- Test implementation commit: `c275b9ce6bf402643fd34cf2743131e85571675d`; plan/progress commit: `5bd4c1a9e0aa4b363a31e6866fd466e980e32cac`.
- Push Actions run #24801 (`50291848345`) completed both Windows native Automation and Go 1.23 test jobs as failed; both expose `steps: null` and no log URLs. No executable test output was produced. Record this as runner/job-startup evidence, not a source-level test failure or pass.
- CI remains non-blocking. Re-run the focused test and full suite when a runner provides executable steps/logs; no pass is claimed.


## 2026-12-18 implementation increment — Binary Get dynamic Variant array failure atomicity

- [x] Add a statement-level Binary Get regression to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Supply a valid first Variant Long element followed by a recognized Boolean descriptor with an invalid payload.
- [x] Assert failed Get preserves both pre-existing destination elements and original array bounds.
- [x] Assert the Binary stream position after failure reflects the bytes consumed by the malformed array payload.
- [x] Keep the regression in the existing Get/Put statement test file.
- [ ] Execute focused Binary Get regression and full Go suite on a functioning runner; no executable result is available yet.
- LP-03/LP-06: adds public-statement Binary counterpart to the Random Get atomicity test. Multi-dimensional malformed arrays, UDT combinations, and full protocol mapping remain open.


## Validation log — Binary Get dynamic Variant array failure atomicity

- Test implementation commit: `749848e05619b87553345e46e2bbe4b63c542acc`; plan/progress commit: `ab673573bb5c38015b27187febee648b3b91f0b6`.
- Push Actions run #24804 (`50291978389`) completed both Go 1.23 test and Windows native Automation jobs as failed; both expose `steps: null` and no log URLs. No executable test output was produced, so this is runner/job-startup evidence rather than a source-level test failure or pass.
- CI remains non-blocking. Focused and full-suite test execution remains pending a functioning runner.


## 2026-12-18 implementation increment — multidimensional Binary Variant Get failure atomicity

- [x] Add a statement-level malformed-element regression for a two-dimensional dynamic Variant array in the existing `internal/interpreter/get_put_file_test.go`.
- [x] Decode three valid elements before a recognized-but-invalid Boolean payload in the final element.
- [x] Assert all four pre-existing destination values and both array bounds remain unchanged after failed Get.
- [x] Assert the Binary stream cursor reaches the malformed element's consumed extent (20 bytes).
- [x] Keep the regression in the existing Get/Put statement test file.
- [ ] Execute focused multidimensional Binary Get regression and full Go suite on a functioning runner; no executable test result is available yet.
- LP-03/LP-06: adds multidimensional public-Get failure-atomicity coverage for Binary mode. Random multidimensional failure cases, UDT combinations, and full protocol mapping remain open.


## Validation log — multidimensional Binary Variant Get failure atomicity

- Test implementation commit: `c559dddf420bf1fd2ee37da86db2a7fe7d0ea603`; plan/progress commit: `ec1c1cd45265288cbc79bdb00d9bb32777290c78`.
- Push Actions run #24807 (`50292156826`) completed both Go 1.23 test and Windows native Automation jobs as failed; both expose `steps: null` and no log URLs. No executable test output was produced. This remains runner/job-startup evidence, not a source-level test failure or pass.
- CI is non-blocking. Focused and full-suite execution remains pending a functioning runner.


## 2026-12-18 implementation increment — multidimensional Random Variant Get failure atomicity

- [x] Add a statement-level Random Get regression for a 2D dynamic Variant array in the existing `internal/interpreter/get_put_file_test.go`.
- [x] Encode a valid rank/bounds descriptor, three valid Variant elements, and a recognized Boolean descriptor with invalid payload in the final element.
- [x] Assert all four original destination values and both original bounds remain unchanged after failed Get.
- [x] Assert the Random stream advances to the end of the 38-byte fixed record after the decode failure.
- [x] Keep coverage in the existing Get/Put statement test file.
- [ ] Execute the focused regression and full Go suite on a functioning runner; source-level test is committed but execution is unverified.
- LP-03/LP-06: adds multidimensional Random-mode counterpart to Binary malformed Variant Get coverage. UDT+Variant combinations and full protocol mapping remain open.


## Validation log — multidimensional Random Variant Get failure atomicity

- Test implementation commit: `67642e30bea72c348279a02eab47db513e2e3cf6`; plan/progress commit: `f72a3276f5eaca3b0ce46c05f99470118388831d`.
- Push Actions run #24810 (`50292315926`): Windows native Automation job failed without steps/logs; Go 1.23 test job remained queued at last inspection. No executable test output is available, so no pass or source-level failure is claimed.
- CI remains non-blocking; continue protocol coverage work and revisit the queued job when runner status becomes available.


## 2026-12-18 implementation increment — Binary nested UDT decode failure atomicity

- [x] Add the Binary-mode counterpart to the existing Random nested-UDT malformed fixed-String regression in `internal/interpreter/get_put_file_test.go`.
- [x] Exercise a parent UDT containing a nested UDT, with a malformed ASCII byte in the nested fixed String and valid trailing nested/parent fields.
- [x] Assert the nested String, nested Integer, and parent Long retain their pre-Get values after decode failure.
- [x] Assert Binary Get consumes the complete 8-byte UDT payload before codec failure.
- [x] Keep the test alongside existing Get/Put and UDT tests; no new test file.
- [ ] Execute the focused Binary nested-UDT regression and full Go suite on a functioning runner; execution remains unverified.
- LP-03/LP-06: closes the direct Binary-vs-Random nested UDT scalar failure-atomicity test gap. UDT fixed-array element failure combinations, protocol clause mapping, and complete coverage remain open.


## Validation log — Binary nested UDT decode failure atomicity

- Test implementation commit: `25899396aad0718bfa68dc822d99e2380a638fe9`; plan/progress commit: `087294c22052084b9fd8524426235a87d156890b`.
- Push Actions run #24813 (`50292498069`): Go 1.23 and Windows native Automation jobs both completed as failed, with `steps: null` and no log URLs. No executable test output was produced; no test pass or source-level failure is claimed.
- CI remains non-blocking. Focused regression and full-suite execution remain pending a functioning runner.


## 2026-12-18 implementation increment — malformed fixed UDT-array element atomicity

- [x] Add one table-driven regression covering both Binary and Random Get for a fixed array of UDT values, in the existing `internal/interpreter/get_put_file_test.go` file.
- [x] Arrange a valid first element and a malformed fixed-String byte in the later element, with the later element's trailing scalar field otherwise valid.
- [x] Assert failure leaves every original element field and the non-zero-based array bounds unchanged; assert the stream consumes the complete 12-byte payload.
- [x] No new test file and no production behavior changed in this test-only increment.
- [ ] Execute the focused regression and full Go suite; pending an Actions runner that actually starts test steps.
- LP-03/LP-06: extends fixed UDT-array failure-atomicity coverage across Binary and Random. Nested-array combinations, malformed scalar matrix per UDT field kind, MS-VBAL clause mapping, and 100% protocol coverage remain open.


## Validation log — malformed fixed UDT-array element atomicity

- Test commit: `5b73f050c3019d0996ba8a1d6b7239e544ea16c8`; progress commit: `7f49a769dd2b39c9d86ff033ac84eac89ce3c6ec`.
- Push Actions run #24816 (`50292663470`): Go 1.23 test job remained queued at inspection; Windows native Automation job failed with `steps: null` and no log URL. No executable test output is available. Do not interpret the job state as a test assertion failure or a pass.
- CI remains non-blocking; execute focused and full tests when a runner is available.


## 2026-12-18 implementation increment — nested UDT array field failure atomicity

- [x] Add a table-driven Binary/Random Get regression in the existing `internal/interpreter/get_put_file_test.go` file for a parent UDT containing a fixed array of nested UDT elements.
- [x] Use non-zero-based bounds `[-1 To 0]`, a valid first nested element, and an invalid ASCII byte in the later nested element; retain a valid trailing parent Long field.
- [x] Assert both nested array elements and all their fields remain unchanged, the nested array bounds remain unchanged, and the parent trailing field remains unchanged after failure.
- [x] Assert the enclosing stream advances through the complete 16-byte UDT payload in both modes.
- [x] Keep coverage in the existing consolidated Get/Put test file; no production code changed.
- [ ] Execute focused and full Go tests; waiting for a functioning Actions test runner.
- LP-03/LP-06: extends failure-atomicity coverage to UDT-contained fixed arrays of nested UDT values for Binary and Random. Multidimensional nested UDT arrays, broader field-kind malformed payload matrix, normative clause traceability, and complete protocol coverage remain open.


## Validation log — nested UDT array field failure atomicity

- Test commit: `12cdc6e99ded307b2a7d19176ceb7c4f9dc24258`; progress commit: `d7a3a6d4494fbd6ec750475fc2f77ca2465d97e7`.
- Push Actions run #24819 (`50292816785`): Go 1.23 test job remained queued at inspection; Windows native Automation job failed with `steps: null` and no log URL. There is no executable test output, so neither pass nor source-level test failure is established.
- CI remains non-blocking. Focused and full-suite execution remain pending a functioning runner.


## 2026-12-18 implementation increment — multidimensional nested UDT array field

- [x] Add Binary/Random Get regression for a parent UDT containing a two-dimensional fixed array of nested UDT elements, in the existing `internal/interpreter/get_put_file_test.go`.
- [x] Cover non-zero/negative lower bounds `[-1 To 0, 2 To 2]`, valid earlier element, malformed fixed-String byte in the later element, and a valid trailing parent scalar.
- [x] Assert both nested elements' fields, both array bounds, and the parent trailing field remain unchanged after the failed Get; assert the complete 16-byte payload is consumed.
- [x] No production code changes and no new test files.
- [ ] Focused and full Go test execution pending a functioning Actions runner; do not infer test success from queued CI.
- LP-03/LP-06: adds multidimensional UDT-contained nested-array failure-atomicity coverage for Binary and Random. Higher-dimensional combinations, other malformed field kinds, normative clause traceability, and 100% language-protocol coverage remain open.


## Validation log — multidimensional nested UDT array field

- Test commit: `8a8b6cc49760c6cb1cea6dc4472381dd5039fb63`; progress commit: `f62226714a4340c560d9319c4d5e6f700bcb2f77`.
- Push Actions run #24822 (`50292978768`): Go 1.23 test job was queued at inspection; Windows native Automation job reported failure with no step details/log URL. No executable Go test output is available, so the regression is committed but not verified as passing.
- CI is non-blocking per project direction. Retry focused and full Go tests when an Actions runner executes the test steps.


## 2026-12-18 implementation increment — malformed primitive UDT member matrix

- [x] Add a consolidated table-driven test to the existing `internal/interpreter/vba_udt_layout_test.go` covering truncated Long, non-canonical Boolean, and invalid ASCII fixed-String members after a valid prefix member.
- [x] Verify both declaration-order Random and Binary UDT decoders reject each malformed payload and report zero consumed bytes on failure.
- [x] No new test file and no production code changes.
- [ ] Execute focused and full Go tests; CI execution results are pending.
- LP-03/LP-06: expands primitive UDT member malformed-payload coverage. Remaining scalar kinds (including numeric edge validation), enums, variable Strings, arrays, nested combinations, full file-pointer semantics, MS-VBAL traceability, and 100% protocol coverage remain open.


## Validation log — malformed primitive UDT member matrix

- Test commit: `763d5543419cb12ed08084ae7cf1cb9d96f6309f`; plan commit: `07392aad590c922ecc7d359caea5086256b7ac4f`.
- Push Actions run #24825 (`50293173853`): Go workflow was queued at inspection. No test execution output is available yet; the test is committed but not verified as passing.
- Continue development regardless of CI state; rerun the focused UDT layout test and full Go suite when an executable runner is available.


## 2026-12-18 implementation increment — malformed UDT numeric scalar matrix

- [x] Extend the existing UDT layout test module with truncated Byte, Integer, Single, Double, Currency, Date, LongLong, and Decimal payload cases.
- [x] Add malformed Decimal reserved-byte, scale, and sign cases; exercise both Random and Binary decoders after a valid prefix member.
- [x] Assert every malformed payload is rejected atomically with zero reported bytes consumed.
- [x] Keep all scalar UDT malformed-payload cases in `internal/interpreter/vba_udt_layout_test.go`; no new test file.
- [ ] Execute focused UDT layout tests and the full Go suite when an Actions runner starts test steps; previous CI jobs have repeatedly failed/queued before exposing test output.
- LP-03/LP-06: broadens malformed primitive UDT coverage. Enum value semantics, variable-width UDT members, multidimensional/nested composite edge cases, complete Random/Binary file-pointer behavior, normative MS-VBAL clause mapping, and 100% language-protocol coverage remain open.

### Validation log — malformed UDT numeric scalar matrix

- Test commit: `0bb27d59a257ab9756044ef19eff6f7cab76640d`.
- Source review only; no local Go execution environment is connected to this GitHub write operation. CI status will be recorded separately and does not block the next protocol-coverage increment.


### CI status — malformed UDT numeric scalar matrix

- Push Actions run #24829 (`50293406085`) for commit `1b369d9421d1486d7619b60c12fe2a0d0d5806d2`: both Windows native Automation and Go 1.23 jobs completed as failed with empty `steps` arrays and no runner allocation (`runner_id: 0`). No test command executed and no source-level test failure/pass can be inferred.
- Treat this as CI infrastructure/runner startup failure. It does not block the next language-protocol coverage increment.


## 2026-12-18 implementation increment — sequential UDT scalar Enum identity

- [x] Add scalar Enum round-trip coverage for both Random and Binary stream codecs, including Long wire storage, decoded declaration name/identity, and consumed-byte accounting.
- [x] Verify encoding rejects both a same-valued Long tagged with a foreign Enum declaration and an untagged Long.
- [x] Add malformed scalar Enum metadata constructor cases (name-only, identity-only, and non-Long storage).
- [x] Keep all cases in the existing `internal/interpreter/vba_udt_layout_test.go`; no test file proliferation.
- [ ] Execute focused UDT tests and the full suite on a functioning Go runner; recent Actions failures have no executed steps.
- LP-03/LP-06: scalar sequential Enum behavior now has explicit regression coverage. Enum arrays in the sequential stream descriptor remain unsupported/unmodeled and require normative protocol review before implementation; fixed-offset UDT Enum arrays have separate coverage. Overall 100% language-protocol coverage remains open.


## 2026-12-18 implementation increment — fixed Enum arrays in sequential UDT streams

- [x] Extend `VBAUDTStreamField` with explicit fixed-array Enum element name and declaration identity metadata.
- [x] Validate that Enum element metadata is complete and is used only for fixed arrays with Long storage; reject misplaced metadata on dynamic arrays, scalars, and Variant members.
- [x] Preserve Enum element metadata when constructing the fixed-layout codec used by both stream encoding and decoding.
- [x] Add multidimensional fixed Enum array round-trip tests for Random and Binary, including lower bounds, decoded element identity, and rejection of foreign Enum declarations after decode.
- [x] Add malformed/misplaced Enum metadata constructor tests in the existing `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Run focused UDT tests and the full Go suite on an available runner; source edits are committed but execution is not yet verified.
- LP-03/LP-06: fixed Long Enum arrays are now represented in the sequential UDT descriptor and retain declaration identity. Dynamic Enum arrays remain explicitly unsupported pending protocol review and a matching dynamic-array decoder/encoder implementation. Variant arrays of Enum values also require separate protocol review. Overall 100% language-protocol coverage remains open.

### Validation log — fixed Enum arrays in sequential UDT streams

- Implementation commits: `dd8b79e4672223ae86bf5d2892c53c2ee4100c50`, `54fadd7a818b27379fa37b4b046c3f17eea9de20`, `0f9670741742b6039d7c38ffb67d293badc59559`.
- Test commits: `e12620e25e0ab3534a5644445d322fbfd095d6ef`, `853c3ce0bb619d5af4df633ecc1ea5cd32ddf638`.
- No local Go execution is available through the repository editing connection. CI status is checked independently and will not gate further implementation.


### CI status — fixed Enum arrays in sequential UDT streams

- Actions runs #24833–#24837 for the implementation/test commits completed as failures before runner allocation. Both Go 1.23 and Windows native Automation jobs have empty `steps` arrays and `runner_id: 0`; no test command executed and no source-level failure/pass can be inferred.
- Actions run #24838 (`50293819044`) for plan commit `7846372dc2c0cca4f18e49515085459e421fbbd0` was queued at inspection.
- CI runner startup remains an infrastructure issue and does not block continued protocol work. The new tests remain unverified until a runner actually executes them.


## 2026-12-18 implementation increment — dynamic Enum arrays in sequential UDT streams

- [x] Permit explicit Enum element name/identity metadata on dynamic Long arrays while retaining rejection on scalar members, Variant members, and non-Long element storage.
- [x] Validate every dynamic array element against the declared Enum identity before encoding; wire storage remains homogeneous Long values.
- [x] Decode dynamic Enum arrays using an Enum-tagged Long element default so runtime array assignment retains the declared Enum constraint.
- [x] Add multidimensional dynamic Enum array Random/Binary round-trip coverage, including lower bounds, decoded element identities, foreign Enum assignment rejection, and encoder rejection of foreign elements.
- [x] Keep the new coverage in the existing `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Execute focused UDT tests and the full Go suite; no local Go runner is available through the repository editing connection.
- LP-03/LP-06: fixed and dynamic Long Enum arrays now have sequential UDT codec support. Variant arrays containing Enum values, Enum arrays nested within composite/UDT arrays, descriptor malformed-payload matrix, and normative MS-VBAL clause mapping remain open. Overall 100% language-protocol coverage remains open.

### Validation log — dynamic Enum arrays in sequential UDT streams

- Implementation commit: `7dc2fa11221a049ea2259b9b6d1a015b8b5f96eb`.
- Test commit: `ed22d61e5e1287e08d889d5df2c409ab70490aed`.
- Tests are committed but not yet verified by an executing Go test runner.


### CI status — dynamic Enum arrays in sequential UDT streams

- Actions runs #24840 (`50294026453`) and #24841 (`50294057881`) both failed before runner allocation. The Go 1.23 and Windows native Automation jobs each report `steps: []` and `runner_id: 0`; neither run executed a test command.
- This is the recurring Actions runner startup/infrastructure failure, not evidence of a source-level test failure or pass. Continue development as directed; rerun validation when a runner executes the jobs.


## 2026-12-18 protocol audit — Enum values inside Variant arrays

- [x] Cross-check Enum value semantics against MS-VBAL §2.1: there is no Enum-specific value type; Enum members are represented as Long data values.
- [x] Cross-check declared-type semantics: Enum declarations are considered declared type Long, with no additional data-value restriction (MS-VBAL §2.1, "Entities and Declared Types").
- [x] Cross-check Random Put/Get Variant type descriptors: Long uses descriptor bytes `03 00`; the descriptor table has no Enum-specific entry (MS-VBAL §6.3.2.4/§6.3.2.5 Variant file I/O rules; see also the published MS-VBAL table).
- [x] Add fixed and dynamic Variant-array tests proving Enum-tagged Long values serialize with the Long Variant descriptor and decode as ordinary Long values without a static Enum declaration identity.
- [x] Reject static Enum element metadata on Variant arrays: a Variant array's individual elements are runtime values, not an array declared `As EnumName`; Enum declarations are Long declarations under the specification.
- [ ] Execute focused UDT tests and full Go suite on a runner; GitHub Actions jobs have repeatedly failed before runner allocation.
- LP-03/LP-08: This is an intentional protocol boundary, not a missing Enum wire tag. Static Enum declaration identity remains appropriate for statically declared Long/Enum fields and typed Long arrays, but must not be synthesized into Variant element descriptors. MS-VBAL coverage is still incomplete; overall 100% remains open.

### Validation log — Enum values in Variant arrays

- Test commit: `d51c5ba26135cd27861f602bb5ac8a03b09a5335`.
- Normative references:
  - [MS-VBAL §2.1 Data Values and Value Types](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/c86480b2-aef2-4488-b177-f55e13cc51f2): no Enum-specific value type; Enum members are Long values.
  - [MS-VBAL Entities and Declared Types](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/aaee9b48-168f-4cfe-95d1-14c5cc427b69): Enum declarations are treated as Long.
  - [MS-VBAL Enum Declarations](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/da1d4885-946f-4937-9487-488143b97f08): Enum members have declared type Long.
  - [MS-VBAL Random Put/Get Variant descriptor table](https://download.microsoft.com/download/0/a/6/0a6f7755-9af5-448b-907d-13985accf53e/%5Bms-vbal%5D.pdf#page=113): Long descriptor is `03 00`; no Enum descriptor exists.


- Follow-up test correction: commit `7620cfddaacfdc6a0a39ba3801917befa51c5313` computes the dynamic Variant descriptor offset as `2 + 8 * rank`, so the assertion also handles the two-dimensional descriptor used by the test.
- Actions run #24844 (`50294250024`) failed before runner allocation: both jobs have `steps: []` and `runner_id: 0`. The corrected test has not yet been executed by CI.


## 2026-12-18 implementation increment — malformed Variant descriptors in UDT arrays

- [x] Extend the UDT stream regression suite with a descriptor matrix for fixed and dynamic Variant arrays.
- [x] Cover unassigned descriptor values (`09`, `0A`, `0F`, `12`, `13`, `15`, `1F`, `21`), nonzero high byte, reversed byte order, and unknown large value.
- [x] Assert both Random and Binary decoders reject every invalid descriptor and return no partial field map / zero consumed bytes.
- [x] Keep tests in `internal/interpreter/vba_udt_layout_test.go`; no new test file.
- [ ] Execute focused UDT tests and full Go suite on a functioning runner.
- LP-03/LP-06: Invalid Variant subtype descriptor handling is covered for both fixed and dynamic UDT Variant arrays. The wider protocol audit still needs every valid subtype's payload-boundary matrix, String-specific length semantics, dynamic array descriptor overflow/bounds cases, and nested-composition interactions. Overall language protocol coverage is not yet 100%.

### Validation log — malformed Variant descriptor matrix

- Test commit: `f6e4f6a86adeb73b69475097f237d0c3f17b7cb0`.
- Normative descriptor table: [MS-VBAL Put Statement, Variant Kind / Type Descriptor table](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca). Only the listed descriptor values are recognized; the tests exercise unassigned values and malformed high-byte/order forms.


## 2026-12-18 implementation increment — malformed recognized Variant payloads in UDT arrays

- [x] Add one shared malformed-payload matrix for all supported fixed-width Variant subtypes except Empty/Null, which have no payload.
- [x] Cover truncated Integer, Long, Single, Double, Currency, Error, and LongLong payloads; invalid Date, noncanonical Boolean, invalid Decimal scale, and truncated Random String payload.
- [x] Run each malformed element through fixed and dynamic Variant arrays embedded in sequential UDT streams.
- [x] Assert Random and Binary UDT decoders reject the malformed value, consume zero bytes, and return no partial field map.
- [x] Keep tests in `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Execute focused UDT tests and full Go suite on an allocated runner.
- LP-03/LP-06: UDT Variant array tests now cover both unassigned descriptors and malformed payloads behind recognized descriptors, in fixed and dynamic array layouts. Remaining protocol audit includes exact payload validation for all supported subtypes, string codec/code-page edge cases, dynamic array descriptor overflow and bounds, and nested array/UDT composition. 100% protocol coverage remains unclaimed.

### Validation log — recognized Variant payload failures

- Test commit: `c7d8d4e288e5a518858898b39ad17187b1e34bdd`.
- Coverage matrix is based on the subtype payload grammar already centralized in `vba_variant_file_codec.go` and the scalar decoders; no new wire representation or permissive fallback was introduced.


## 2026-12-18 implementation increment — dynamic scalar-array descriptor boundaries

- [x] Add malformed descriptor matrix for ordinary Long dynamic arrays embedded in UDT sequential streams.
- [x] Cover absent/zero/excessive rank, truncated dimension metadata, zero element count, upper-bound overflow, maximum 32-bit dimension cardinality, and multi-dimension uint64 element-count overflow.
- [x] Exercise Random and Binary decoders; require zero consumed bytes and no partial field map on every failure.
- [x] Verify both signed VBA Long bound endpoints (MinInt32 and MaxInt32) decode and preserve adjacent-field boundaries.
- [x] Keep coverage in the existing UDT layout test file.
- [ ] Execute focused UDT tests and full Go suite on an allocated runner.
- LP-04/LP-06: dynamic scalar-array descriptor checks now have explicit overflow and endpoint cases in addition to nested UDT-array coverage. Remaining work includes broader cross-product testing for all element kinds, string codec edge cases, array composition, and the clause-by-clause MS-VBAL audit. 100% language protocol coverage remains unclaimed.

### Validation log — dynamic scalar-array descriptors

- Test commit: f8ebe8d2f864f71bc3af31beb4d42072788cbd79.
- Tests validate decoder behavior at the UDT stream boundary; they do not change descriptor encoding or claim that CI ran successfully.

- Follow-up test correction: a signed Long tail expectation was changed to its explicit negative decimal value to avoid a compile-time overflowing constant conversion. Commit: a2d595f3471bc974fc13641b4add2a53f727ccf3.


## 2026-12-18 implementation increment — dynamic String array length failures

- [x] Add one shared UDT dynamic String-array malformed-length matrix for Random and Binary decoding.
- [x] Cover the reserved 0xFFFF extended-length sentinel, declared payload truncation, and maximum supported ordinary length with insufficient bytes.
- [x] Assert failure atomicity: zero consumed bytes and no partial field map, including when a following field's bytes are present.
- [x] Keep tests consolidated in internal/interpreter/vba_udt_layout_test.go.
- [ ] Execute focused UDT tests and full Go suite on an allocated runner.
- LP-02/LP-04/LP-06: ordinary dynamic String arrays now explicitly exercise extended-length rejection and truncation at both small and maximum descriptor values. Still required: valid boundary matrices across all String codecs and declaration forms, fixed String code-page behavior, nested composition, and clause-by-clause MS-VBAL mapping. 100% protocol coverage remains unclaimed.

### Validation log — dynamic String array lengths

- Test commit: 160a9f8f7f7460999a742c213a00aa724228c287.
- This increment adds negative-path tests only; it does not alter the String wire representation or claim successful test execution.

- Test-vector precision correction: the maximum ordinary String descriptor is 65526 (0xFFF6); the truncation case now uses bytes F6 FF. Commit: 1d46b39f8da9a58869a594cd82c5d32c46c07e6a.


## 2026-12-18 implementation increment — dynamic String array host-codec failures

- [x] Verify an unmappable character in a dynamic ANSI String-array element is rejected during encoding.
- [x] Corrupt a valid encoded dynamic String-array element with an invalid ANSI byte and verify Random/Binary decoding propagates the codec error.
- [x] Assert failure atomicity for both modes (zero consumed bytes and nil field map); retain a following Long field to guard against partial-record acceptance.
- [x] Keep the cases in the consolidated UDT layout test file.
- [ ] Execute focused UDT tests and full Go suite on an allocated runner.
- LP-02/LP-04/LP-06: host-codec error propagation now has explicit dynamic String-array coverage. Remaining: valid encoded-length/code-point boundary matrices, code-page-specific round trips across dynamic/fixed declarations, nested composition with malformed later members, and clause-by-clause MS-VBAL mapping. 100% protocol coverage remains unclaimed.

### Validation log — dynamic String host-codec failures

- Test commit: 72ec6c36ce6774b1224a47ec047f6617e71fb34b.
- This is a test-only increment; no test pass is claimed without runner execution.


## 2026-12-18 implementation increment — variable-width ANSI String arrays in sequential UDT streams

- [x] Correct the sequential UDT dynamic-array layout validator: variable-width String elements (ElementSize = 0) may explicitly select Encoding ASCII or ANSI; fixed-width String elements still require a positive width and an explicit supported encoding.
- [x] Preserve the existing default behavior: omitted Encoding continues to select the invariant ASCII codec through streamFieldCodec.
- [x] Make the existing dynamic String-array host-codec failure-atomicity regression construct a valid layout, so it exercises actual encoding/decoding rather than stopping at layout validation.
- [x] Add a valid variable-width ANSI String-array round trip with a non-ASCII character, non-zero lower bound, following Long member, exact descriptor/payload bytes, consumed-byte accounting, and Random/Binary parity.
- [x] Keep all coverage in the existing internal/interpreter/vba_udt_layout_test.go module test file.
- [ ] Execute focused UDT layout tests and the full Go suite on a functioning runner; no passing test result is claimed until Actions actually runs the test steps.
- LP-02/LP-03/LP-06: closes a real integration gap where the codec-aware dynamic String-array encoder/decoder existed but the layout validator rejected variable-width ANSI metadata. Host ACP discovery, additional/multibyte code pages, reference-runtime verification, remaining type/shape cross-products, and the normative clause matrix remain open. Overall 100% language-protocol coverage is not claimed.

### Validation log — variable-width ANSI String arrays

- Implementation commit: 9dec4c55491a2b7fab910637d04672fb906cb3a9.
- Regression commit: 73c2c051d853644e690624d5a51af67cf3d7a78d.
- Tests are committed on main; execution status is pending. CI startup failures remain non-blocking.


### CI status — variable-width ANSI String arrays

- Push Actions run #24863 (`50295416825`) for regression commit `73c2c051d853644e690624d5a51af67cf3d7a78d`: Go 1.23 and Windows native Automation jobs both concluded failure with `steps: null` and no logs. No test command is evidenced as having run; this is not a source-level test failure or pass.
- The follow-up plan commit has no associated push run at inspection time.
- LP-07 remains infrastructure-degraded and non-blocking. Keep the test status as committed/unverified, not passing.


## 2026-12-18 follow-up — production ANSI codec evidence

- [x] Extend the existing dynamic variable-width ANSI String-array round-trip test to exercise the production `VBAWindows1252FileTextCodec`, not only the focused test codec.
- [x] Assert the exact Windows-1252 payload bytes for `café` (`63 61 66 e9`), decode the value back, and verify consumed-byte accounting.
- [x] Keep the regression in `internal/interpreter/vba_udt_layout_test.go`; no new test file.
- [ ] Execute the focused and full Go test suites on a functioning runner; pending CI execution.
- This strengthens LP-02/LP-03 evidence only for Windows-1252 variable-width dynamic String arrays. It does not establish general host ACP discovery, other code pages, or 100% protocol coverage.

### Validation log — production ANSI codec

- Test commit: 57f462c232a81580572ec8075b3e6f8ce8e3f0e7.
- Test execution remains unverified pending Actions; do not mark as passing.


### CI update — production ANSI codec regression

- Push Actions run #24866 (`50295598360`) for test commit `57f462c232a81580572ec8075b3e6f8ce8e3f0e7`: both Go 1.23 and Windows native Automation jobs completed with failure; the jobs endpoint again returned `steps: null` and no logs.
- Treat this as runner/workflow infrastructure failure with no test execution evidence. Source tests remain committed but unverified; work continues per LP-07 policy.


## 2026-12-18 follow-up — nested UDT Variant-array composition

- [x] Add a focused regression for a nested UDT containing a dynamic Variant array and followed by a scalar Long member.
- [x] Verify Random/Binary encoded-byte parity and round-trip subtype/value preservation (Integer, String, Boolean), including a negative lower bound.
- [x] Verify trailing bytes remain unconsumed and every strict truncated prefix is rejected atomically (nil result and zero consumed bytes) by both decoders.
- [x] Keep tests in the existing `internal/interpreter/vba_udt_layout_test.go` module test file.
- [ ] Execute focused and full Go test suites on a functioning runner; no passing result claimed until test steps run.
- LP-03/LP-06: expands cross-composition and truncation evidence for nested UDT + dynamic Variant array. Does not claim all subtype/rank/depth/descriptor combinations or 100% protocol coverage.

### Validation log — nested Variant-array composition

- Test commit: `65eb5635f2cd7f9dc6238d542b0aba531fec8d23`.
- Actions status: pending inspection.


### CI update — nested Variant-array composition

- Push Actions run #24869 (`50295783153`) for test commit `65eb5635f2cd7f9dc6238d542b0aba531fec8d23`: Go 1.23 and Windows native Automation jobs both report failure; the jobs response again has `steps: null` and no logs.
- No evidence that test commands ran. Keep this test set committed/unverified; LP-07 remains non-blocking and infrastructure-degraded.


## 2026-12-18 follow-up — malformed Variant arrays inside nested UDTs

- [x] Add malformed element-descriptor and payload cases inside a nested UDT's dynamic Variant array.
- [x] Cover unassigned descriptor, reserved high byte, truncated Long payload, non-canonical Boolean, and truncated String payload.
- [x] Verify both Random and Binary decoders reject each case atomically: error, zero consumed bytes, and no partially returned outer/nested field map.
- [x] Keep all UDT stream protocol cases in `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Run focused and full test suites on a functioning runner; no test pass is claimed.
- LP-03/LP-06: adds nested malformed-payload composition evidence; remaining descriptor types, payload classes, dimensions, and protocol clauses remain open.

### Validation log — malformed nested Variant arrays

- Test commit: `34b7f12c0aa7cdda379caa9e3759e206666210c5`.
- CI status: pending inspection.


### CI update — malformed nested Variant arrays

- Push Actions run #24872 (`50295923806`) for test commit `34b7f12c0aa7cdda379caa9e3759e206666210c5`: Go 1.23 and Windows native Automation jobs both report failure; both job records have `steps: null` and no logs.
- This provides no evidence that test commands ran. Tests remain committed but unverified; CI failure does not block the next protocol-coverage task.


## 2026-12-18 follow-up — multidimensional Variant arrays nested in UDTs

- [x] Add a nested UDT case with a two-dimensional dynamic Variant array, asymmetric extents (2 × 3), and mixed Variant subtypes.
- [x] Exercise negative and positive lower bounds, declaration-order prefix/suffix fields, and row-major index reconstruction.
- [x] Verify Random/Binary byte parity, both decode entry points, exact consumed length with trailing sentinels, and every strict truncated prefix.
- [x] Keep coverage in the existing `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Execute focused and full Go test suites on a functioning runner; result remains unverified.
- LP-03/LP-06: strengthens nested multidimensional composition evidence; full rank/bounds/subtype cross-product and normative clause audit remain open.

### Validation log — nested multidimensional Variant arrays

- Test commit: `5bf04dd2b1465670fc83405f60ef6d0d7aa8f3dd`.
- CI status: pending inspection.


## 2026-12-18 follow-up — malformed nested-array failure atomicity

- [x] Strengthen malformed dynamic nested UDT array descriptor cases (missing/zero/excessive rank, truncated dimension, zero extent, upper-bound overflow, excessive dimension product, missing/truncated child payload).
- [x] Assert both Random and Binary decoders return an error, consume zero bytes, and expose no partial field map for every malformed case.
- [x] Keep the cases in the existing `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Focused/full test execution remains pending a functioning Actions runner.
- LP-03/LP-06: descriptor rejection matrix now checks externally observable failure atomicity; broader descriptor cross-products and normative traceability remain open.

### Validation log — runner status and atomicity assertions

- Nested multidimensional Variant test commit: `5bf04dd2b1465670fc83405f60ef6d0d7aa8f3dd`.
- Actions run #24875 completed with both Go 1.23 and Windows native Automation jobs marked failed; the jobs API returned `steps: null`, so no test execution or assertion failure can be established.
- Atomicity assertion commit: `05015ec2bbc3a883bc1d776dff87560a0956c06a`; CI status pending inspection.


## 2026-12-18 follow-up — Random Put preflight pointer preservation

- [x] Add a regression case for an oversized Random-mode record payload.
- [x] Start the stream at a nonzero offset and assert rejected Put leaves both file bytes and the current pointer unchanged.
- [x] Keep Random Get/Put protocol tests consolidated in `internal/interpreter/get_put_file_test.go`.
- [ ] Focused/full Go test execution remains unverified until Actions provides runnable job steps.
- LP-05/LP-06: verifies that record-length validation occurs before the record seek/write side effects; seek-provider failures after a valid write and broader pointer-state matrix remain open.

### Validation log — Random Put preflight

- Test commit: `392520bf1a3da490aa7fa77bd6083543d81a3775`.
- Prior Actions run #24877 for the preceding nested-array test change failed both jobs with `steps: null`; this does not establish a test assertion failure.
- CI for this commit: pending inspection.


## 2026-12-18 follow-up — Random partial-I/O Loc/Seek boundary semantics

- [x] Extend partial Random Get coverage: after a short second-record read, assert Loc reports the last complete record while Seek reports the current record containing the cursor.
- [x] Extend partial Random Put coverage: after a short failed first-record write, assert Loc reports zero completed records while Seek reports the current first record.
- [x] Keep tests in existing module files: `internal/interpreter/binary_file_io_test.go` and `internal/interpreter/get_put_file_test.go`.
- [ ] Focused/full test execution remains unverified pending a functioning Actions runner.
- LP-05/LP-06: adds cross-checks between byte cursor, completed-record Loc, and next/current-record Seek under partial I/O; other failure classes and provider seek failures remain open.

### Validation log — partial Random I/O position queries

- Partial-Get Loc/Seek assertions: `fab873771852a3563b0c99dcb5997cc6463df2e8`.
- Partial-Put Loc/Seek assertions: `05598ced646e1e2b27a42ff8d24532f2727363cc`.
- Previous Random Put preflight CI run #24879 was queued when last checked; result not yet verified.
- CI for the above assertion commits: pending inspection.


## 2026-12-18 follow-up — Random LOF/EOF and cursor boundary matrix

- [x] Add Random-mode coverage for LOF byte length with a partial final record.
- [x] Verify EOF is false at an in-range record boundary and true after seeking beyond physical EOF.
- [x] Cross-check Loc and implicit Seek at both positions, including that LOF/EOF/Loc/Seek queries do not mutate the stream cursor.
- [x] Keep the test in the existing `internal/interpreter/builtin_file_io_test.go` module test file.
- [ ] Test execution and Actions result remain pending/unverified.
- LP-05/LP-06: this extends position-query boundary coverage; provider-specific seek failures and full normative clause audit remain open.

### Validation log — Random LOF/EOF boundary test

- Added `TestRandomLOFEOFAndPositionQueriesAtPartialAndBeyondEOF`.
- Commit: `2f28dfa52302e118487436fef2e9e0f1c661025e`.
- Earlier Actions run #24881 ended with failed jobs but no step data (`steps:null`); no test execution conclusion can be drawn.


## 2026-12-18 follow-up — explicit Random Seek provider failure

- [x] Add `TestRandomSeekFileRecordFailurePreservesCursor`: inject an absolute-seek provider error while the stream is at byte offset 2; assert the error is preserved, the byte cursor remains unchanged, and Loc/implicit Seek still report the original position.
- [x] Keep the case in the existing `internal/interpreter/binary_file_io_test.go` file.
- [ ] Test execution remains unverified; Actions runner failures currently expose no step logs.
- LP-05/LP-06: explicit Random Seek provider-error path now has cursor-preservation coverage. Mismatched-successful-seek providers and remaining specification clauses still require audit.
- Commit: `8b1addcb127a0be1e9d6798756414c113b391d08`.


## 2026-12-18 follow-up — successful-but-mismatched Random seek providers

- [x] Add mismatchedSuccessfulSeekVBAStream, a provider double that returns success with an incorrect absolute position while leaving the underlying cursor untouched.
- [x] Add TestRandomOperationsRejectMismatchedSuccessfulAbsoluteSeek for Random Seek, Get, and Put; each operation must reject the provider's false success, preserve the underlying cursor, and avoid mutating file bytes.
- [x] Keep all cases in the existing internal/interpreter/binary_file_io_test.go module test file.
- [ ] Execute focused Binary/Random file-I/O tests and the full Go suite; execution remains unverified until a runner publishes actual step output.
- LP-05/LP-06: explicit provider error and mismatched-success responses now both have regression coverage for Random absolute-seek operations. Remaining provider edge cases and the clause-by-clause MS-VBAL audit remain open.
- Commit: 9facfba0e83dac45f4f83e3c14e44c2c35ccd487.


## 2026-12-18 follow-up — rollback after a provider moves then misreports Seek

- [x] Harden seekVBAStreamStart: capture the original cursor, verify absolute-seek success, and restore plus independently verify the original cursor when the provider returns an error or a mismatched position.
- [x] Strengthen TestRandomOperationsRejectMismatchedSuccessfulAbsoluteSeek so its provider double actually moves the underlying stream before reporting the wrong successful position. Random Seek/Get/Put must reject the response without leaving the cursor displaced or mutating bytes.
- [x] Keep regression coverage in internal/interpreter/binary_file_io_test.go.
- [ ] Focused and full Go test execution remains unverified; CI failures without step logs do not block subsequent work.
- LP-05/LP-06: this closes the cursor-rollback hole for failed/mismatched absolute positioning across callers of the shared helper. Still audit rollback when the provider also fails restoration, current-position query failures, partial writes, and normative clause mapping.
- Commits: 9e432b290caf3488b2ca470f7e2c3478518f6f6f (implementation); ed1a54a2c0076dea8ee58e6562d7db4e40ebfac3 (regression test).


- [x] Extended TestRandomSeekFileRecordFailurePreservesCursor: the provider now moves the underlying cursor before returning its injected absolute-seek error; the shared helper must roll back and preserve the original error.
- Commit: e3ea1afef883aa75c5f3a1402907bb8be6a13049.


## 2026-12-18 follow-up — absolute Seek rollback failure and position-query failure

- [x] Add TestAbsoluteSeekReportsRollbackFailure: force an absolute seek to move the underlying stream and misreport success, then fail the restoration attempt; assert both the original provider error and rollback failure remain visible.
- [x] Add TestAbsoluteSeekDoesNotMoveWhenOriginalPositionCannotBeRead: fail the initial SeekCurrent query and verify the requested absolute seek is never attempted and the underlying cursor is unchanged.
- [x] Correct the mismatched-success test-double comment to reflect that it moves the underlying stream before misreporting.
- [x] Keep all coverage in internal/interpreter/binary_file_io_test.go.
- [ ] Execute focused and full Go tests; no execution result is claimed in this update.
- LP-05/LP-06: rollback failure and inability to capture the original cursor now have explicit tests. Partial-write rollback/contract and normative file-I/O clause mapping remain open.
- Commit: 54faccaed64eb3e8153a9f94fe35546f4c6a5989.


## 2026-12-18 follow-up — positioned Binary Put partial-write state

- [x] Add TestBinaryPutPartialWriteAtExplicitPositionPreservesPrefixAndCursor in the existing internal/interpreter/binary_file_io_test.go module test file.
- [x] Exercise a 1-based explicit Binary Put position with a provider that writes a prefix and then returns an error; assert bytes before the requested position remain unchanged, only the reported prefix is consumed, and the cursor reflects the provider's actual partial write.
- [x] Preserve the provider error with errors.Is; do not invent transactional rollback for bytes already accepted by the stream provider.
- [ ] Execute focused and full Go tests; this commit has no passing execution evidence.
- LP-05/LP-06: explicit-position Binary Put now joins existing implicit Binary and Random partial-write state tests. Normative MS-VBAL requirements for post-error file contents/cursor still require clause-level confirmation; tests characterize current provider contract, not a claim of full spec compliance.
- Commit: ff38a6a1750e15f90a5c6de8c3377ae06c80ed8d.


## 2026-12-18 follow-up — partial Binary/Random Put error mapping

- [x] Add TestBinaryAndRandomPutPartialProviderErrorsMapToDiskFull to the existing internal/interpreter/binary_file_io_test.go module test file.
- [x] Exercise Binary Put and Random Put when the provider accepts a prefix and returns a non-io.ErrShortWrite error.
- [x] Assert errors.Is retains the provider cause and MapExecutionError maps both partial-write failures to VBA error 61 (Disk full), consistently with short-write handling.
- [ ] Execute focused and full Go tests; no passing test execution is claimed.
- LP-05/LP-06: partial provider-error mapping now has explicit parity coverage across Binary and Random modes. This verifies the interpreter's error mapping contract; normative clause mapping and reference-runtime validation remain outstanding.
- Commit: fbea772c122813e7b2a9eadc759a2ba841613283.


## 2026-12-18 follow-up — Random Put record-boundary advance failure

- [x] Add TestRandomPutAdvanceFailureKeepsWrittenPayloadAndRestoresPostWriteCursor in the existing internal/interpreter/binary_file_io_test.go module test file.
- [x] Inject a failure only when Random Put seeks from the just-written payload end to the next fixed record boundary; verify the operation reports the record-advance context and preserves the provider cause.
- [x] Assert already-written payload bytes are not rolled back and the failed absolute seek restores the actual post-write cursor, rather than the pre-Put cursor.
- [ ] Execute focused and full Go tests; no passing test execution is claimed.
- LP-05/LP-06: this distinguishes payload-write success from subsequent record-boundary positioning failure and characterizes the observable file/cursor state. Normative MS-VBAL behavior for this failure sequence still needs clause/reference-runtime confirmation.
- Commit: f5db98fbef1261f45f83caabf86a575b068aab58.


## 2026-12-18 follow-up — Random Put mismatched record-boundary seek

- [x] Add TestRandomPutMismatchedBoundaryAdvanceRestoresPostWriteCursor in the existing internal/interpreter/binary_file_io_test.go module test file.
- [x] Make the provider physically move to a different absolute position but report a mismatched successful position only for the post-write record-boundary seek.
- [x] Verify Put reports the boundary-advance failure, keeps already-written record bytes, and restores the actual cursor to the post-payload position.
- [ ] Execute focused and full Go tests; no passing test execution is claimed.
- LP-05/LP-06: Random Put post-write boundary positioning now has both error-return and mismatched-success regression cases. These characterize defensive provider handling; normative VBA behavior under host stream seek failure remains unverified.
- Commit: 0cc1753ba5028e4ecbe9391849ec924b016c1e47.


## 2026-12-18 follow-up — MS-VBAL §5.4.5.3 Random Seek extension

- [x] Confirmed normative behavior against MS-VBAL v20140424 §5.4.5.3: when Seek moves beyond the current file size, a writable file is extended; for Random mode the size comparison is measured in records, and extension contents are implementation-defined. Read-only files are not extended.
- [x] Added the optional `VBAFileStreamResizer` provider capability so hosts can implement the specified size extension without breaking existing stream-provider source compatibility.
- [x] Updated `SeekFileRecord` to extend writable Random files to the end of the target record before repositioning; read-only Random files retain their original size.
- [x] Added `TestRandomSeekPastEOFExtendsWritableFileByWholeRecord` and `TestRandomSeekPastEOFDoesNotExtendReadOnlyFile` to the existing `internal/interpreter/builtin_file_io_test.go` module test file.
- [ ] Execute focused and full Go tests; no passing test execution is claimed.
- [ ] Audit Binary/Sequential Seek beyond EOF against the same §5.4.5.3 rule and define provider capability behavior consistently across modes.
- LP-05/LP-06: this is a normative behavior implementation, not merely a provider-failure characterization. Providers that cannot resize now receive an explicit error instead of silently violating writable Random Seek semantics. Extension content remains provider-defined as required by the spec.
- Commits: `feccf0acdf8b4f7aa0bacf5ba1f86b95cd2a5f38` (capability), `a3b9a253f185b0e9179d4b5a4591454a2a6bc7e2` (implementation), `893735a330ca0ec4625f36cad36ccb7c9f0f054f` (tests).


## 2026-12-18 follow-up — complete MS-VBAL §5.4.5.3 Seek extension across modes

- [x] Rechecked the normative text: extension is required for every file mode when the new file position exceeds current size, measured in bytes for Binary/sequential modes and records for Random; no extension occurs for Read access. Extension content is implementation-defined.
- [x] Extracted the size-extension rule into `extendVBAFileForSeek`, shared by Random `SeekFileRecord` and byte-based `SeekFileNumber`.
- [x] Binary, Output, and Append/other writable byte-position modes now extend to the requested 1-based byte position before moving the stream cursor; Random extends to the requested record's byte extent.
- [x] Read-only byte-position files retain their original size while allowing the file pointer to move beyond EOF.
- [x] Added `TestSeekPastEOFExtendsWritableByteModeFiles` and `TestSeekPastEOFDoesNotExtendReadOnlyByteModeFile` to the existing `internal/interpreter/builtin_file_io_test.go` module test file.
- [ ] Execute focused and full Go tests; no passing test execution is claimed.
- [ ] Verify each permitted mode/access combination and provider-resizer failure semantics against reference runtime behavior.
- LP-05/LP-06: §5.4.5.3 is now implemented through a shared rule for byte-position and record-position modes. This corrects the narrower Random-only implementation recorded in the preceding entry; do not treat the earlier entry as complete coverage by itself.
- Normative source: MS-VBAL v20140424 §5.4.5.3, https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/ (Seek Statement; PDF page 102).
- Commits: `2b5b36cf35f78dfbfa125357e988847f2ef27aed` (shared byte-mode extension), `23dcd849b5c3f4be5741abdb5552db0ebddf5881` (shared Random/byte helper), `259b8f7a1a8f9a7ef4aa9b69748d796f00e4fec1` (byte-mode tests).


## 2026-12-18 follow-up — Seek access matrix and provider conformance

- [x] Expanded `TestSeekPastEOFRespectsModeAccessMatrix` across the permitted Seek mode/access pairs: Append (ReadWrite/Write), Binary (Read/ReadWrite/Write), Input (Read), Output (Write), and Random (Read/ReadWrite/Write). Assertions distinguish byte-based and record-based file sizes.
- [x] Added `TestSeekPastEOFPropagatesProviderResizeFailureWithoutMovingCursor` and `TestSeekPastEOFRejectsWritableProviderWithoutResizeCapability`.
- [x] Hardened `extendVBAFileForSeek`: after a provider reports successful Truncate, the interpreter re-reads Size and requires the exact requested size. This prevents a no-op or nonconforming provider from silently violating Seek semantics.
- [x] Added `TestSeekPastEOFRejectsProviderThatDoesNotActuallyExtend` for a provider whose Truncate returns nil without changing Size.
- [ ] Execute focused and full Go tests; no passing test execution is claimed.
- [ ] Re-run the complete matrix against a reference VBA runtime where available; provider capability failure classification remains implementation/provider integration behavior.
- **Protocol baseline correction:** Microsoft Learn now lists MS-VBAL protocol revision 3.0, published 2026-08-18, as the current published version. The earlier Seek analysis cited the 2014 v1.02 PDF; it is evidence for that historical revision only and must not be treated as a complete audit of the current protocol. LP-01 is expanded to inventory revision 3.0 clauses first, record revision deltas, and explicitly label any clause only checked against v1.02 as historical/unverified for v3.0. The current revision's downloadable PDF/DOCX links were surfaced but could not be fetched in this environment, so no claim is made that §5.4.5.3 is unchanged in revision 3.0.
- Normative revision index: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/d5418146-0bd2-45eb-9c7a-fd9502722c74 (Published Version table, revision 3.0 dated 2026-08-18).
- Commits: `b75b21f9c2458e79bb24a8cfcd62cb37c09c4c59` (mode/access and resize-failure tests), `c5e938cdfc2a6e0cee717b7e330fb081e8fbe297` (verify resulting file size), `ee00fc5e6ae16585727eb1c001d2d3f906f799f0` (nonconforming provider regression).


## 2026-12-18 implementation increment — additional Windows ANSI code pages

- [x] Add explicit opt-in Windows-1253 (Greek), Windows-1254 (Turkish), and Windows-1257 (Baltic) VBAFileTextCodec adapters.
- [x] Share strict single-byte encode/decode logic: ASCII remains invariant, unmappable Unicode and malformed UTF-8 are rejected, and undefined byte positions fail without returning partial text.
- [x] Add exhaustive 0x00-0xFF round-trip/rejection coverage plus representative language-specific mapping assertions for all three code pages.
- [x] Keep codec regressions in the existing internal/interpreter/vba_binary_codec_test.go; no new test file was created.
- [ ] Validate the tables against an independent Windows code-page implementation and run focused/full Go tests on an executable runner.
- [ ] LP-02 remains open: automatic host ACP discovery/injection and multibyte code pages (especially CP932) are not implemented; do not infer an ACP from locale or OS without an explicit host policy.
- [ ] LP-01/LP-03/LP-05/LP-06 remain open: current MS-VBAL revision 3.0 clause inventory, complete type/shape matrix, record/error semantics, and execution evidence still require closure.
- Implementation commit: 95c6e09962139801ae8cd4b800bcf7e1a9056302.
- Regression commit: ef7d7bc5c722ecb93cd5c2e2fa294439ecb46a8c.
- Validation: not yet executed; do not report these tests as passing.


## 2026-12-18 — MS-VBAL revision 3.0 delta inventory

- [x] Confirm the current published MS-VBAL revision is 3.0 (published 2026-08-18), a Major revision; revision 1.02 and older clause audits are historical evidence only.
- [x] Read the revision 3.0 Change Tracking entry. The listed changes include a major correction to §5.4.5.8 Print, a major numeric Let-coercion source-type expansion in §5.5.1.2.1, and major relational comparison changes in §5.6.9.5, plus the vbDefaultButton4 addition to MsgBox.
- [ ] Audit Print implementation and tests against revision 3.0 clauses, especially expression output formatting, Width wrapping, Spc/Tab modulo behavior, and print-zone advancement.
- [ ] Audit numeric Let-coercion callers and shared conversion helpers against the revised floating/fixed-point source-type rule; preserve exact overflow and rounding semantics.
- [ ] Audit both relational-comparison additions and String/Variant comparison table changes; add cases to existing semantic/interpreter test modules.
- [ ] Audit MsgBox constant registration and value tables for vbDefaultButton4 = 768.
- [ ] Build a revision-3.0 clause-to-code-to-test matrix; distinguish unchanged clauses from clauses only verified against historical revisions.
- Normative sources: Microsoft Learn [MS-VBAL published versions](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/d5418146-0bd2-45eb-9c7a-fd9502722c74) and [revision 3.0 Change Tracking](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/ce7ca04a-f873-423c-9dc7-1b7dda2983ea).


## 2026-12-18 — MS-VBAL 3.0 Print §5.4.5.8 conformance increment

- [x] Verified current revision 3.0 Print semantics against the published Microsoft Learn clause: Spc applies the Width modulo rule before line-boundary handling; Tab starts a new line when the normalized target is less than or equal to the current line position; comma/zone advancement and trailing-item termination are separately specified.
- [x] Correct `WritePrintSpacesFileNumber` to apply Spc modulo before deciding whether spaces cross the remaining line width, then emit only the remainder after the required line terminator.
- [x] Correct `PositionPrintFileNumber` so Tab to the current insertion column starts a new line, matching the `<=` rule.
- [x] Update the existing Width/Spc/Tab regression expectation and add same-column Tab and Spc modulo regression cases in `internal/interpreter/builtin_file_io_test.go`.
- [ ] Audit Print expression stringification (Boolean/Null/Error/numeric/Date), comma vs semicolon output-list delimiters, trailing delimiter behavior, empty output-list behavior, and exact line-position state against §5.4.5.8.
- [ ] Run focused and full Go tests; Actions has historically failed without useful runner step evidence, so no test pass is claimed until output is available.
- Normative source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/6f427c3d-2471-4cd8-8cae-2e2951918b51.
- Implementation commit: `1a9a11472297d5a9e06b66ed19e3cb700806830d`.
- Regression commit: `596d27e4c0e18ef2c0807bb53df1692fd5f643fa`.


## 2026-12-18 — MS-VBAL 3.0 Print output-value type matrix

- [x] Re-read the current Microsoft Learn §5.4.5.8 text, not only the historical v2014 PDF: Boolean True/False are literal keywords; Empty emits no characters; Null emits `Null`; Error emits `Error ` plus its code; numeric non-Date values are surrounded by one space on each side; Date and other values use Let-coercion to String without numeric padding.
- [x] Add a table-driven regression test for Boolean true/false, Empty, Null, Error, Double, String, and Date output formatting in the existing `internal/interpreter/builtin_file_io_test.go`.
- [x] Keep the test in the existing file-I/O module test file; no new test file.
- [ ] Verify locale-dependent Date/number conversion against the host Automation behavior and ensure Print line-width counts follow protocol character-position semantics for UTF-16 strings.
- [ ] Run `go test ./internal/interpreter -run 'TestFormatPrintFileValueMSVBAL30TypeMatrix|TestVBAPrint'` and `go test ./...` on a real runner; no pass is claimed without execution output.
- Normative source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/6f427c3d-2471-4cd8-8cae-2e2951918b51.
- Test commit: `21279e0e6056051da57b37d1e6f2aca71ee6465b`.


## 2026-12-18 — MS-VBAL 3.0 MsgBox constant name recognition

- [x] Add `vbDefaultButton4` to the semantic intrinsic-constant catalog so Option Explicit/name resolution recognizes the revision 3.0 constant.
- [x] Extend the existing `internal/semantic/builtins_test.go` intrinsic catalog test; no new test file.
- [ ] Still required: locate/implement runtime constant value injection as numeric value 768, and verify MsgBox argument behavior on an actual runtime path. Semantic catalog recognition alone does not establish the protocol constant's runtime value.
- [ ] Run semantic/interpreter tests and full suite on an executable runner.
- Source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/ce7ca04a-f873-423c-9dc7-1b7dda2983ea.
- Implementation commit: `5eba41e9095aadfd82f0266f0f8c094113204ca8`.
- Test commit: `1559819164778831cbb7690828cb0938f6177e49`.


## 2026-12-18 — Complete vbDefaultButton4 runtime constant resolution

- [x] Resolve `vbDefaultButton4` as `Long(768)` when no nearer variable shadows the built-in name.
- [x] Add runtime regression coverage for the numeric value and case-insensitive user-variable shadowing in the existing `internal/interpreter/context_test.go`.
- [x] Preserve the existing built-in constant lookup precedence: lexical/project variables win before built-in constants.
- [ ] Still audit MsgBox's accepted default-button combinations and runtime argument validation against the full MS-VBAL 3.0 clause.
- [ ] Execute focused and full Go tests on a real runner; no pass is claimed from GitHub file updates alone.
- Implementation commit: `2a6ec96b4daf731d26950906c5d3c6151d901432`.
- Test commit: `083f75550d7d75ecb5cc6a68ea1c4083928cea8f`.


## 2026-12-18 — MS-VBAL 3.0 Error relational comparison

- [x] Correct `CompareValues` so two standard Error values (codes 0..65535) compare by numeric code for all six relational operators.
- [x] A single Error operand paired with a non-Error (including Null) now raises VBA Type mismatch rather than propagating Error/Null.
- [x] Implementation-defined Error codes are not ordered; this implementation rejects them deterministically as Type mismatch because the protocol leaves their comparison result undefined.
- [x] Add regression coverage in the existing `internal/runtime/comparison_test.go`; no new test file.
- [ ] Continue the same clause audit for effective-value-type coercion and the Variant/String ordering exception; current `CompareValues` lacks declared-Variant provenance, so do not approximate that exception without carrying the required type metadata.
- [ ] Execute `go test ./internal/runtime -run 'TestCompareValues(StandardErrors|ErrorAgainst|ImplementationDefined)'` and full suite on a real runner.
- Normative source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/f8acd631-55c1-4199-bc1e-022aaab6d9c8.
- Implementation commit: `4e9f1f5eabb3e96dc30bf3837c1bb2725053cd45`.
- Test commit: `0b9f836e218e28855fc9ba1993a94449ee60e4b2`.


## 2026-12-18 — MS-VBAL 3.0 numeric Let-coercion entry point

- [x] Add a distinct `runtime.LetCoerceNumeric` API for the §5.5.1.2.1 assignment conversion matrix; keep it separate from explicit conversion functions (`Convert`/`CInt`/`CLng`) so expression-level conversion semantics are not conflated.
- [x] Restrict source and destination to supported VBA numeric value/declared types.
- [x] Reject NaN and positive/negative infinity with Overflow for floating-point source values, including same-kind assignment.
- [x] Reuse exact rational conversion and ties-to-even rounding for integral destinations and Currency; cover integral, floating and fixed-point cases in the existing `internal/runtime/coercion_test.go`.
- [x] Route typed `Let` assignments through `LetCoerceNumeric` at the shared `variable.prepareAssignment` boundary. This covers typed local/module/global storage and variable-backed proxy cells; array element and ByRef writes that commit through those cells inherit the conversion.
- [ ] Remaining integration audit: typed class/UDT fields and internal properties must be confirmed to use this storage boundary; host-backed properties need signature-aware declared-type metadata before coercion can be applied safely. Do not coerce Variant destinations or untyped host members.
- [ ] Expand boundary tests for Single magnitude/underflow, Currency range, Decimal destination precision, and every integral destination bound.
- [ ] Execute focused and full Go tests on an actual runner; no test pass is claimed.
- Normative source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/56fb78c3-a0ea-4bf0-8ee4-eb5f89bda4f7.
- Implementation commit: `3a4749eb4fc14b32519c4966794b7c1a8dc095a6`.
- Test commit: `c0febd82dbc5930efd38a0a15bc87655d601de6a`.
- Deterministic exact-tie test refinement: `8db5e29a1e59cb88fe1bf1df39e0e0aeea08d437`.

- Storage integration commit: `da919d7a85389c8615278cf4bc45ee1d673b07b9`.
- LongPtr source/destination support commit: `88f5218a19804d1d94c60763f12197937324e9c3`.
- Interpreter integration test commit: `a7bc7dced92e149dbf7fd537916f757dff3dd87`.


## 2026-12-18 — Numeric Let coercion for declared UDT fields

- [x] Propagate a declared numeric UDT field's target Kind into its l-value storage cell.
- [x] Reuse the shared variable.prepareAssignment path so numeric Let field writes apply LetCoerceNumeric, while Variant, fixed-length String, nested UDT, and array fields retain their existing specialized handling.
- [x] Add tie-to-even integration cases for Record.Count As Long in the existing internal/interpreter/context_test.go.
- [ ] Still audit typed array elements (their proxy cells carry element defaults), class Property Let/indexed property setters, host-backed properties, and ByRef write-back; host properties must use declared setter parameter metadata and must not guess types from returned values.
- [ ] Execute focused and full Go tests on an actual runner; no pass is claimed.
- Implementation commit: b078880d0468e6c1cb2a4f97f34a5432842a0305.
- Test commit: 556d2385b92d86820362c778df29b622b7b8c249.


## 2026-12-18 — Numeric Let coercion through array and class ByRef l-values

- [x] Add typed dynamic-array element coverage in the existing context_test.go: Long array elements receive 2.5 and 3.5 and assert ties-to-even results 2 and 4.
- [x] Preserve a numeric parameter's declared Kind on class Host/Property ByRef argument cells, so writes performed through the parameter cell use the shared Let-coercion path.
- [x] Add a Property Let ByRef regression in the existing property_let_byref_test.go that assigns 2.5 to a Long parameter and verifies the stored result is 2.
- [ ] Audit Property Let ByVal value-parameter initialization separately: its activation currently validates/converts typed argument values before the local cell is declared, so do not assume it uses Let-coercion.
- [ ] Audit Host-backed properties for declared setter parameter metadata; runtime getter values are not a safe substitute for declaration metadata.
- [ ] Run focused and full Go tests on an actual runner. No test pass is claimed from this editing session.


## 2026-12-18 — Numeric Let coercion in ByVal procedure/property parameter cells

- [x] After scalar ByVal parameter declaration, preserve its declared numeric Kind on the activation cell; assignments to the local parameter now pass through the same typed storage coercion boundary as other declared numeric variables.
- [x] Add a regression in the existing property_let_byval_test.go: the Property Let body assigns 2.5 to its Long ByVal value parameter and stores the result, expecting 2.
- [ ] Keep argument-entry conversion distinct from assignments made inside the parameter cell. The entry path still uses runtime.Convert; audit its protocol contract independently before changing it to LetCoerceNumeric.
- [ ] Confirm non-Property procedure parameter cells and optional typed defaults use the same declared-kind initialization contract; host-backed ByVal argument adapters remain a separate audit item.
- [ ] Execute focused and full Go tests on a real runner; no pass is claimed.

- Follow-up: forced-ByVal (parenthesized ByRef) scalar parameters also retain numeric declared Kind on their temporary activation cell (commit 6906726f800a803f18cbaaf17f6484c2ed9d1012).


## 2026-12-18 — Required and Optional ByVal parameter activation coverage

- [x] Confirm the ordinary scalar ByVal activation path marks the local parameter cell with its declared numeric Kind after argument-entry conversion.
- [x] Confirm omitted Optional defaults flow through the same scalar ByVal activation path; add a regression covering both required and omitted Optional Long parameters reassigned inside the procedure body.
- [x] Keep the tests in the existing `argument_binding_integration_test.go` module-level integration test file.
- [ ] Host-facing ByVal entry points need a dedicated regression through the public host invocation API; current binding feeds the same `invokeProcedure` activation path, but do not count that as independently tested.
- [ ] Re-audit the MS-VBAL numeric Let-coercion source/destination matrix against the full normative text before expanding or narrowing supported source kinds.
- [ ] Execute Go tests on a real runner; current Actions runner availability is unreliable.


## 2026-12-18 — Public Host ByVal numeric Let-coercion integration

- [x] Add a black-box regression through `Session.InvokePublicProcedureWithHostArguments` for a required `ByVal value As Long` parameter; the procedure assigns 2.5 to its local parameter and exposes the result through a public function.
- [x] Keep the regression in the existing root-level `host_argument_public_adapter_integration_test.go` public-adapter integration test module; no new test file.
- [x] Confirm the public Host ByVal invocation surface is now explicitly represented in the regression suite, rather than inferred solely from the internal `invokeProcedure` activation path.
- [ ] Run the focused public adapter test and full Go suite on a functioning runner; the test is committed but execution is not yet verified.
- [ ] Continue the normative MS-VBAL §5.5.1.2.1 source/destination matrix audit, including Decimal precision/range and Single overflow/underflow edges. This test covers one public invocation path, not the full conversion matrix.
- Test commit: `86c0f707370895bfc4d8c3b3e3daf3399f854714`.



## 2026-12-18 — MS-VBAL numeric Let-coercion pre-rounding range enforcement

- [x] Re-audit §5.5.1.2.1: every source must be finite where specified and within the destination's magnitude/range **before** rounding; checking only the rounded result can incorrectly accept out-of-range inputs.
- [x] Add exact-rational destination range checks for Byte, Integer, Long, LongLong/LongPtr, Single, Double, Currency, and Decimal before invoking the existing ties-to-even conversion.
- [x] Cover fractional values just beyond integral bounds, Currency and Decimal maxima, and the first representable Float64 value above MaxSingle that would otherwise round back to MaxSingle.
- [x] Verify exact integral endpoints remain accepted and finite Single underflow rounds to zero as the protocol permits.
- [x] Keep all numeric conversion tests in the existing `internal/runtime/coercion_test.go`; no new test file.
- [x] Correct the Decimal overflow test fixture to use the first representable Float64 value above the Decimal maximum; a Decimal value cannot itself represent an out-of-domain source value.
- [ ] Execute focused runtime coercion tests and the full Go suite on a functioning runner. Push Actions runs #24961–#24963 all failed before runner assignment (`runner_id: 0`, empty runner name, `steps: []`); this is infrastructure evidence, not a test failure or pass. No test pass is claimed.
- Normative source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/56fb78c3-a0ea-4bf0-8ee4-eb5f89bda4f7.


## 2026-12-18 — Exact Decimal-to-Single Let-coercion rounding

- [x] Remove the intermediate Float64 rounding when converting a finite numeric value to Single; round the exact rational source directly to IEEE-754 binary32 using the standard nearest/ties-to-even conversion.
- [x] Add a Decimal regression just above a Single midpoint that would double-round through Float64 to the wrong Single, plus an exact midpoint tie-to-even case.
- [x] Reuse the existing `internal/runtime/coercion_test.go`; no new test file.
- [ ] Execute focused runtime coercion tests and the full Go suite on a functioning runner. Push Actions run #24964 also failed before runner assignment (`runner_id: 0`, empty runner name, `steps: []`); no test pass is claimed.
- Normative source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/56fb78c3-a0ea-4bf0-8ee4-eb5f89bda4f7.


## 2026-12-18 — Complete numeric Let-coercion source/destination type matrix

- [x] Add a table-driven cross-product regression for all eight MS-VBAL numeric source value types (Byte, Integer, Long, LongLong, Single, Double, Currency, Decimal) against all eight numeric destination declared types.
- [x] Verify each of the 64 source/destination pairs succeeds for an in-range value and returns the exact destination subtype; retain separate boundary, overflow, non-finite, and rounding regressions for semantics.
- [x] Keep the matrix in the existing `internal/runtime/coercion_test.go`; no new test file.
- [ ] Execute focused runtime coercion tests and the full Go suite on a functioning runner; Latest Actions runs #24970–#24971: Go 1.23 Linux and Windows native Automation jobs failed before runner assignment (`runner_id: 0`, empty runner name, `steps: []`); #24970's Linux job was initially queued. These are infrastructure failures, not Go test results. No test pass is claimed.
- Normative source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/56fb78c3-a0ea-4bf0-8ee4-eb5f89bda4f7.


## 2026-12-18 — Binary Get Variant-array failure cursor boundaries

- [x] Extend the existing Binary dynamic Variant-array Get partial-payload regression to assert the file cursor remains at the exact number of bytes actually read (8 bytes: complete first Long element plus second descriptor and one payload byte).
- [x] Extend the complete-but-invalid Boolean payload regression to assert the cursor advances through all 10 bytes read before semantic payload rejection.
- [x] Retain assertions that every destination element remains unchanged on both I/O truncation and semantic decode failure.
- [x] Keep both cases in the existing `internal/interpreter/get_put_file_test.go`; no new test file.


- [x] Also assert Binary Get stops immediately after the unknown second Variant descriptor (8 bytes consumed), without attempting to read a payload whose width cannot be determined.
- [ ] Execute focused Binary Get tests and full Go suite on a functioning runner; Actions #24976–#24977 failed before runner assignment (`runner_id: 0`, empty runner name, `steps: []`). Latest run #24978 has Linux Go 1.23 queued while Windows native Automation again failed before runner assignment. No test pass is claimed; CI remains non-blocking.
- Normative basis: MS-VBAL §5.4.5.12 Get specifies the file-position update and descriptor-driven read; tests distinguish stream-read progress from atomic destination assignment. https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca.

## 2026-12-18 — Protocol baseline refresh: MS-VBAL revision 3.0

- [ ] Treat Microsoft's published MS-VBAL revision 3.0 (2026-08-18, Major) as the current normative baseline; prior 2014/2025 addendum citations remain historical evidence, not proof of 3.0 coverage.
- [ ] Retrieve and diff the full revision 3.0 document against the currently implemented 2.4/1.02-era rules; enumerate changed/new/removed grammar, static semantics, runtime semantics, intrinsic functions, and file/Automation contracts.
- [ ] Convert every revision 3.0 delta into tracked plan items and focused regressions before claiming protocol coverage; keep same-module tests consolidated.
- [ ] Do not mark any revision 3.0 clause covered based solely on legacy tests until the normative text has been checked.
- Authority: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/d5418146-0bd2-45eb-9c7a-fd9502722c74 (published 2026-08-18, Protocol Revision 3.0, Major).


## 2026-12-18 — Get/Put explicit record-number Let-coercion

- [x] Add Random Put and Get regressions proving explicit fractional record numbers are Let-coerced to Long before record positioning.
- [x] Pin midpoint-to-even behavior with `2.5` selecting record 2 for both statements.
- [x] Keep the cases in the existing `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Run focused Get/Put tests and full Go suite on a functioning CI runner; current observed Actions runs #24978–#24979 failed at workflow level. No test pass is claimed.
- Normative source: MS-VBAL §5.4.5.11 Put and §5.4.5.12 Get. https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca.


### Follow-up — Binary byte-position coercion matrix
- [x] Extend the same Get/Put integration test to cover explicit Binary byte positions as well as Random record numbers.
- [x] Verify both Binary Get and Put use the same Long Let-coercion path for fractional positions (`2.5` → `2`).
- [x] Keep all cases in `internal/interpreter/get_put_file_test.go`.
- [ ] Focused and full test execution remains pending a functioning Actions runner. Runs #24982 and #24983 have now both failed before runner assignment on both Linux and Windows (`runner_id=0`, empty runner name, no steps); no test step executed and no Go test result is available.


## 2026-12-18 — Seek explicit-position Let-coercion

- [x] Add Random Seek regression proving a fractional explicit record number is Let-coerced to Long before record positioning (`2.5` selects record 2).
- [x] Add Binary Seek regression proving a fractional explicit byte position is Let-coerced to Long before byte positioning (`2.5` selects byte 2).
- [x] Verify resulting positions through a subsequent implicit Get, not only by inspecting an internal cursor.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Run focused Get/Put/Seek tests and full Go suite on a functioning runner. Latest Actions runs #24982–#24985 failed before runner assignment on Linux and Windows (`runner_id=0`, no steps); no test pass is claimed.
- Normative basis: MS-VBAL §5.4.5.3 Seek and file-position semantics. https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/2fd9c1be-0d9a-4b29-b5ac-c9d51ce483cf.


### Follow-up — Seek coercion midpoint and range boundaries
- [x] Pin the upper midpoint tie: Binary Seek `3.5` Let-coerces to Long `4`.
- [x] Verify a value coercing to zero (`0.4`) is rejected by the positive-position rule.
- [x] Verify a value above signed VBA Long maximum (`2147483648`) is rejected.
- [x] Assert rejected Seek leaves both cursor and file length unchanged.
- [x] Keep the regressions in the existing Get/Put file-position integration test file.
- [ ] Execute focused and full Go suites on an available CI runner; latest observed runs #24986–#24987 failed before runner assignment, so no test execution is evidenced.


## 2026-12-18 — EOF semantics for Output mode
- [x] Audit EOF behavior against Microsoft VBA language/reference documentation.
- [x] Implement the explicit rule that EOF returns True for files opened For Output, regardless of current stream position.
- [x] Add a regression that writes data, rewinds the Output stream, and still expects EOF=True while LOF continues reporting the byte length.
- [x] Keep the test in the existing `internal/interpreter/builtin_file_io_test.go` file.
- [ ] Run focused file-I/O tests and full Go suite on a functioning runner.
- Normative reference: Microsoft VBA EOF function remarks state that EOF always returns True for files opened For Output: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/eof-function.


## 2026-12-18 — Random/Binary EOF follows Get completion state
- [x] Cross-check EOF semantics against Microsoft VBA EOF remarks: Random/Binary EOF remains False until a Get cannot read a complete record; seeking beyond EOF alone does not set EOF.
- [x] Track whether the most recent Random/Binary Get ended at EOF or unexpected EOF.
- [x] Clear the incomplete-Get state after a subsequent complete Get.
- [x] Preserve sequential-mode position/size behavior and Output-mode always-True behavior.
- [x] Add Random and Binary regressions to the existing `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Run focused file-I/O tests and the full Go suite on a functioning runner.
- Normative reference: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/eof-function.


## 2026-12-18 — Loc mode-specific units
- [x] Audit the published VBA Loc contract: Random reports the current record number; sequential modes report the byte position divided by 128; Binary reports the byte position.
- [x] Correct Input, Output, and Append Loc results to use 128-byte units.
- [x] Preserve Random record-index and Binary byte-position behavior.
- [x] Add focused mode regressions (Input, Append, Output, Binary) in the existing `internal/interpreter/builtin_file_io_test.go`.
- [x] Update existing sequential Loc expectations in the same module's tests and built-in expression tests.
- [x] Add partial Random Get coverage: an incomplete second record leaves Loc at the last complete record (1), while EOF becomes True.
- [ ] Cross-check partial Random Get Loc semantics against MS-VBAL 3.0 and a reference VBA runtime; the public VBA Loc page describes the last record read/written but does not spell out incomplete-record behavior.
- [ ] Run focused file-I/O tests and full Go suite on a functioning runner.
- Normative reference: Microsoft VBA Loc function remarks: https://learn.microsoft.com/en-us/office/vba/Language/Reference/user-interface-help/loc-function.
- Protocol baseline reminder: published MS-VBAL revision 3.0 (2026-08-18 Major) remains the required complete audit target: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/d5418146-0bd2-45eb-9c7a-fd9502722c74.


### Loc follow-up — Random record transitions
- [x] Assert Loc after consecutive implicit Random Gets reports the last completed record.
- [x] Assert Loc after explicit-then-implicit Random Gets reports the last completed record.
- [x] Assert Loc after Seek followed by implicit Random Gets reports the last completed record.
- [x] Assert Loc after explicit-then-implicit Random Puts reports the last written record.
- [x] Keep all statement-level cases in the existing `internal/interpreter/get_put_file_test.go`.
- [ ] Confirm Loc behavior after a partially consumed Random Get against MS-VBAL 3.0 and a reference VBA runtime; do not infer it solely from the current cursor.


### Protocol source access — MS-VBAL revision 3.0
- [x] Reconfirm Microsoft's current Published Version: revision 3.0, Major, dated 2026-08-18.
- [x] Re-open the official Learn publication page and verify that the 3.0 PDF, DOCX, and consolidated ZIP download entries are published.
- [ ] Retrieve and parse the actual 3.0 document; current web access to the Azure-hosted downloads returns an inaccessible/internal-error response, so no complete 3.0 clause audit is claimed.
- Source page: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/d5418146-0bd2-45eb-9c7a-fd9502722c74.


### Loc follow-up — Binary last-byte semantics
- [x] Verify Loc after Binary Get reports the last byte read, not the next byte position.
- [x] Verify Loc after Binary Put reports the last byte written.
- [x] Keep both cases inside the existing `internal/interpreter/builtin_file_io_test.go` module test file.
- [ ] Run these regressions and the full Go suite on a functioning CI runner.


### Loc follow-up — last I/O position versus Seek cursor
- [x] Re-check the published Loc contract: Random reports the last record read/written; Binary reports the last byte read/written. Seek reports/changes the next I/O pointer and must not itself advance Loc.
- [x] Replace Random/Binary Loc's derived stream-cursor value with per-open-file last-I/O state.
- [x] Update successful Random Get/Put to record the last completed record; incomplete Random Get/Put preserves the last completed record.
- [x] Update Binary Get/Put to record the last byte actually consumed/accepted, including partial I/O before an error.
- [x] Keep sequential Loc derived from current byte position / 128, as the reference explicitly treats it as informational.
- [x] Add regressions for Seek not changing Loc, partial Binary Get, and partial Random Get preserving the prior completed record.
- [ ] Confirm partial Random Get behavior on an actual VBA runtime; the published table defines the last record read/written but does not explicitly describe an incomplete record.
- [ ] Run focused and full Go test suites on a functioning runner.
- Normative references: Microsoft VBA Loc function https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/loc-function; MS-VBAL v20140424 §6.1.2.5.1.8 Loc (indexed copy of Microsoft specification): https://download.microsoft.com/download/0/a/6/0a6f7755-9af5-448b-907d-13985accf53e/%5Bms-vbal%5D.pdf#page=199.
- Note: the previous Loc tests treated Seek cursor as Loc in Random/Binary modes; this follow-up corrects those assertions and the implementation.


### Loc follow-up — Binary partial write boundary
- [x] Verify a failed Binary Put that accepts a byte prefix still reports the last byte actually written through Loc.
- [x] Verify a subsequent Seek does not overwrite the previous Binary Loc value.
- [x] Reuse the existing Get/Put integration test file for the partial-write case.
- [ ] Run focused and full Go tests when CI provides an assigned runner.

## 2026-12-19 — FileDateTime filesystem capability and missing-path coverage

- [x] Verify the public FileDateTime built-in rejects use when no filesystem capability is configured.
- [x] Verify a missing path is reported as an error rather than returning a zero Date value.
- [x] Keep both regressions in the existing internal/interpreter/builtin_filesystem_test.go filesystem-module test file; no new test file.
- [ ] Execute the focused filesystem tests and full Go suite on a functioning runner. The latest main Actions run (HEAD before this test-only commit) failed at workflow level with no job steps reported; no test pass is claimed.
- Normative basis: MS-VBAL §6.1.2.5.1.5 FileDateTime specifies a file pathname and an error when the pathname is not found. The published MS-VBAL revision 3.0 audit remains separately open; this regression does not imply full 3.0 coverage.


## 2026-12-19 — FileDateTime empty-path validation

- [x] Reject an empty PathName before consulting the filesystem provider; an empty pathname is not a file name and must not accidentally resolve through a permissive/virtual provider.
- [x] Add a regression whose fake provider deliberately contains an empty-string entry, proving the built-in rejects the argument rather than returning metadata for it.
- [x] Reuse internal/interpreter/builtin_filesystem_test.go; no new test file.
- [ ] Execute focused filesystem tests and go test ./... on a functioning runner. The latest push Actions run #25051 failed before exposing job steps/logs (steps: null); no test pass is claimed and CI remains non-blocking.
- Normative basis: MS-VBAL §6.1.2.5.1.5 requires a PathName specifying a file name and raises an error when the pathname is not found; an empty string cannot identify a file. Microsoft reference: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/filedatetime-function.


## 2026-12-19 — FileLen empty-path validation

- [x] Reject an empty required PathName before filesystem capability lookup or Stat; the built-in must not accept a provider-specific empty-string entry as a file.
- [x] Add a regression with an explicit empty-string entry in the fake filesystem to prove validation happens before lookup.
- [x] Reuse `internal/interpreter/builtin_filesystem_test.go`; no new test file.
- [ ] Execute focused filesystem tests and `go test ./...` on a functioning runner. CI remains non-blocking; no test pass is claimed without executable output.
- Normative basis: Microsoft VBA FileLen documents `pathname` as a required string expression specifying a file and returns the file length in bytes. https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/filelen-function.


## 2026-12-19 — GetAttr empty-path validation

- [x] Reject an empty required PathName before filesystem capability lookup or Stat.
- [x] Add a regression with a fake filesystem entry for the empty key, ensuring provider behavior cannot make the invalid argument succeed.
- [x] Reuse `internal/interpreter/builtin_filesystem_test.go`; no new test file.
- [ ] Execute focused filesystem tests and `go test ./...` on a functioning runner; no passing test result is claimed until executable output is available.
- Normative basis: Microsoft VBA GetAttr documents a required pathname string expression specifying a file name. https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/getattr-function.


## 2026-12-19 — Dir empty-path enumeration reset

- [x] Lock down the documented distinction between `Dir()` (continue the active enumeration) and `Dir("")` (an explicit empty pathname starts no search and clears the previous cursor).
- [x] Add a regression that starts a wildcard enumeration, calls `Dir("")`, then verifies `Dir()` cannot resume stale matches.
- [x] Keep the case in `internal/interpreter/builtin_filesystem_test.go`; no additional test file.
- [ ] Run focused filesystem tests and `go test ./...` when a functioning runner is available; no test pass is claimed yet.
- Reference: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/dir-function.


## 2026-12-19 — Dir wildcard protocol correction

- [x] Align `Dir` wildcard matching with MS-VBAL §6.1.2.5.1.2: only `*` and `?` are wildcard operators.
- [x] Treat `#` and square brackets as literal filename characters; do not import the richer `Like` character-class syntax into `Dir`.
- [x] Replace the former tests that incorrectly expected `#` digit matching and bracket classes with focused positive/negative literal and wildcard cases in the existing `builtin_filesystem_test.go`.
- [ ] Execute focused filesystem tests and `go test ./...` on a functioning runner; no passing test result is claimed until executable output is available.
- Normative basis: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/bebf1c39-de9f-4e6e-b25b-f05dbf77f091 and https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/dir-function.


## 2026-12-19 — Dir enumeration requires a pathname

- [x] Match the documented Dir state contract: a no-argument call without an active enumeration returns an error rather than silently returning an empty string.
- [x] Keep the end-of-enumeration call behavior: the call that discovers exhaustion returns an empty string and clears the cursor; a later no-argument call errors until a new pathname is supplied.
- [x] Verify that Dir("") , invalid attribute masks, and provider path-resolution failures clear the old cursor; subsequent Dir() calls fail instead of reviving or silently continuing stale state.
- [x] Consolidate all regressions in internal/interpreter/builtin_filesystem_test.go.
- [ ] Run focused and full Go tests when a runner is available; no test pass is claimed without execution output.
- Normative reference: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/dir-function.


## 2026-12-19 — Dir Macintosh attribute capability boundary

- [x] Recognize the documented Macintosh-only vbAlias flag (64) without treating it as a Windows flag.
- [x] Accept MacID values greater than 256 only through an explicit filesystem-provider capability; unsupported providers return a clear error instead of fabricating file-type matches.
- [x] Delegate MacID pathname interpretation and file-type selection to the provider, which owns host-specific filesystem semantics.
- [x] Filter alias entries only when vbAlias is requested; retain tests in internal/interpreter/builtin_filesystem_test.go.
- [ ] Audit/implement the MacID(constant) intrinsic conversion and Windows/macOS platform-specific error behavior; this change currently routes numeric MacID selectors only.
- [ ] Run focused and full Go tests on a functioning runner; no test pass is claimed without execution output.
- Normative references: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/dir-function and https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/macid-function.


## 2026-12-19 — GetAttr / SetAttr protocol corrections

- [x] Return `GetAttr` as VBA `Integer` rather than `Long`; preserve the directory bit when metadata uses either supported directory representation.
- [x] Reject `SetAttr` against a file that is currently open in this evaluation context, before invoking provider metadata mutation.
- [x] Accept the documented `vbAlias` (64) value at the language boundary and let the filesystem provider decide whether the host supports it; keep unsupported-host behavior explicit.
- [x] Add regression tests in the existing `builtin_filesystem_test.go` for Integer return kind, directory-bit synthesis, open-file rejection, and provider rejection of unsupported vbAlias.
- [ ] Run focused filesystem tests and `go test ./...` when a runner is available; no passing test result is claimed without execution output.
- Normative references: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/getattr-function, https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/setattr-statement, and https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/dir-getattr-and-setattr-constants.


## 2026-12-19 — SetAttr open-file identity regression

- [x] Extend the existing filesystem open-file guard table to verify `SetAttr` returns the established VBA file-already-open error (number 55) before mutation.
- [x] Verify `SetAttr` uses provider-defined path identity, including case-insensitive Windows-style paths, just like `FileCopy` and `Kill`.
- [x] Keep these cases in the existing `builtin_filesystem_open_file_guard_test.go` rather than creating another test file.
- [ ] Run focused filesystem guard tests and the full Go suite when a runner is available.
- Normative basis: Microsoft VBA documents a run-time error when `SetAttr` targets an open file: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/setattr-statement.


## 2026-12-19 — Filesystem metadata error mapping

- [x] Add provider-driven regression coverage for FileLen, FileDateTime, GetAttr, and SetAttr when metadata lookup fails.
- [x] Verify missing-file errors preserve fs.ErrNotExist and map to VBA 53; missing-directory-component errors preserve ErrPathNotFound and map to VBA 76.
- [x] Keep the cases in the existing builtin_filesystem_path_errors_test.go, grouped with filesystem path/error semantics.
- [ ] Run focused filesystem path-error tests and go test ./... when a runner is available.
- Provider contract: return fs.ErrNotExist for a missing target file and ErrPathNotFound when a required path component is missing; see FileSystem documentation in internal/interpreter/builtin_filesystem.go.


## 2026-12-19 — Random Variant/String length sentinel protocol audit

- [x] Re-check MS-VBAL §5.4.5.11 against the existing Random String boundary tests and Variant codec.
- [x] Confirm the normative table specifies a 16-bit Random String length prefix and says values greater than 64 KiB use the FF FF sentinel.
- [x] Confirm the cited normative text does not define the subsequent extended-length byte layout; do not invent a continuation format or silently interpret FF FF as an ordinary 65,535-byte length.
- [x] Retain explicit rejection of the unresolved sentinel in the existing vba_variant_file_codec_test.go; current encoder remains bounded to the representable non-sentinel range.
- [ ] Resolve the post-sentinel representation using a normative clarification or reference-runtime interoperability evidence before enabling extended lengths.
- Normative reference: MS-VBAL §5.4.5.11, Variant Data File Type Descriptors / Binary File Data Formats, https://download.microsoft.com/download/0/a/6/0a6f7755-9af5-448b-907d-13985accf53e/[ms-vbal].pdf (PDF page 113).


## 2026-12-19 — Scalar Variant array-value descriptor boundary

- [x] Confirm the scalar Variant descriptor table contains only the explicitly defined scalar subtypes; an Array-kind value is not a scalar descriptor.
- [x] Add `TestVBAFileVariantScalarRejectsArrayPayload` to the existing `internal/interpreter/vba_variant_file_codec_test.go`, asserting Binary and Random scalar encoders reject a Variant whose current value is an array rather than inventing a descriptor.
- [x] Preserve the dedicated Variant-array serialization path; this test does not claim nested arrays are supported or rejected by the complete Put/Get protocol.
- [ ] Execute the focused Variant codec tests and `go test ./...` on a functioning Go 1.23 runner. Latest observed run #25097 failed before runner assignment (both jobs have empty runner names and no steps); no test pass is claimed.
- [ ] Continue LP-03/LP-06: audit whether a Variant array element may itself contain an array under MS-VBAL 3.0, then cover the dedicated array wire path and Get assignment/cursor commit boundary with normative evidence.
- Test commit: `09e909b861c67ebfbff04b6518b4756a9fd7d33a`.


## 2026-12-19 — Nested Variant-array descriptor boundary

- [x] Mapped the MS-VBAL 5.4.5.11 Put descriptor table to the scalar Variant codec: there is no Array descriptor.
- [x] Added `TestVBAFileVariantArrayRejectsNestedArrayElement` in the existing Variant codec test file for both Binary and Random modes.
- [x] Reviewed existing Get integration tests for Binary and Random malformed Variant-array elements; destination publication is deferred until all elements decode successfully.
- [ ] Continue normative audit of array-valued Variant restrictions and verify against a reference VBA runtime where available.
- [ ] Execute tests when a functioning Go runner is available; no pass is claimed.
- Test commit: `fafc60541951d29fa849f652b3767fcd3e6adf83`.


## 2026-12-19 — Binary Variant String destination-width validation

- [x] Confirm Binary Variant String payloads have no per-value length prefix; the destination String's existing UTF-16 width determines the byte count.
- [x] Reject Binary Variant String decoding into a non-String destination instead of silently treating Empty/Null/other Variant values as zero-width Strings and leaving the stream cursor misaligned.
- [x] Add a focused regression for rejected Empty destination and successful exact-width String destination in the existing `internal/interpreter/vba_variant_file_codec_test.go` module test file.
- [ ] Execute focused Variant codec tests and `go test ./...` on a functioning runner; implementation and regression are committed but remain execution-unverified until job steps are available.
- Scope: this is a defensive precondition for the documented Binary wire layout; it does not claim automatic String-width discovery or overall Variant-array protocol completion.


## 2026-12-19 — Binary Variant-array String width and atomicity

- [x] Add a Binary Variant-array round-trip regression with a String element followed by a Long element, proving the destination String width keeps the following descriptor/payload aligned.
- [x] Add a malformed-destination regression proving an Empty destination cannot infer the width of a Binary String element, and failed array decoding leaves the original destination unchanged.
- [x] Keep both cases in the existing `internal/interpreter/vba_variant_file_codec_test.go` module test file.
- [ ] Execute focused Variant codec tests and `go test ./...` on a functioning Go runner; no pass is claimed without execution output.
- Protocol boundary: Binary Variant String has no per-element length prefix; Get therefore requires the caller's destination String width. This is a precondition, not an implementation of automatic width inference.


## 2026-12-19 — Complete scalar subtype coverage for Variant arrays

- [x] Add one table-driven Binary/Random Variant-array round-trip regression spanning Empty, Null, Integer, Long, Single, Double, Currency, Date, String, Error, Boolean, Decimal, and LongLong.
- [x] Use an explicit eight-character destination String in Binary mode to exercise the no-length-prefix contract; Random mode starts from Empty and verifies descriptor-based String length decoding.
- [x] Keep the coverage in the existing `internal/interpreter/vba_variant_file_codec_test.go` module test file.
- [ ] Execute focused Variant codec tests and `go test ./...`; no test pass is claimed until a functioning runner reports results.
- [ ] Continue auditing array Get/Put integration, file cursor behavior, multidimensional bounds, and normative descriptor constraints; scalar-array round trips alone do not establish full LP-03 completion.


## 2026-12-19 — Multidimensional Variant-array bounds preservation

- [x] Add a Binary/Random codec regression for a 2×2 Variant array with negative and non-zero lower bounds ([-2..-1], [3..4]).
- [x] Verify values at each declared VBA subscript after decode, not merely flattened element order.
- [x] Verify decoding preserves both dimensions and their original bounds.
- [x] Keep the case in the existing `internal/interpreter/vba_variant_file_codec_test.go` module test file.
- [ ] Execute focused Variant codec and Get/Put integration tests on a functioning Go runner; no test pass is claimed without execution output.
- [ ] Extend coverage to multidimensional Get/Put source integration, UDT-contained Variant arrays, and file cursor behavior; this codec-level case does not close LP-03/LP-06.


## 2026-12-19 — Random multidimensional dynamic Variant-array Get/Put integration

- [x] Add a source-level Random-mode Put/Get round trip for a heterogeneous 2×2 dynamic Variant array with bounds `(-1 To 0, 2 To 3)`.
- [x] Verify the emitted rank/dimension descriptor and representative element descriptor/payload bytes, including Random String length metadata and record padding.
- [x] Erase the dynamic array before Get so the integration path must reconstruct rank, sizes, and lower bounds from the Random record descriptor.
- [x] Verify all four values by their original two-dimensional VBA subscripts after Get.
- [x] Keep the integration case in the existing `internal/interpreter/get_put_file_test.go` file alongside related Get/Put tests.
- [ ] Execute the focused Get/Put test and `go test ./...` on a functioning Go runner; no test pass is claimed without execution output.
- [ ] Continue auditing UDT-contained Variant arrays, malformed dynamic descriptors, and cursor behavior at record boundaries; this single round trip does not close LP-03/LP-06.


## 2026-12-19 — UDT Variant-member protocol boundary

- [x] Audit explicit UDT layout validation against the scalar file-value codec: Variant has no fixed scalar width and cannot be represented as an ordinary UDT member.
- [x] Add a regression that rejects a scalar Variant UDT member.
- [x] Add a regression that rejects a fixed UDT array whose element kind is Variant; do not silently treat a Variant array as a fixed-width UDT member.
- [x] Keep both cases together in the existing `internal/interpreter/get_put_file_test.go` module test file.
- [ ] Execute the focused UDT layout tests and `go test ./...` on a functioning Go runner; no test pass is claimed without execution output.
- [ ] Continue LP-06 with supported nested UDT/fixed-array combinations, field offsets, and malformed-record atomicity. Variant-array-in-UDT is tracked as a protocol rejection boundary, not an implementation feature.


## 2026-12-19 — UDT array-shape rejection boundary (scope correction)

- [x] Correct the prior test scope: the runtime `Kind` enum has no `VariantKind`; Variant is represented by a container whose actual value subtype is separate. A test must not refer to a nonexistent kind or claim to construct a Variant-typed field.
- [x] Replace that invalid test with focused validation cases for a dynamic array UDT member and an array whose element kind is itself Array; both are rejected by the explicit fixed-layout validator.
- [x] Keep the cases in the existing `internal/interpreter/get_put_file_test.go` module test file.
- [ ] Execute the focused UDT layout tests and `go test ./...` on a functioning Go runner; no test pass is claimed without execution output.
- [ ] Verify the MS-VBAL UDT member restrictions separately against the normative specification before adding any test that labels a specific source declaration as a Variant member. Do not treat unsupported runtime Kind combinations as proof of Variant-specific protocol coverage.


## 2026-12-19 — Sequential UDT Variant and dynamic Variant-array stream coverage

- [x] Distinguish explicit fixed-offset UDT layouts (`VBAUDTLayout`) from declaration-ordered sequential stream layouts (`VBAUDTStreamLayout`); the latter explicitly supports Variant members and dynamic array members.
- [x] Add one consolidated regression in `internal/interpreter/vba_udt_layout_test.go` covering a scalar Variant member plus a dynamic Variant-array member in the same sequential UDT stream.
- [x] Verify heterogeneous element subtype descriptors/payloads, negative lower-bound preservation, and exact consumed-byte accounting when trailing bytes follow the UDT stream value.
- [ ] Run focused UDT layout tests and full Go suite on a functioning runner; no execution result is currently available.
- [ ] Extend coverage to nested sequential UDT containing Variant/dynamic-array fields and malformed later fields, verifying the decoder reports exact consumed length and does not expose partial values.
- [ ] Continue checking each supported stream-field shape against the MS-VBAL record serialization requirements; this item does not establish 100% protocol coverage.


## 2026-12-19 — Nested sequential UDT Variant-array and malformed-tail coverage

- [x] Add a nested sequential UDT whose child layout contains both a scalar Variant member and a dynamic Variant-array member.
- [x] Exercise parent Random-stream encoding/decoding with a scalar prefix and trailing scalar, proving nested fields compose in declaration order and preserve following-field alignment.
- [x] Verify nested Variant subtype, dynamic-array heterogeneous values, and negative lower bounds after decoding.
- [x] Truncate the final parent scalar after the nested child has decoded; assert the decoder returns an error with zero consumed bytes and no partially exposed field map.
- [x] Keep the regression in the existing `internal/interpreter/vba_udt_layout_test.go` module test file.
- [ ] Execute focused UDT tests and the full Go suite on a functioning runner; no pass is claimed without runner output.
- [ ] Continue LP-05/LP-06 with nested malformed descriptors at each field boundary, zero-length arrays, and record-length/cursor interaction in the actual file I/O integration path.


## 2026-12-19 — Exhaustive nested UDT stream truncation boundaries

- [x] Extend the consolidated nested sequential UDT regression to try every strict prefix of a valid encoded record.
- [x] Cover truncation at all byte boundaries spanning the parent prefix, nested Variant descriptor/payload, dynamic Variant-array descriptor/bounds/elements, and parent tail.
- [x] Require every incomplete prefix to fail atomically with zero consumed bytes and a nil decoded field map.
- [x] Keep coverage in `internal/interpreter/vba_udt_layout_test.go`; no new test file added.
- [ ] Execute the focused UDT test and full Go suite on a functioning runner; no local or CI pass is claimed.
- [ ] Investigate zero-element dynamic-array representation and verify its wire descriptor against MS-VBAL before adding protocol assertions; do not infer a representation from runtime allocation semantics alone.


## 2026-12-19 — Dynamic UDT array allocation-state audit

- [x] Cross-check the dynamic-array descriptor shape against the VBA Put/Get documentation: the descriptor is `2 + 8 * NumberOfDimensions` bytes and accompanies dynamic arrays written as UDT members.
- [x] Cross-check MS-VBAL array declaration semantics: array dimensions are bounded by 60, and each dimension requires lower bound <= upper bound; the runtime's allocated-array constructor enforces at least one dimension and non-empty inclusive bounds.
- [x] Add a regression in the existing UDT stream test file proving an unallocated dynamic-array value (zero dimensions) cannot be serialized as an allocated UDT dynamic-array member.
- [x] Retain malformed zero-rank/zero-size descriptor rejection coverage in the existing Random/Binary descriptor matrix.
- [ ] Do not infer that a zero-rank dynamic-array descriptor is a valid Put representation merely from the MS-VBAL abstract Array value domain's empty/no-dimension case; obtain a normative Put rule or interoperability evidence before changing the wire format.
- [ ] Continue LP-05 by auditing record-length/cursor handling when a dynamic-array UDT member is followed by another member and when the record boundary truncates the descriptor or payload.


## 2026-12-19 — LP-05 record-boundary integration follow-up

- [x] Resume from the current `main` head `3115f9fccfa36534186220d50395640a3b35d32f` (`docs: record dynamic UDT array allocation-state audit`); preserve the existing P0 language-protocol workstream and consolidated module-test ownership.
- [x] Confirm the current UDT stream codec tests cover nested Variant/dynamic-array members, following-member alignment, exact consumed-byte accounting, and atomic rejection of every truncated encoded prefix in `internal/interpreter/vba_udt_layout_test.go`.
- [x] Confirm the current file-I/O integration tests are grouped in `internal/interpreter/get_put_file_test.go`; codec-level consumed-byte tests do not by themselves prove the actual Get/Put file pointer and Random record-boundary behavior.
- [ ] LP-05 next implementation slice: add source-level Get/Put integration cases for a UDT containing a dynamic-array member followed by a scalar member, in both Random and Binary modes; verify the following scalar remains aligned and Get publishes no partial destination on a malformed/truncated record.
- [ ] Before asserting cursor rollback/commit behavior, trace the actual file pointer update path and compare it with MS-VBAL §5.4.5.10/§5.4.5.11 and the Random record-length rules. Keep any normative ambiguity explicit; do not infer cursor semantics from codec-level `consumed` values.
- [ ] Add all file-I/O regressions to the existing `internal/interpreter/get_put_file_test.go`; do not create a separate test file. Keep UDT codec-specific cases in `internal/interpreter/vba_udt_layout_test.go`.
- [x] Inspect push Actions run #25135 for the current head: it concluded `failure`, but the connector exposes no executable job-step evidence. Per project policy this is CI infrastructure evidence only, does not block implementation, and is neither a source-level test failure nor a passing test result.
- Status: LP-05 remains **In progress**; LP-03/LP-06 remain **In progress**; LP-07 remains **CI infrastructure degraded / non-blocking**. No 100% protocol-coverage claim and no test-pass claim is made.
- Normative references: [MS-VBAL §5.4.5.11 Put Statement](https://learn.microsoft.com/th-th/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca), [Office VBA Get statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/get-statement), and [MS-VBAL §5.4.5.1 Open Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/29a62f38-5bf6-4e08-9dae-0094e377058b).


## 2026-12-19 — Dynamic UDT tail truncation and live Get/Put integration gap

- [x] Add `TestVBAUDTStreamDynamicArrayTailRejectsEveryTruncatedPrefix` to the consolidated `internal/interpreter/vba_udt_layout_test.go`; it checks dynamic Long-array member + following Long, Random/Binary parity, exact consumed bytes, every strict prefix, and atomic decoder failure.
- [x] Trace `executePutFile` and the corresponding Get path: source-level UDT operations currently use the fixed `VBAUDTLayout` registry and fixed-layout codec, while `VBAUDTStreamLayout` is a separate codec and is not yet connected to source execution.
- [ ] LP-05 P0 bridge: add declaration-identity-scoped stream-layout registration/lookup and integrate it into source Get/Put while retaining fixed-layout compatibility.
- [ ] After integration, add Random and Binary source-level round trips with dynamic-array member followed by scalar; assert no partial destination mutation on malformed/truncated input and verify implicit/explicit record cursor behavior.
- [ ] Do not report source-level support based on codec-only tests. Do not change partial-read cursor semantics without normative/reference-runtime evidence.
- Test commits: `ab8d58f7b053f0e9e167e90b08e0bc9ae15f6632`, `ffe0d00efd67eb7b5e031ab1f51e35f4ab6bd9ba`. Execution unverified; no CI pass claimed.


## 2026-12-19 — Revalidation of the next P0 UDT integration slice

- [x] Re-read the active plan and revalidated that `main` is at `94e7cd7728186d6f58a6f43df0933f9f965739a6`; the branch head is the same SHA.
- [x] Reconfirmed the latest implementation boundary: `VBAUDTStreamLayout` carries declaration-order, variable-width members and supports Variant/dynamic arrays, while the source file-I/O path still relies on the fixed-offset `VBAUDTLayout` contract.
- [x] Reconfirmed the stream-layout metadata already has a `TypeIdentity` field, so the integration must preserve the exact module/project declaration identity and must not resolve a UDT by its display name alone.
- [ ] LP-05/LP-03 P0: add a declaration-driven stream-layout resolver for module UDT declarations. Preserve source member order; support scalar, fixed String, Variant, fixed/dynamic array, nested UDT, and nested UDT-array members only where the declaration and stream codec both define an unambiguous representation. Reject unsupported declarations explicitly.
- [ ] Add a context-scoped registration/lookup keyed by the canonical UDT declaration identity (project + module + type), with collision and stale-layout protections. Do not replace or weaken the existing fixed-layout registry/API.
- [ ] Integrate the resolved stream layout into the actual source-level Random/Binary Get/Put dispatch. Keep existing fixed-layout behavior for callers that explicitly provide a fixed ABI layout; do not guess ABI alignment or record length.
- [ ] Extend only the existing `internal/interpreter/get_put_file_test.go` and `internal/interpreter/vba_udt_layout_resolver_test.go` / `vba_udt_layout_test.go` files. Required end-to-end matrix: Random and Binary; dynamic scalar array followed by scalar; nested UDT; malformed descriptor and every truncated tail; unchanged destination on failed Get; exact record/cursor behavior.
- [ ] Before committing cursor semantics, trace actual Get/Put dispatch and compare with MS-VBAL §§5.4.5.10–5.4.5.11. Codec consumed-byte atomicity is not proof of file cursor rollback.
- Validation: current push run #25141 for this head concluded `failure`; the connector has not provided actionable test-step evidence. Per project policy this does not block implementation and is not a source-level test failure or a passing test result.
- Status remains LP-03 **In progress**, LP-05 **In progress**, LP-06 **In progress**, LP-07 **CI infrastructure degraded / non-blocking**. No 100% coverage claim and no test-pass claim.


## 2026-12-19 — Declaration-driven UDT stream layout foundation

- [x] Add `BuildVBAUDTStreamLayout(moduleName, typeName)` alongside the existing ABI-profiled fixed-layout resolver. It preserves declaration order and does not infer host alignment.
- [x] Resolve scalar members, explicitly fixed-width String members, Variant scalar members, literal-bound fixed arrays, dynamic scalar arrays, nested UDT members, and dynamic/fixed nested UDT arrays where their stream descriptors are explicit.
- [x] Attach the canonical registered UDT declaration identity to each resolved stream layout and to nested layouts.
- [x] Add context-scoped `RegisterVBAUDTStreamLayout` / identity-only lookup with declaration existence, field count/order, duplicate identity collision, and snapshot isolation checks. Keep this registry separate from fixed-offset `udtLayouts`.
- [x] Add resolver and registry regressions to the existing `vba_udt_layout_resolver_test.go`; no new test file.
- [ ] Review and strengthen registration compatibility checks to compare the full declaration-derived field shape, not only field count/name/order, before treating re-registration as idempotent.
- [ ] Add Variant-array declaration resolution and all legal String array forms only after confirming AST representation and MS-VBAL storage grammar. Unsupported/ambiguous declarations must remain explicit errors.
- [ ] Wire the stream registry into actual source-level Random/Binary Get/Put dispatch. This increment does not yet change source execution; codec and resolver support must not be mistaken for end-to-end language support.
- [ ] Add end-to-end source tests to the existing `get_put_file_test.go` for dynamic scalar array + following scalar, nested UDT, Random/Binary round trips, malformed/truncated input, destination atomicity, and cursor/record semantics.
- Validation: push run #25148 for commit `22f49fd343e62d1d5e829634486adc98665eac4c` concluded `failure`; no actionable test-step evidence was retrieved. Source-level test execution remains unverified. CI remains non-blocking by project policy.
- Status: LP-03/LP-05/LP-06 remain **In progress**. LP-05 has a new resolver/registry foundation but source-level integration is still open. No protocol-coverage percentage or passing-test claim is made.


## 2026-12-19 — First source-level UDT Put integration slice

- [x] Route source-level `Put #` for a UDT value through the context-registered declaration stream layout when the UDT value's canonical declaration identity matches a registered layout.
- [x] Select Random or Binary stream encoding based on the actual open file mode; reject UDT Put in other modes.
- [x] Preserve the explicit fixed ABI-layout fallback for legacy host-registered UDT values when no stream layout is registered.
- [x] Add Random and Binary source-level Put regressions to the existing `get_put_file_test.go`, checking declaration-order little-endian field serialization and Random record padding. No new test file.
- [ ] Implement source-level Get using the stream layout. Random can decode a complete record; Binary needs a protocol-correct way to determine variable UDT byte length without consuming bytes speculatively or losing cursor atomicity.
- [ ] Add Random/Binary Get round trips and failure atomicity tests; then cover nested UDT and dynamic arrays through source statements.
- [ ] Fix full-shape stream registration validation before allowing same-identity re-registration.
- Validation: GitHub push workflow for head `345e570102d4b36fbbce493e9788cabbde6d5fa4` had not appeared at query time; no test result is claimed. Previous CI failures remain non-blocking.
- Status: LP-05 now has partial source-level Put integration; Get remains unimplemented. LP-03/LP-05/LP-06 remain **In progress**. No 100% coverage claim.


## 2026-12-19 — Random UDT stream Get and registration shape validation

- [x] Add Random-mode source-level Get dispatch for declaration-identity registered stream UDT layouts; decode declaration-order members and rebuild the value with its canonical UDT identity.
- [x] Keep Random record padding outside the member decoder's consumed stream width; reject stream-layout Get in non-Random modes before reading.
- [x] Add source-level Random Put/Get round-trip coverage to the existing `get_put_file_test.go`, checking restored scalar fields and declaration identity.
- [x] Strengthen `RegisterVBAUDTStreamLayout`: derive the expected layout from the registered declaration and compare the complete field shape, including nested/array metadata; reject same-identity incompatible registrations.
- [x] Add a same-name/different-field-type registration regression to the existing `vba_udt_layout_resolver_test.go`.
- [ ] Implement Binary UDT Get with a length-aware, non-destructive decode/read strategy; do not consume a partial stream before validating the complete value.
- [ ] Add truncated-record Get tests proving destination values remain unchanged and verify cursor behavior on malformed UDT members.
- [ ] Extend source-level round trips to nested UDT and dynamic/fixed array members.
- Validation: commits were pushed to `main`; no local Go test execution is available through the GitHub connector, and a push workflow result was not yet visible at the time of this update. No test-pass claim is made.
- Status: LP-05 has Random source-level UDT Put/Get coverage added but remains **In progress** pending actual test execution and broader type coverage. LP-03/LP-06 remain **In progress**; protocol coverage is not yet 100%.


- Follow-up correction: declaration-derived registration validation resolves the owning module through `moduleRuntimeName`; it does not rely on a nonexistent module name field.
- CI observation for prior documentation head `be4fa2b1900baa88246050feac80e631c1a01e88`: workflow #25160 concluded `failure`; job names were reported but no step details were available, so this does not identify an actionable code failure. Per project policy, development continues.


## 2026-12-19 — Random UDT Get truncation atomicity regression

- [x] Add a source-level truncated Random UDT Get regression in the existing `get_put_file_test.go`.
- [x] Verify a short record returns an error, leaves all destination UDT fields unchanged, and marks the last Get incomplete.
- [x] Keep the regression in the existing file-I/O test module; no additional test file.
- [ ] Continue with Binary UDT Get. A safe implementation must determine the complete encoded length before committing a value and should preserve the file pointer/destination on malformed or truncated payloads; current low-level Binary Get intentionally exposes partial byte reads, so source-level UDT decoding must stage bytes and rollback or use a length-aware read abstraction.
- [ ] Verify source-level test execution in CI and investigate failures when actionable step output is available.
- Status: Random Get's destination atomicity has a focused regression added but remains unverified until CI/test execution. LP-05 and LP-06 remain **In progress**; no 100% protocol coverage claim.


## 2026-12-19 — Transactional Binary UDT Get

- [x] Add Binary stream peek support that snapshots remaining bytes and restores the original stream cursor before decoding.
- [x] Enable source-level Binary UDT Get using the stream decoder's consumed-byte count; commit the Binary cursor only after successful decode.
- [x] Add source-level Binary UDT Put/Get round-trip coverage in the existing `get_put_file_test.go`.
- [x] Add truncated Binary UDT Get coverage asserting destination and file cursor remain unchanged.
- [ ] Extend Binary coverage to Variant members, fixed/dynamic arrays, nested UDTs, malformed descriptors, and nonzero current positions.
- [ ] Run and inspect Go and Windows CI results; do not block subsequent protocol work on CI failures.
- Status: Binary UDT Get now has an initial transactional implementation and focused regression tests. It is not yet fully protocol-audited; LP-05/LP-06 remain **In progress** and 100% coverage is not claimed.


### Binary UDT Get follow-up — position evaluation

- [x] Retain the staged zero-based Binary offset and use it for the eventual cursor commit.
- [x] Evaluate an explicit Get position expression exactly once; avoid repeating potentially side-effecting VBA expressions during commit.
- [ ] Extend transactional coverage to complex field shapes and run focused tests when an actionable runner is available.


### Binary UDT staging primitive hardening

- [x] Add focused primitive tests for cursor-preserving peek at current and explicit positions.
- [x] Verify commit advances only by the decoder-consumed byte count.
- [x] Reject negative staged offsets/counts and integer-overflowing commits.
- [ ] Bound memory usage for very large Binary streams without imposing an undocumented protocol payload limit; investigate incremental field-by-field decoding as the long-term approach.


### Binary UDT complex-member integration coverage

- [x] Add source-level Binary Put/Get round-trip for a Variant member, a dynamic Long array with non-zero lower bound, and a trailing scalar member.
- [x] Verify decoded Variant value, dynamic-array bounds/elements, and following scalar field.
- [ ] Add end-to-end fixed-array and nested-UDT Binary Get cases; retain malformed/truncation transactional assertions.
- [ ] Replace whole-remainder staging with bounded/incremental decoding without inventing a protocol size ceiling.
- Status: Binary UDT coverage now includes scalar and complex variable-width members at the source execution layer; fixed arrays and nested UDT integration remain open.


### Binary UDT fixed-array and nested-member integration coverage

- [x] Add source-level Binary Put/Get round-trip for a fixed Integer array with lower bound -1.
- [x] Add source-level Binary Put/Get round-trip for a nested UDT containing Long and Byte members.
- [x] Include a following scalar field to detect incorrect member-width accounting after the array and nested UDT.
- [ ] Verify all newly added tests on a local Go runner or obtain actionable CI logs; workflow failure remains non-blocking.
- [ ] Continue auditing MS-VBAL field grammar, including array descriptor variants and error/EOF state semantics.
- Status: Binary UDT source-level integration now covers scalar, Variant, dynamic array, fixed array, and nested UDT member shapes. This is not yet proof of complete protocol conformance; LP-05/LP-06 remain **In progress**.


### Binary UDT malformed dynamic-array descriptor rollback

- [x] Add source-level Binary Get rejection cases for zero rank, rank above the supported descriptor dimension count, zero dimension size, upper-bound overflow, and truncated dimension descriptors.
- [x] Assert malformed descriptors leave the destination's existing array shape and trailing scalar unchanged.
- [x] Assert failed staged Get preserves the Binary cursor and source bytes.
- [ ] Confirm test compilation/execution with an actionable runner; remote CI has historically failed without exposing useful step logs.
- Status: malformed descriptor rollback coverage added to the existing file-I/O integration test file; protocol conformance for all descriptor forms remains under audit.


## 2026-12-19 — Binary UDT explicit nonzero byte-position regression

- [x] Extend `TestBinaryGetPutUDTStreamLayoutFromSource` in the existing `internal/interpreter/get_put_file_test.go` to round-trip a simple declaration-identity UDT at Binary byte position 3.
- [x] Assert the prefix bytes and trailing sentinel remain intact around the encoded five-byte UDT; this detects incorrect zero-based/one-based position conversion and over-wide writes.
- [x] Preserve the test-file consolidation rule; no new file was added.
- [ ] Run the focused test and full suite on an available Go runner; current CI infrastructure failures remain non-blocking and are not passing test evidence.
- [ ] Add nonzero-offset coverage for variable-width members and malformed/truncated UDT payloads, including success/failure cursor commit behavior.
- Normative basis: MS-VBAL §§5.4.5.11–5.4.5.12 (Binary Put/Get byte-position semantics): https://learn.microsoft.com/th-th/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca
- Test commit: `15cadb2a668993d8fecd2ed1bfaa018e8e0e7475`.
- Status: LP-05/LP-06 remain **In progress**; no 100% protocol-coverage or test-pass claim.


## 2026-12-19 — Variable-width Binary UDT nonzero-position integration

- [x] Extend the existing `TestBinaryGetPutUDTVariantAndDynamicArrayMembersFromSource` in `internal/interpreter/get_put_file_test.go` to Put/Get a UDT containing a Variant, a dynamic Long array with a nonzero lower bound, and a trailing Byte at Binary byte position 3.
- [x] Seed a two-byte prefix and a sentinel after the payload region; assert the prefix and sentinel remain unchanged after the variable-width write.
- [x] Retain field, array-bound, element, and trailing-member round-trip assertions. No new test file created.
- [ ] Execute focused tests and full Go suite on an available runner. No pass is claimed without test output.
- [ ] Extend this matrix to nonzero-offset malformed/truncated Get and verify cursor remains at the requested starting byte on failure; include nonzero-offset nested/fixed-array cases.
- Test commit: `7fa85db90f1524096af8f66843c55b0cd97bd6db`.
- Status: LP-05/LP-06 remain **In progress**. This is targeted nonzero-offset coverage for a variable-width member layout, not a complete protocol-conformance claim.


### Binary UDT nonzero-offset truncation rollback

- [x] Extend the existing `TestBinaryGetUDTStreamTruncationPreservesDestinationAndCursor` in `internal/interpreter/get_put_file_test.go` with a two-byte prefix and a truncated UDT payload addressed explicitly at Binary byte position 3.
- [x] Assert the failed Get leaves all destination fields unchanged, preserves the original file cursor, does not mark a low-level partial Get, and does not modify source bytes.
- [x] Keep the case in the existing file-I/O integration test file.
- [ ] Execute the focused regression and full suite on a functioning runner; no pass is claimed without output.
- [ ] Add equivalent failure-rollback cases for malformed Variant descriptors and dynamic-array descriptors at nonzero offsets; confirm cursor semantics against MS-VBAL before expanding assertions.
- Test commit: `6c75a9123b6b384dd732dae9abcdcdc29ae08f49`.
- Status: nonzero-offset truncation is now represented for a fixed-width UDT payload; malformed variable-width payloads remain open. LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Malformed Binary UDT dynamic-array descriptors at nonzero offsets

- [x] Extend `TestBinaryGetUDTDynamicArrayMalformedDescriptorsPreserveDestinationAndCursor` in the existing `internal/interpreter/get_put_file_test.go` to place malformed descriptor payloads after a two-byte prefix and address them using Binary byte position 3.
- [x] Cover zero rank, excessive rank, zero dimension size, Long upper-bound overflow, and truncated dimension descriptors at the nonzero offset.
- [x] Assert destination fields and array bounds remain unchanged, cursor remains at its pre-Get position, and prefix/payload/trailing sentinel source bytes are preserved.
- [ ] Add equivalent nonzero-offset malformed Variant-element descriptor coverage for UDT dynamic Variant arrays; distinguish malformed descriptor from truncated payload and confirm Binary cursor behavior.
- [ ] Execute focused tests and full Go suite on a functioning runner; no test pass is claimed without logs.
- Test commit: `002e327ac2bad6a519fe3115a11b56c0d535657c`.
- Status: nonzero-offset malformed dynamic-array descriptor coverage added; malformed Variant element descriptors at nonzero offsets remain open. LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Malformed Binary UDT Variant elements at nonzero offsets

- [x] Extend `TestBinaryAndRandomGetUDTStreamDynamicVariantArrayLateMalformedElementPreservesDestination` in the existing `internal/interpreter/get_put_file_test.go`: Binary mode now reads the UDT from byte position 3 after a two-byte prefix; Random mode retains record-position coverage.
- [x] Cover an unknown later Variant descriptor and a truncated later Long Variant payload after an earlier valid array element.
- [x] Assert all UDT fields, existing Variant-array bounds/elements, file bytes, and Binary cursor rollback remain unchanged on failure; retain Random full-record cursor/incomplete-read assertions.
- [ ] Obtain focused and full-suite execution evidence on a functioning Go runner. CI failure without actionable logs is non-blocking and is not a passing test result.
- [ ] Continue auditing Binary Get semantics for valid and invalid variable-width payloads against MS-VBAL, then extend the same offset matrix to fixed arrays/nested UDTs.
- Test commit: `6edabe87d1c8d74bc078cabe5dc2ce5f5b5f64b6`.
- Status: malformed dynamic-array descriptors and malformed Variant elements now have nonzero-offset UDT coverage; LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Fixed-array and nested-UDT Binary nonzero-position integration

- [x] Extend the existing `TestBinaryGetPutUDTFixedArrayAndNestedUDTMembersFromSource` in `internal/interpreter/get_put_file_test.go` to Put/Get the UDT at Binary byte position 3.
- [x] Seed prefix bytes and a trailing sentinel, then verify they survive the fixed-array + nested UDT + trailing scalar round trip.
- [x] Retain assertions for fixed-array lower/upper bounds, each element, nested fields, and the trailing member. No new test file created.
- [ ] Add malformed/truncated nested-member failure cases at nonzero offsets and verify the transactional destination/cursor contract.
- [ ] Execute focused and full Go tests on a functioning runner; no pass is claimed without actual test output.
- Test commit: `1131b1b00763fbee85e4a22cc8145d8dc379c0d3`.
- Status: nonzero-offset success integration now also covers fixed arrays and nested UDT members; LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Nested UDT decode failure at nonzero Binary position

- [x] Extend the existing `TestBinaryGetNestedUDTDecodeFailurePreservesDestination` in `internal/interpreter/get_put_file_test.go` to read the malformed nested UDT at byte position 3 after a two-byte prefix.
- [x] Preserve the malformed nested fixed-String byte and otherwise-valid following fields; assert nested and parent destination fields remain unchanged.
- [x] Assert the current stream position reflects the eight-byte payload consumed from the explicit starting position (position 10), and the entire source including prefix and trailing sentinel remains unchanged.
- [ ] Add the corresponding truncated nested-member payload case at a nonzero offset; verify exact EOF/cursor semantics and destination atomicity against the implementation and MS-VBAL.
- [ ] Execute focused and full Go tests on a functioning runner; no pass is claimed without actual test output.
- Test commits: `b48aa0ac88f8005962885545d43faa4a5b14606c`, `150adba292a0f48a278973d8ce9b5d1f03171bc1`.
- Status: malformed nested fixed-String decode is now covered at a nonzero Binary position; truncated nested payload coverage remains open. LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Truncated nested UDT payload at nonzero Binary position

- [x] Add `TestBinaryGetNestedUDTTruncatedPayloadPreservesDestinationAtNonzeroOffset` to the existing `internal/interpreter/get_put_file_test.go` test file.
- [x] Cover EOF inside the nested child and EOF inside the parent tail, both addressed from Binary byte position 3 after a two-byte prefix.
- [x] Assert parent and nested destination fields remain unchanged, cursor stops after the physically available payload bytes, and source prefix/payload/sentinel bytes remain unchanged.
- [ ] Run the focused test and broader Go suite on a functioning runner; no pass is claimed until actual output is available.
- [ ] Compare the observed EOF cursor contract with MS-VBAL and existing Binary Get implementation; separately test recovery/next Get after EOF if the specification requires it.
- Test commit: `a21247f583f22f6e651acf9d26369ce963883a87`.
- Status: malformed nested-value and physically truncated nested-payload failure paths now have nonzero-offset coverage; LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Binary Get EOF state and recovery after nested UDT failure

- [x] Extend the nonzero-offset nested UDT truncation test to assert EOF becomes True after an incomplete Binary Get.
- [x] Perform a subsequent complete one-byte Binary Get at an explicit position and assert the cursor and EOF state recover (EOF=False).
- [x] Extend the complete-payload/invalid-fixed-String test to assert the distinction between decode failure and physical EOF: the full payload is consumed (Loc=10) but EOF=False.
- [x] Keep all cases in internal/interpreter/get_put_file_test.go; no additional test file created.
- [ ] Run focused and full tests on a functioning runner; no pass is claimed until output is available.
- [ ] Continue the normative audit of MS-VBAL §5.4.5.12, including whether all malformed/truncated read paths update EOF and Loc consistently.
- Test commits: da15cc31a675d79797e524b29b43273b25ccdfa1, cd8b1e9c9af0d30f3c8db699c9bb823d578111ef.
- Status: incomplete Binary read, successful subsequent read, and complete-but-undecodable payload now have explicit EOF/Loc assertions; LP-05/LP-06 remain **In progress**.

- Test-fixture correction: the truncated Binary source now ends exactly at the partial payload boundary (no trailing sentinel byte can be consumed as part of the requested fixed-size read). The expected cursor therefore measures prefix plus physically available payload only. Correction commit: bd57673fc8777e7c2d4674d70d999fa1b7a0d835.


## 2026-12-19 — Zero-byte Binary Get and EOF state

- [x] Extend the existing nested UDT truncation test: after an incomplete Get establishes EOF=True, a zero-byte Get succeeds, returns an empty payload, clears EOF, and leaves the underlying cursor unchanged.
- [x] Keep the case in internal/interpreter/get_put_file_test.go alongside related Binary Get EOF/recovery tests.
- [ ] Verify zero-byte Get semantics against the exact MS-VBAL Binary Get rule and run focused/full tests on a functioning runner.
- Test commit: 1aaf3914840fd2ee62071afb9c1886135f469a2d.
- Status: explicit coverage now includes incomplete read, zero-byte Get, successful subsequent Get, and complete-but-undecodable payload; LP-06 remains **In progress** pending normative and runtime verification.

- Normative clarification: MS-VBAL §5.4.5.12 specifies the Binary Get byte-position and value/descriptor read sizes, but does not define a standalone zero-byte Get operation (the grammar requires a variable). Therefore the zero-byte primitive test is an internal API regression only and is **not counted** as protocol coverage until a reachable language-level case and normative basis are established. Reference: https://learn.microsoft.com/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca.


## 2026-12-19 — Binary Variant descriptor and payload boundaries

- [x] Add source-level `Get #..., , value` coverage for a one-byte truncated Variant descriptor, an unknown but complete two-byte descriptor, and a recognized Long descriptor with a truncated payload.
- [x] Assert failed reads preserve the Variant destination, distinguish physical EOF (`EOF=True` for truncated descriptor/payload) from semantic descriptor rejection (`EOF=False`), and leave source bytes unchanged.
- [x] Keep the regression in the existing `internal/interpreter/get_put_file_test.go` file alongside Binary Get cases.
- [ ] Execute focused and full tests on a functioning runner; no passing result is claimed without runtime output.
- [ ] Compare all Variant type-descriptor values and payload widths against the complete MS-VBAL Variant Data File Type Descriptors / Binary File Data Formats tables; unsupported/reserved descriptor policy remains to be reconciled with the spec and supported VBA host behavior.
- Test commit: `7a83eea2bb23e3389e234655c1a88e8f3968881b`.
- Normative source: [MS-VBAL File Statements](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/2fd9c1be-0d9a-4b29-b5ac-c9d51ce483cf) and [Put Statement tables](https://learn.microsoft.com/th-th/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca). Binary Get-specific rules remain under §5.4.5.12.
- Status: LP-06 now has language-level Variant descriptor boundary coverage; full descriptor-table coverage and runtime verification remain **In progress**.


## 2026-12-19 — Rejected Random Put request state preservation

- [x] Extend the existing `internal/interpreter/binary_file_io_test.go` module test file with rejected Random Put cases for record zero, a record number beyond VBA Long, and a payload larger than the configured record length.
- [x] Start from a real incomplete Random Get after one completed record; verify each rejected Put preserves the prior `EOF` state, `Loc`, stream cursor, and all file bytes.
- [x] Keep all cases in the existing Random file-I/O test file; no new test file created.
- [ ] Execute the focused test and full Go suite on a functioning runner; no passing result is claimed until executable output is available.
- [ ] Continue LP-05 audit of Random Get/Put error precedence and last-operation state transitions against MS-VBAL and reference VBA behavior.
- Test commit: `8d32bd718657270af82e252d4e979e6f581e5ac3`.
- Status: rejected-request state preservation now covers invalid record bounds and oversize payload in addition to the existing oversized-Put regression; LP-05/LP-06 remain **In progress** pending normative/runtime validation.


## 2026-12-19 — Random Get EOF state transition coverage

- [x] Add a regression test in the existing `internal/interpreter/binary_file_io_test.go` for a partial Random Get followed by invalid Get record numbers (zero, negative, and above VBA Long).
- [x] Assert rejected Get requests preserve the prior incomplete-Get EOF state and stream cursor.
- [x] Assert a subsequent complete Random Get clears the incomplete-Get state, reports EOF=False, and publishes the completed record through Loc.
- [x] Keep related file-I/O cases consolidated; no new test file.
- [ ] Execute focused and full test suites when a functioning runner is available; no pass is claimed yet.
- Test commit: `d05a6a97a0c072c7f8b02849155491e812423708`.
- Status: additional LP-05/LP-06 regression coverage committed; normative validation and runtime execution remain open.


## 2026-12-19 — MS-VBAL Variant descriptor table audit

- [x] Compare the complete declared-Variant descriptor set against MS-VBAL §5.4.5.11: Empty 00, Null 01, Integer 02, Long 03, Single 04, Double 05, Currency 06, Date 07, String 08, Error 10, Boolean 11, Decimal 14, and LongLong 20 (second byte zero for every descriptor).
- [x] Confirm the existing descriptor table test enumerates all 13 normative entries and round-trips each in both Binary and Random modes.
- [x] Confirm the existing descriptor-domain tests exhaust all 65,536 possible 16-bit values and reject every value outside the normative set through the decoder path.
- [x] Confirm unsupported Object, UDT, and unknown value kinds are rejected, rather than assigning them invented wire descriptors.
- [x] Reuse the existing `internal/interpreter/vba_variant_file_codec_test.go`; no redundant test or test file added.
- [ ] Execute the focused Variant codec tests and full `go test ./...` on a functioning runner; runtime verification remains pending.
- Status: normative descriptor-domain audit **complete at source/test level**; runtime verification remains pending. This closes the descriptor-table item only; broader LP-05/LP-06 protocol coverage remains **In progress**.
- Normative source: [MS-VBAL §5.4.5.11 Put Statement and Variant Data File Type Descriptors](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca).


## 2026-12-19 — Fixed-array and nested-UDT Binary Get truncation at nonzero offset

- [x] Add `TestBinaryGetUDTFixedArrayAndNestedUDTTruncationPreservesDestinationAtNonzeroOffset` to the existing `internal/interpreter/get_put_file_test.go` module test file.
- [x] Exercise a Binary Get beginning at byte position 3 with a fixed Integer array, nested UDT, and trailing Long; truncate the final payload byte.
- [x] Assert the destination array bounds/elements, nested fields, and trailing field remain unchanged after the failed Get.
- [x] Assert EOF is set, the cursor reflects the physically consumed bytes through EOF, and the two-byte prefix remains unchanged.
- [ ] Execute the focused regression and full `go test ./...` on a functioning runner; the test is committed but not yet executed, so no pass is claimed.
- Test commit: `fb0e547f9cad286f1418c03e9ac30883351b1835`.
- Status: adds the missing truncated fixed-array + nested-UDT case at a nonzero Binary position. LP-05/LP-06 remain **In progress**; normative cursor/EOF behavior and runtime execution still require validation.


## 2026-12-19 — Optional Lock/Unlock range bounds

- [x] Audited MS-VBAL §5.4.5.4 and §5.4.5.5: a missing start record has the effective value 1; a missing end record makes the range a single position; no range means the whole file.
- [x] Fixed the shared Lock/Unlock range normalization so `Lock #n, To end` maps to `1 To end` and `Lock #n, start` maps to `start To start` (same for Unlock).
- [x] Added source-level Binary and Random regressions for end-only and single-position Lock/Unlock in the existing `internal/interpreter/builtin_file_io_test.go`.
- [ ] Run focused tests and `go test ./...` on an actionable runner; no execution pass is claimed yet.
- Implementation commit: `5b10073d2c506778d686f0b865a77f4951b3df0a`; regression commit: `722363a77743da25652acdde9aa19605e610a40f`.
- Normative source: [MS-VBAL Lock Statement §5.4.5.4](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/5ff8a0e5-4e44-45a3-92a6-3c77cea3e3c5); corresponding Unlock semantics are in §5.4.5.5.
- Status: closes this optional-range normalization gap only; LP-05/LP-06 remain **In progress**.


## 2026-12-20 — With lexical scope through nested control flow

- [x] Extend the existing `internal/semantic/project_test.go` module test file with a regression covering With-relative references inside nested If conditions, assignment targets/values, For bounds, and loop bodies.
- [x] Assert the With receiver is resolved for each in-scope leading-dot reference and is not inherited by a leading-dot expression after End With.
- [x] Assert the source AST remains unchanged; no additional test file created.
- [ ] Audit other semantic consumers that traverse expressions independently of `ResolveStatements`; this test validates lexical collection only and does not claim full With semantics.
- [ ] Execute the focused semantic test and `go test ./...` on an available runner. The latest push workflow run #26055 is queued with both Go and Windows native Automation jobs still queued; no test execution or pass is claimed.
- Test commit: `65b21577ec8387b16b9f1998c8a9a276bc7d82e3`.
- Status: nested-control-flow With lexical regression added; semantic audit and runtime verification remain open.


## 2026-12-20 — Block statement traversal in lexical resolution

- [x] Audit the semantic statement walkers adjacent to With handling. `DiagnoseGetFileTargets` already carries a With receiver stack through its supported statement containers; `ResolveStatements` handled If/loop/Select bodies but omitted `ast.BlockStatement`.
- [x] Fix `ResolveStatements` to visit nested `BlockStatement.Statements`, preserving the active With receiver stack and restoring scope naturally on block return.
- [x] Add a regression to the existing `internal/semantic/project_test.go` covering nested blocks, leading-dot members, ordinary identifiers, post-With scope restoration, and AST immutability.
- [ ] Continue the broader audit of semantic passes and runtime expression walkers; this increment closes only the lexical resolver's BlockStatement omission.
- [ ] Execute focused semantic tests and full Go suite. Workflow runs #26056 and #26057 were still queued at last inspection; new commits must be checked for runner execution before any pass is claimed.
- Commits: `0a8b855c8e9f58030641be90c22745a69b8a4203` (implementation), `785b600a6a387cbbd469dc5606e714f8c7c58dc5` (regression).
- Status: BlockStatement lexical traversal implemented and regression committed; execution evidence pending.


## 2026-12-20 — Complete lexical reference collection for file/control statements

- [x] Audited `ast.Statement` variants in `internal/ast/statements.go` against `ResolveStatements`; identified unvisited operands in Randomize, Open/Close, Rename, Print/Width, LineInput, Write/Input, Put, Seek, Lock/Unlock, Error, OnBranch, LSet/RSet, RaiseEvent name, ReDim target, and Erase targets.
- [x] Extend the existing `internal/semantic/resolution.go` walker to collect each expression operand and lexical name without introducing a new test file.
- [x] Add one consolidated regression to `internal/semantic/statement_resolution_test.go` covering all newly handled statement families and asserting each expected lexical reference appears exactly once.
- [ ] Execute the focused semantic test and full `go test ./...`; CI evidence is pending and no test pass is claimed.
- [ ] Continue AST-variant audit for declaration initializers and ensure every newly introduced statement type remains covered as the AST evolves.
- Commits: `1605cbc241a1c32038d31c6500adf0d1d09e3fcb` (implementation), `d96954578172315dbb28b3ff206499beb7ab834b` (tests).
- Status: file/control statement operands now included in lexical collection at source/test level; runtime verification remains open.


## 2026-12-20 — Local declaration and option expression traversal

- [x] Extend lexical statement resolution to visit OptionStatement.Value and expressions embedded in procedure-local VariableDeclaration array bounds and ConstantDeclaration initializers.
- [x] Add regression coverage to the existing `internal/semantic/statement_resolution_test.go`; no new test file.
- [ ] Audit module-level declarations, procedure parameter defaults/dimensions, enum member values, and type fixed-length expressions through their actual semantic entry points; this change is intentionally limited to statement-local declarations.
- [ ] Execute focused semantic tests and full Go suite; CI runner execution is still pending.
- Commits: `08b08e4e920539ec7594f9b13be78c9b69ba1d24` (implementation), `fa5822a4a7e4c9579c60d5eb6c7067b7026298f7` (regression).
- Status: local declaration expression traversal implemented and regression committed; runtime verification remains open.


## 2026-12-20 — Fixed-length local declaration expression coverage

- [x] Include fixed-length String size expressions from local variable and constant type references in lexical resolution, in addition to array bounds and constant initializers.
- [x] Extend the existing local-declaration regression in `internal/semantic/statement_resolution_test.go` to assert both fixed-length expressions are collected exactly once.
- [ ] Continue auditing expression-bearing declaration nodes at module/procedure scope (parameter defaults, parameter array bounds, enum values, UDT field bounds, and external signatures) through their semantic entry points rather than treating them as procedure statements.
- [ ] Focused and full Go test execution remain pending runner availability.
- Commits: `0eab8208bdc784219658a9968479cc50fcdd2b1d` (implementation), `c07dafa796d5fc60f6e1844128e65a4c6f6a90d8` (regression).
- Status: local fixed-length declaration expressions now participate in lexical collection; broader declaration-scope coverage remains open.


## 2026-12-20 — Fixed-length expressions across declaration scopes

- [x] Audited the integrated declaration resolver: module variables/constants, procedure return types, parameters, events, external declarations, Enum values, and UDT field bounds already flow through `resolveDeclarationExpressions`; fixed-length String expressions were the missing operand.
- [x] Resolve `TypeReference.FixedLength` through declaration-level expression resolution, including module declarations, procedure/event/external parameters, return types, and local declarations.
- [x] Keep fixed-length operands out of the statement-only resolver to avoid duplicate Option Explicit diagnostics; declaration expressions have a dedicated traversal/diagnostic path.
- [x] Add a project-level regression covering module variable, procedure parameter, and local variable fixed-length expressions under Option Explicit; assert exactly one SEM007 per missing name.
- [ ] Execute focused semantic tests and full Go suite; CI runner evidence remains pending.
- Commits: `05314a4f9fd68e8e3b216b279412122e20c0ceb9` (centralize local declaration traversal), `251ef9be52daafff9bec0435f3b544ba5984e18a` (fixed-length declaration resolution), `42d5c8b26ea5e7a20291b0b8c101cbb95341a9f9` (resolver test alignment), `4386e823b28b266ab6c7a326dbb23b3b5f51d4da` (project regression).
- Status: fixed-length expression references now use the dedicated declaration traversal; test execution is unverified until CI runners start.


## 2026-12-20 — Get statement lexical operand coverage

- [x] Re-audit AST file statement variants against `ResolveStatements`; `GetFileStatement` was the remaining file-I/O statement omitted from lexical reference collection (Put was already covered).
- [x] Collect Get file number, optional record number, and target expression through the common expression resolver.
- [x] Add a focused regression to existing `internal/semantic/statement_resolution_test.go`; keep file-I/O tests consolidated.
- [ ] Run focused semantic tests and full Go suite; GitHub Actions runner availability remains the verification gate.
- Commits: `0722c299709292e8e76c17998ea2aceaca8ab1a1` (implementation), `d61aedf743acaecc9fcb25249600de6545c08307` (test).
- Status: Get statement operand traversal implemented and regression added; execution evidence pending.


### Follow-up audit correction — Get traversal consolidation

- [x] Rechecked the complete `ResolveStatements` type switch after adding Get support; removed a duplicate `GetFileStatement` case that would prevent compilation.
- [x] Folded Get operand assertions into the existing consolidated file-I/O reference collection test, avoiding a separate test function for the same module scenario.
- Commits: `af7f4fd77add46ee674bbf5d56a03c373a27208f`, `2757569cc5897c042cdec47458412d6d33108aba`.
- Status: source-level correction and test consolidation committed; CI execution still required.


## 2026-12-20 — Deduplicate local declaration Option Explicit diagnostics

- [x] Audited the two local-declaration paths and found array-bound/Const-value operands were diagnosed through both `ResolveStatements` and `diagnoseLocalDeclarationExpressions`, while fixed-length String expressions used only the latter.
- [x] Removed local declarations from the statement-only lexical collector; declaration operands now use the dedicated declaration-expression diagnostic traversal.
- [x] Updated `ResolveAndDiagnoseOptionExplicit` to include nested local declaration expressions through that same dedicated path, preserving its public Option Explicit behavior.
- [x] Added a consolidated regression in `internal/semantic/statement_resolution_test.go` for array bounds, fixed-length String size, and Const initializer; each must produce exactly one SEM007.
- [x] Extended the project-level regression in `internal/semantic/project_test.go` to cover local array bounds and Const initializers alongside fixed-length expressions.
- [ ] Execute focused tests and full Go suite; GitHub Actions runner execution remains pending.
- Commits: `d87dadc15fa6127d3f9897dacc629e924e72deae` (implementation), `51cfd870a038c940256d1a86e7d633b1946f9127` (focused regression), `4c79a3f7dac6af7b21d104f1bc5d31421b57716e` (project regression).
- Status: duplicate diagnostic path removed at source level; CI verification pending.


- Follow-up implementation correction: the public `ResolveAndDiagnoseOptionExplicit` wrapper lives in `internal/semantic/option_explicit.go`; it now invokes the dedicated local declaration diagnostic traversal after statement diagnostics. This preserves local declaration checking after removing those operands from the statement-only resolver.
- Additional commit: `ae9d78b80d966a3485ebb3796b46ff0a4c22c8bb`.


## 2026-12-20 — Project-reference diagnostics in local declaration expressions

- [x] Audited the interaction between local declaration Option Explicit checks and referenced-project ambiguity handling.
- [x] Route local declaration SEM007 checks through `DiagnoseUndeclaredIdentifiersWithReferences`, so ambiguous imported names are not incorrectly downgraded to undeclared-name errors.
- [x] Extend project-reference statement diagnostics to inspect expression operands inside local declarations, allowing ambiguous unqualified names to produce SEM013 consistently.
- [x] Add a project-level regression in the existing `internal/semantic/project_test.go`: an ambiguous imported identifier in a local Const initializer produces exactly one SEM013 at the identifier span and no SEM007.
- [ ] Execute focused semantic tests and full Go suite; CI execution evidence remains pending.
- Commits: `6bd261a2fd22ccd49e329e32bc3fe852b9b65907` (reference-aware local declaration diagnostics), `dbb2ccf16d9bd11633495b0ec1147133d792c1e5` (project-reference expression traversal), `3179af0ac79b7dcd626b1334baa2d2e40cd791ae` (regression).
- Status: reference-aware local declaration diagnostics and regression committed; CI verification pending.


## 2026-12-20 — Project-reference ambiguity in module declaration expressions

- [x] Extend ambiguity diagnostics beyond statement trees to module-level declaration operands resolved by the declaration-expression collector.
- [x] Add a focused binding-based diagnostic pass for ambiguous unqualified identifiers in constants, enum values, parameter defaults, array bounds, and other declaration expressions.
- [x] Invoke the pass before module-body bindings are merged, avoiding duplicate diagnostics for statement expressions already handled by statement traversal.
- [x] Add a regression in the existing `internal/semantic/project_test.go`: an ambiguous imported name in a module-level Const initializer produces exactly one SEM013 at the identifier span.
- [ ] Execute focused semantic tests and full Go suite; CI execution evidence remains pending.
- Commits: `5f5bbc60ddbe3556b670e42ad3601a9ae3e3bb29` (diagnostic helper), `249d308254ce60da688f3ca897ff555b0185e551` (analysis integration), `9ed45542bc58c1ce6f31d938de3aa9a1d31eba70` (regression).
- Status: module declaration expression ambiguity now follows the same SEM013 policy as statement and local declaration expressions; CI verification pending.
