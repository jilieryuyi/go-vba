# Development log — 2026-12-08: Enum array identity across three ByRef frames

## Change

Added a three-procedure-frame regression for declared Enum array identity. A public Enum array is passed ByRef from a caller into an intermediate procedure, forwarded through a second ByRef procedure, and finally offered to a plain Long() ByRef parameter.

The final binding must reject the call based on declared Enum identity, despite the intermediate parameter cells having Long-compatible element storage. The test also checks that the rejection is Enum-specific and that the original caller array element remains unchanged.

This is regression coverage for the parameter-cell metadata propagation path; it does not add new runtime behavior beyond the Enum array compatibility check already committed.

## Regression coverage

- Caller declares a public Enum and a dynamic array of that Enum.
- Two forwarding procedures each declare the same public Enum array ByRef.
- The final procedure declares a Long() ByRef parameter and attempts a write.
- The call must fail with an Enum-related error before the final procedure can mutate the array.
- The caller's original element remains unchanged.

## Validation

The regression has been committed but Go tests have not been executed in this environment. CI must be inspected for actual runner and step evidence; a queued run or pre-step failure is not a passing test.
