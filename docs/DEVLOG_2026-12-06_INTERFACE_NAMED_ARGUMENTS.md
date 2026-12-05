# Implements interface named arguments — 2026-12-06

## Change

Added `TestInterfaceDispatchMapsNamedArgumentsUsingContractParameterNames` to `internal/interpreter/class_registration_test.go`.

The interface contract declares:
- `target As Long` ByRef
- `amount As Long` Optional ByVal, default 5

The implementation method `_INamedArgumentContract_Apply` uses different names:
- `destination`
- `increment`

The caller binds arguments in reverse order using the interface's names:

```vb
service.Apply(amount:=7, target:=counter)
```

The implementation adds `increment` to `destination`. Starting from 10, the caller's ByRef variable must become 17.

## Why this matters

The interface is the caller-visible contract. Named arguments must resolve against its parameter names, not the implementation's private parameter names. The test exercises this distinction through a real interface-typed object call rather than a signature helper.

## Verification

- Test commit: `77ebb345d627503319ab8130622bbdc2837d9e2f`.
- No local Go test was executed.
- CI status for this commit is pending inspection. Do not claim the test passed without runner output.

## Next

Add negative runtime cases for unknown interface parameter names, duplicate parameter binding, and positional arguments after named arguments. Confirm validation happens before the implementation body and before ByRef writeback.

## Negative binding coverage

Added `TestInterfaceDispatchRejectsInvalidNamedArgumentsBeforeByRefMutation` with three invalid calls:

- Unknown interface contract parameter name.
- Duplicate binding of the same interface parameter.
- Positional argument after a named argument.

Each case creates a fresh interface-typed receiver and ByRef target initialized to 10. The call must fail and the target must remain 10, ensuring invalid binding is rejected before implementation-side mutation.

Negative-test commit: `9ab06ffc200c1024ae8b22ae305e02b5dcd78155`.

No local Go execution was run. CI must be checked separately; all coverage remains unverified until actionable runner output is available.
