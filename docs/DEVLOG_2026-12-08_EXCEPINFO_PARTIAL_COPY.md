# Development Log — Preserve Partial EXCEPINFO Metadata

Date: 2026-12-08

## Problem

The Windows EXCEPINFO copier previously returned a nil result whenever any one of Source, Description, or HelpFile BSTR copying failed. This discarded independent fields that had been copied successfully, as well as scalar metadata such as wCode, scode, and dwHelpContext.

## Change

`copyNativeEXCEPINFO` now always returns the populated metadata structure for a non-nil EXCEPINFO input, alongside an aggregated error identifying each BSTR field that failed. The Invoke error path can therefore preserve readable server diagnostics while still reporting copy failures. Native EXCEPINFO cleanup remains responsible for freeing all original BSTRs.

## Regression test

Added a Windows/amd64 test that injects a BSTR length failure for Description while allowing Source and HelpFile to be copied. It verifies that scalar fields and readable strings survive, the failed field remains empty, the error identifies Description, and native BSTR ownership is still cleared.

## Commits

- Implementation: `db693cedf35a18cffe9355c29e07b5357f45dd95`
- Regression test: `f734cd2506058e4ec94a02789ab61b471cda2ef2`

## Validation

No local Go test or formatting run is claimed. The regression test is Windows/amd64-specific and requires a functioning Windows runner.
