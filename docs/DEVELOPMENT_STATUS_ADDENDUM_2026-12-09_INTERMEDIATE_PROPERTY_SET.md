# Development status — intermediate Property Set handler

Date: 2026-12-09

- Added the Property Set counterpart to the intermediate Property Let handler regression.
- The intermediate procedure receives an Object ByRef parameter, performs external PropertyPutRef, and handles the Host callback error locally.
- The test checks the caller-visible object reference, captured Err metadata, Resume Next continuation, dispatch kind and handler cleanup.
- Commit: `ca3eb259e0374ed6fa36460a8f582bb63e5a847c`.
- Validation: pending actual CI runner execution.

ByRef lifetime investigation:
- The interpreter's `variable` cells can be backed by `readValue` / `writeValue` closures and may be proxy cells over caller storage. A forwarded ByRef parameter is therefore an alias to caller-owned storage, not necessarily storage owned by the callee's Environment.
- The public dispatch reference contract says the Host receives caller storage references for the duration of `InvokeDispatch`; retaining them requires the adapter to establish its own ownership/clone contract.
- The internal Host transaction descriptor's opaque Handle must remain valid through transaction `Close`; it is not a procedure-frame reference.
- Therefore the next lifetime tests must distinguish an interpreter-created procedure alias from a Host dispatch reference and from a transaction Handle. Do not impose one blanket "invalidate at procedure return" rule on all three.
