# STA test fixture reference-count correction — 2026-12-11

Follow-up review found the real-STA test fixture used nativeEventAcquireState only to read the sink state before invoking. That helper deliberately increments the sink COM reference count to pin it for a callback, so using it as a plain accessor would leak one reference and invalidate sink teardown assertions.

Changed the fixture to use nativeEventState for non-owning inspection. The production Invoke path continues to use nativeEventAcquireState and its matching nativeEventRelease defer. This is a test-only correction; no production behavior changed.

Correction commit: 0048570863433329ffd30db59393e6ee67a6fe09.
The Windows test remains unexecuted successfully; see Actions evidence for this commit.
