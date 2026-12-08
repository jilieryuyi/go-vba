# Dispatch write lease failure handling

Date: 2026-12-09

Extended the optional DispatchReference write lease path with defensive cleanup and failure-path tests.

Runtime change:
- If BeginDispatchReferenceWrite returns both a non-nil lease and an error, the runtime now attempts to close the partially acquired lease and joins acquisition/cleanup errors. No Write callback is considered attempted, so no compensation obligation is fabricated.

Regression coverage:
- Close returns an error after the forward write: WriteBack reports the close error and compensates the possibly-published value.
- Lease Write panics: panic is converted to DispatchReferenceCallbackPanicError, Close still runs, and compensation restores the original value.
- Lease Close panics: panic is contained, and the compensation path is still attempted.
- Provider returns a lease together with an acquisition error: runtime closes the lease, does not invoke Write, and leaves caller storage unchanged.

These tests exercise callback behavior using deterministic in-memory adapters. They do not prove that a real native adapter's Close releases OS/COM resources after an internal panic; that remains an adapter contract and integration-test responsibility.

Commits: runtime cleanup `684cba59726df038d1033a3fccc65c0cc2efc5f4`; tests `3e222b163589c9e6e1a394cb16af1f71aea2e7f7`, `b420857bac8164c0eea49b5981015e0de046cff3`.
CI validation pending.
