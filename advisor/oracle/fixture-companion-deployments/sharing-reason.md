# Deployment of sharing reason companions

Salesforce rejected all 76 deployments before test execution. Every native error names a class in the manifest's `requirements.dependency_sources`. Each failing class has the same Git blob as its counterpart in `rejectclasses/` or `variable_boundaries/invalidclasses/`. The selected test classes received zero deployment diagnostics.

Fixture paths below are relative to `internal/apextest/testdata/conformance/q3share/`.

## Native evidence

The table indexes the original Salesforce results at commit `5c5dde830e4d1d12ff5f9bb42af1484f826b1e01` on `grid-retriage-int6`. For chunk `NN`, the manifest line is in `grid-retriage-int6/oracle-root/manifest-chunk-NN.jsonl` and the deployment rows are in `grid-retriage-int6/chunks/chunk-NN.jsonl`. Each range contains one row per API in ascending order from 50.0 through 68.0. The manifest `id` matches the result's `probe`.

| Selected test | Chunk | Manifest line | Deployment rows |
| --- | --- | ---: | ---: |
| VersionProbe13db26f8e0c5.probe | 05 | 139 | 2428–2446 |
| Q3Share67.observed | 06 | 101 | 1696–1714 |
| Q3VarValid62.observed | 10 | 134 | 2302–2320 |
| Q3ShadowTest67.observed | 10 | 145 | 2510–2528 |

Each row has `native.success=false` and one diagnostic per reject class, 12 in total. The first two report `Variable does not exist: NotARealReason` in `Q3ShareReject62.cls` and `Q3ShareReject67.cls` at 2:43. The isolated fixture records these compile and test controls at APIs 62.0 and 67.0 in `org.tsv` lines 4–9, 18–19 and 26–27.

## Glade controls

At `481bd978734143cf23a5b74ae4d25d65e2d151eb`, stage the Apex classes in `project/classes/`, `shadow/classes/` and `variable_boundaries/validclasses/` in a temporary Salesforce project. Set `sourceApiVersion` and each class's metadata `apiVersion` to the version under test. Run `glade check --no-cache` and `glade test --no-cache --class-file` with the three named fixture test classes in the table. Repeat after adding `rejectclasses/*.cls` and `variable_boundaries/invalidclasses/*.cls`.

Across all 19 versions the initial project passed the check. The three `observed` methods passed in both projects. Synthetic test methods wrapping the owned `standard.apex`, `boundary.apex`, `shadow/shadow67.apex` and `variable_boundaries/variableValid.apex` snippets also passed in both projects.

Adding the companions produced 12 Glade check errors, matching all 12 native class and message pairs. Each source position differed. For example, Glade located both `NotARealReason` diagnostics at 2:1. The Glade test runner excluded the 12 companions and executed the selected tests.

The U0023 rows in the [diagnostic table](companion-diagnostics.tsv) list the native and Glade source positions for every reject class. They held across all four native probes and all 19 API versions. In the mixed project, the local test command returned exit code 1 and reported 12 excluded classes. All seven selected methods passed. The same selection in the clean project returned exit code 0.
