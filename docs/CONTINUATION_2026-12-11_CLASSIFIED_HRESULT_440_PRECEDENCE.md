# GoVBA continuation — classified HRESULT 440 precedence

## Change

Updated `internal/runtime/errors.go` so joined-error primary selection distinguishes an explicitly recognized HRESULT that maps to VBA error 440 from the generic 440 fallback used for unclassified adapter diagnostics.

Previously, the primary-branch gate treated every classification result of 440 as unclassified. That conflated two different cases:

- an arbitrary adapter error for which GoVBA has no classification;
- a recognized `DISP_E_EXCEPTION` HRESULT (`0x80020009`) whose documented VBA mapping is Automation error 440.

The gate now uses `hasExplicitErrorClassification`. It accepts typed RuntimeError/HostError values, recognized HRESULT mappings (including 440), and other non-fallback classifications. Unknown adapter diagnostics still yield to a later typed cleanup error, preserving the established behavior.

## Regression

Added `TestMapErrorRecognizedAutomationHRESULT440RemainsPrimaryOverCleanupHostError`.

The test composes a wrapped primary `HRESULTError` for `DISP_E_EXCEPTION` with a later cleanup HostError 91. It asserts:

- the operation remains VBA error 440 with the canonical description;
- operation and cleanup causes both remain discoverable with `errors.Is`;
- the cleanup HostError remains discoverable with `errors.As`.

The existing unclassified-primary regression continues to specify that a generic adapter diagnostic must not displace a typed cleanup RuntimeError.

## Validation status

The source and regression test were committed through the GitHub contents API. They were not executed locally in this editing pass. Do not report them as passing until a functioning runner executes:

1. `go test ./internal/runtime -run 'TestMapError(RecognizedAutomationHRESULT440|UnclassifiedPrimaryDiagnostic)'`
2. `go test ./...`
3. `go test -race ./...`
4. `go vet ./...`
5. Windows native Automation tests.

## Next

Continue the operation/cleanup precedence audit across transaction rollback, object release, and evaluation Close boundaries. Keep recognized operation classifications authoritative while preserving all secondary cleanup diagnostics. Do not let a generic 440 fallback mask typed errors in later branches.
