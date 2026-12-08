# Development status — DispatchReference lease failure paths

Date: 2026-12-09

- Added cleanup for a provider that returns a non-nil lease and an error.
- Verified no Write callback and no compensation obligation on failed acquisition.
- Added tests for lease write panic, close error, close panic, and partial-acquisition cleanup.
- Close errors are treated conservatively as a possibly published write and trigger compensation.
- Existing adapters without the lease capability remain on the legacy path.
- Native resource release after a panic still depends on adapter implementation; the runtime can contain the panic and attempt cleanup but cannot guarantee OS/COM cleanup.
- Commits: `684cba59726df038d1033a3fccc65c0cc2efc5f4`, `b420857bac8164c0eea49b5981015e0de046cff3`.
- CI validation pending.
