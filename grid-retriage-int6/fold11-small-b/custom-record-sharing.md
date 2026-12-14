# Private Case criteria sharing

Chunk 03, line 2430, covers the API 50.0 named test. Exact replay compared one
key, fixed zero, and left one open.

The native test reports visibility for both the matching and nonmatching
Cases with zero rule shares. The API 51.0–56.0 attempts failed deployment
during sharing recalculation. The effective sharing state in the API 50.0
capture is unverified. The private Case access and criteria sharing controls
at API 62.0 and 67.0 passed.

The 2026-12-07 retry verified Private Case sharing and deployed the original
named test at API 50.0. Both Cases were hidden from the reader and the insert
trigger saw zero rule shares. APIs 51.0–68.0 returned the same result.
See the [verified rows](../../internal/apextest/testdata/conformance/case_phase/named_source_versions/org.tsv).
