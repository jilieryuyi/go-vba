# 2026-12-08 — Fix stale ByRef dispatch cleanup field

## Finding

A source audit of `NativeAutomationByRefArgument.Close` found a stale field reference:

- The struct now stores the initial interface pointer as `initialDispatchPointer uintptr`.
- The cleanup path still referenced the removed `initialDispatch` field when calling `closeNativeAutomationDispatchValue`.

This prevents Windows/amd64 compilation and had escaped the recent review because the associated Actions runners did not start executing jobs.

## Change

- Removed the obsolete preserve-wrapper parameter from `closeNativeAutomationDispatchValue`; this helper has one caller and the pending value is an independently adopted interface wrapper, not the source wrapper.
- Updated `NativeAutomationByRefArgument.Close` to call the helper with the pending decoded value only.
- Kept `initialDispatchPointer` for the separate ownership-transfer decision in `readNative`, where it distinguishes the original pointer placed into the native ByRef cell from a replacement returned by COM.

## Verification

- Production fix commit: `92cf326a687efbc87686e6e27360f957cc02e55d`.
- No Go command was run. Windows/amd64 compile and tests remain unverified until a real runner executes.
- This change addresses a definite compile-time stale identifier; it does not establish that the full package builds.

## Next audit

Run a Windows/amd64 compile as soon as a usable runner is available, then audit all remaining ByRef object ownership transitions: initial AddRef, COM replacement, read/adopt, staged cell write, caller writeback, and cleanup retry.
