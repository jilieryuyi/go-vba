## Latest continuation — complete Err metadata reset assertions

- Extended the automatic On Error reset regression to include Err.HelpFile and Err.HelpContext, ensuring all six exposed metadata properties are checked across GoTo label, Resume Next, and GoTo 0.
- Test commit: `b380c482fbd055b3081f21675cd63e99b5ff1c3e`.
- Verification remains pending; no gofmt, focused/full tests, race, vet, or Windows/amd64 pass is claimed.
- Next: run the focused test and full validation on a runner with readable job logs; if green, move to the next P10 Host Adapter / VBA error propagation acceptance gap rather than adding more cleanup-only permutations.

---

