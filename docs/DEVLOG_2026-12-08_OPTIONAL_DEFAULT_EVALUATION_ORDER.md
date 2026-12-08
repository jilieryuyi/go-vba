# Optional default evaluation order

Date: 2026-12-08

## Change

Added `internal/interpreter/procedure_optional_default_evaluation_order_test.go`.

The integration test uses side-effecting functions in two omitted Optional defaults and one explicitly supplied named argument targeting a later parameter. It asserts:
- explicit argument expressions execute first;
- omitted defaults execute afterward in declaration order;
- each expression executes exactly once;
- parameter values are still assigned to their declared slots;
- the procedure frame is restored.

Expected evaluation sequence is explicit value 1, first default 2, second default 3, producing 231.

Commit: `f187e05ba265379a1403d9e950c09daf6c302a5f`.

## Validation

Not compiled or executed. GitHub Actions has repeatedly returned completed failures with no job steps or logs; test status is unknown.

## Notes

This test documents the interpreter's current explicit-first/defaults-in-declaration-order contract. It is a compatibility target to validate against VBA behavior, not proof that all Office VBA versions use this exact evaluation order.
