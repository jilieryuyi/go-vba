> **Superseded implementation note:** This entry records the initial physical-source-line implementation. It was subsequently corrected to VBA numeric line-label semantics. The current implementation and authoritative behavior are documented in [DEVLOG_2026-12-06_NUMERIC_ERL.md](DEVLOG_2026-12-06_NUMERIC_ERL.md).

## 2026-12-06 continuation — Err.Erl source-line tracking

- Added the read-only `Err.Erl` property to the context-scoped Err object.
- The execution loop records the one-based source line of the statement that actually raised the error; source-less synthetic statements report 0.
- `Err.Clear` resets Erl together with the public Err properties.
- Preserved the originating line while nested block errors are wrapped into procedure-level Resume continuations, preventing an outer If/With/loop statement from replacing the failing inner statement's line.
- Added interpreter tests for a numbered `Err.Raise` line, `Err.Clear`, missing source coordinates, and preservation of the original inner line through nested If execution.
- A follow-up regression test was committed as `468a475d41036474fa33fde85cfa8b9a0e6397b9`.
- Commits: `47c4545002037e02b9925bb21201ba7a076c7871`, `357294440e0581122f89de176b71f0634fe04c59`, `381436feca88f9563750b2e336c7988adad6f4e4`, `d5213cbcdec89f4878a6aabc9eb1bc2c6497f042`, `35586c76991307c40d2b04ae9a8705fa806b5916`.
- Verification: pending; no passing CI result is claimed.
