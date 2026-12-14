# Deployment of nested visibility companions

Salesforce rejected all 133 deployments before test execution. Every native error names a class in the manifest's `requirements.dependency_sources`. Each failing class has the same Git blob as its counterpart in `named/`. The selected test classes received zero deployment diagnostics.

Fixture paths below are relative to `internal/apextest/testdata/conformance/nested_type_visibility/`.

## Native evidence

The table indexes the original Salesforce results at commit `5c5dde830e4d1d12ff5f9bb42af1484f826b1e01` on `grid-retriage-int6`. For chunk `NN`, the manifest line is in `grid-retriage-int6/oracle-root/manifest-chunk-NN.jsonl` and the deployment rows are in `grid-retriage-int6/chunks/chunk-NN.jsonl`. Each range contains one row per API in ascending order from 50.0 through 68.0. The manifest `id` matches the result's `probe`.

| Selected test | Chunk | Manifest line | Deployment rows |
| --- | --- | ---: | ---: |
| V035VisRt.m_v18 | 05 | 86 | 1437–1455 |
| VersionProbeaef184086972.probe | 05 | 92 | 1551–1569 |
| VersionProbe55a9cbebeb27.probe | 06 | 105 | 1772–1790 |
| VersionProbecaaf702bcfba.probe | 06 | 125 | 2136–2154 |
| VersionProbe92909f3b1019.probe | 10 | 79 | 1271–1289 |
| VersionProbe9f1fea5b1bae.probe | 10 | 80 | 1290–1308 |
| V035VisRt.m_v21 | 10 | 84 | 1366–1384 |

Each row has `native.success=false` and the same 46 component diagnostics across 13 classes. The first is `Type is not visible: V035Vis.Dn` in `V035VisOut.cls` at 2:25. The isolated plain-org fixture also records this rejection at APIs 62.0 and 67.0. Its separate test runs recorded `null` for both `m_v18` and `m_v21`. See `org.tsv` lines 197, 250, 252, 281, 334 and 336.

## Glade controls

At `481bd978734143cf23a5b74ae4d25d65e2d151eb`, stage `classes/*.cls` and `rt/*.cls` in a temporary Salesforce project. Set `sourceApiVersion` and each class's metadata `apiVersion` to the version under test. Run `glade check --no-cache` and `glade test --no-cache --class V035VisRt`. Repeat after adding `named/*.cls`.

Across all 19 versions the initial project passed the check. Both selections of `V035VisRt` executed all 12 methods. The fixture's deliberate assertions in `m_v18` and `m_v21` emitted `OBS|v18|null` and `OBS|v21|null`. Five additional synthetic test methods wrapping the owned `anon/v03.apex`, `v13.apex`, `v14.apex`, `v15.apex` and `v22.apex` snippets passed in both projects.

Adding the companions produced 45 Glade check errors across the same 13 classes. The test runner excluded those classes. Of the 46 native entries, 23 matched a Glade entry on class, message, line and column, counting duplicates. Comparing just class and message, Salesforce reported one additional `V035Vis.Pen` error in each of `V035VisOut` and `V035VisOutT`. Glade reported one additional `V035Vis.Pv` error in `W09`. All of these differences belong to the reject companions.

The U0008 rows in the [diagnostic table](companion-diagnostics.tsv) list the source positions for each companion class and message. Each position represents one diagnostic, including repeats at the same line and column. The positions and counts held across all seven native probes and all 19 API versions.
