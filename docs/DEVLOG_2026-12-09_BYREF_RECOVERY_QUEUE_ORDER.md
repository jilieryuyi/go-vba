# Host ByRef recovery queue ordering under concurrency

Date: 2026-12-09

## Issue

A retry pass snapshots the current recovery queue and executes Host callbacks without holding the queue mutex. A new invocation may append recovery entries while that pass is running. The previous merge kept newly appended entries first and then appended older entries that had failed again, reversing their age order.

## Change

The merge now places still-failing entries from the retry snapshot first, in their existing order, then appends entries added during the callback window. This preserves the older recovery work ahead of newer work while keeping Host callbacks outside the mutex.

## Regression

Added `TestHostByRefRetryKeepsOlderFailuresAheadOfConcurrentEntries`. It blocks an older restore callback, appends a newer recovery item concurrently, releases the callback with an error, and asserts the retained queue remains [older, newer].

## Validation

Go formatting, tests, and vet still require a functioning Go 1.23 runner. Recent Actions jobs have failed with missing step data; no passing test result is claimed.
