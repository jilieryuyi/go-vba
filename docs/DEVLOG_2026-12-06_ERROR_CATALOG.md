## 2026-12-06 continuation — expand the built-in VBA runtime error catalog

- Expanded `runtime.VBAErrorCatalog` with 18 documented trappable errors missing from the initial common subset: 10, 14, 16, 17, 18, 47, 48, 49, 51, 57, 59, 63, 67, 68, 71, 93, 97 and 98.
- Added runtime catalog assertions for stable numbers, names and English descriptions.
- Added interpreter integration coverage proving both `Error(number)` and `Err.Raise number` expose catalog descriptions.
- Descriptions and error numbers were checked against Microsoft Learn's *Trappable errors* reference: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/trappable-errors
- Commits: `11a9502c7ffa68d6e05e33c5d0d3bf76b79e47f4`, `ae41a8a8ee71bcda25625c6c5e89387b1e952212`, `94684215463b9c0a2299f802f543350f57a7e508`.
- Verification: not yet executed. Prior Actions failures occurred before runner allocation; do not infer test success.
