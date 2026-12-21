# Windows Automation unsafe.Pointer diagnostic inventory

## Evidence

- Source run: [Actions run #26538](https://github.com/jilieryuyi/go-vba/actions/runs/50701340048), Windows native Automation job.
- Commit under test: `bf4c0238c3e673b5947cb2bbef21336c3207bb32`.
- Extracted diagnostics: 417 `possible misuse of unsafe.Pointer` reports.
- Production files: 155 reports across 11 files.
- Test files: 262 reports across 17 files.
- This is a diagnostic inventory, not a claim that every conversion is unsafe. Each site needs semantic classification before changing representation.

## Production diagnostic distribution

| File | Reports | Subsystem |
|---|---:|---|
| automation_bstr_windows.go | 1 | BSTR |
| automation_byref_windows.go | 26 | BYREF storage and value references |
| automation_connection_point_windows.go | 6 | Connection points |
| automation_dispatch_reference_windows.go | 1 | Dispatch reference |
| automation_dispatch_windows.go | 1 | Dispatch |
| automation_event_sink_windows.go | 56 | Event sink and callbacks |
| automation_interface_reference_windows.go | 6 | Interface reference |
| automation_invoke_windows.go | 3 | Invoke argument/result ABI |
| automation_marshaled_interface_windows.go | 2 | COM marshaling stream |
| automation_typelib_native_windows.go | 52 | Type library native structures |
| automation_unknown_reference_windows.go | 1 | IUnknown reference |

## Test diagnostic distribution

| File | Reports | Subsystem |
|---|---:|---|
| automation_byref_windows_test.go | 42 | BYREF |
| automation_connection_point_windows_test.go | 15 | Connection points |
| automation_dispatch_fixture_windows_test.go | 27 | Dispatch fixtures |
| automation_dispatch_windows_direction_order_test.go | 1 | Dispatch ordering |
| automation_dispatch_windows_test.go | 22 | Dispatch |
| automation_event_sink_windows_test.go | 19 | Event sink |
| automation_event_sources_windows_test.go | 6 | Event sources |
| automation_invoke_safearray_bounds_windows_test.go | 20 | Invoke/SAFEARRAY bounds |
| automation_invoke_windows_test.go | 38 | Invoke |
| automation_marshaled_interface_windows_test.go | 6 | Marshaling |
| automation_native_reference_release_retry_windows_test.go | 1 | Reference release |
| automation_safearray_copy_lifetime_windows_test.go | 4 | SAFEARRAY copy lifetime |
| automation_safearray_decode_lease_windows_test.go | 5 | SAFEARRAY decode lease |
| automation_safearray_nested_lifetime_windows_test.go | 4 | SAFEARRAY nested lifetime |
| automation_safearray_partial_decode_cleanup_windows_test.go | 9 | SAFEARRAY partial cleanup |
| automation_safearray_reentrant_close_windows_test.go | 4 | SAFEARRAY reentrant close |
| automation_safearray_windows_test.go | 39 | SAFEARRAY |

## Classification and remediation rules

For every production site, record one of: Go-owned allocation (keep a typed pointer alive), COM-owned allocation (retain ownership and use the API-defined pointer type), borrowed ABI pointer (limit lifetime to the synchronous call and keep the owner alive), or integer/opaque handle (do not convert it to a Go pointer). For test sites, distinguish real Go backing memory from deliberately fabricated sentinel addresses; never dereference a sentinel, and prefer addressable Go storage when a test does not specifically need an opaque token.

Do not silence the `unsafeptr` analyzer, blanket-suppress files, or alter COM ABI layout to satisfy Vet. Changes must preserve ownership transfer, reference counting, callback reentrancy, retry cleanup, and native layout.

## Progress

- Diagnostic extraction and per-file subsystem inventory: complete.
- Per-site ownership classification: pending.
- Remediation: pending.
- CI validation: pending; run #26545 was queued at the last check and is not a pass.
