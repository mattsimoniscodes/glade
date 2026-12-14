# LWC compile conformance timings

The paired unsharded LWC compile runs took **11,206.32 and 10,059.61 seconds**, a saving of **19 minutes 6.71 seconds (10.2%)**. Both passed all 1,998 entries with zero skips. The integration base was `52f94eacf4a1f11157ae78ca13367deae4ae75e3` and the measured candidate was `21fcdac9fe3bfc8a5a09846d8817fb5822a76ab8`. The relaunch uses the shared conformance batch helper for the sweep. All other compile package source matches the measured candidate.

All 15 focused pairs used exact test names, JSON events, CPU and memory profiles, disabled test caching and no timeout. The sweep row comes from the relaunch on a four-CPU host with Go 1.27.4, CGO, `GOMAXPROCS=1`, Node 22.23.5 and the locked LWC compiler 9.4.3. The other rows come from the saved integration-base comparisons. Each pair passed the same parent and subtests. In total both revisions passed 15 parents and 25 subtests. L10 and the sweep reached 2×. [Integration measurements](../docs/performance/lwc-compile-conformance.md#retained-changes-on-the-current-integration-base)

| Test | Before s | After s | Subtests before/after | Technique |
| --- | ---: | ---: | ---: | --- |
| `TestLWCGateWindowSweepCompile` | 60.89 | 6.43 | 19/19 | Use one compiler process per API for all 12 bundles. |
| `TestL10SalesforceConformance` | 570.27 | 228.72 | 1/1 | Dispatch independent reads to the next free page. The default pool rises from 8 to 18. |
| `TestL19SalesforceConformancePart3of3` | 507.53 | 378.24 | 1/1 | Overlap isolated projects on hosts with at least 16 GiB and no explicit browser limit. |
| `TestL04SalesforceConformance` | 88.05 | 90.15 | 0/0 | Original harness. |
| `TestL09SalesforceConformancePart1of2` | 363.88 | 364.14 | 1/1 | Original harness. |
| `TestL22SalesforceConformance` | 340.91 | 341.53 | 3/3 | Original harness. |
| `TestL23SalesforceConformance` | 256.12 | 261.76 | 0/0 | Original harness. |
| `TestL11SalesforceConformanceAPI67` | 599.63 | 592.77 | 0/0 | Original harness. |
| `TestL11SalesforceConformanceAPI68` | 599.39 | 603.73 | 0/0 | Original harness. |
| `TestL07SalesforceConformanceAPI59Part1of2` | 363.83 | 363.57 | 0/0 | Keep the ordered Apex page and both four-second observations. |
| `TestL07SalesforceConformanceAPI59Part2of2` | 363.33 | 364.19 | 0/0 | Keep the ordered Apex page and both four-second observations. |
| `TestL07SalesforceConformanceAPI67Part1of2` | 365.24 | 363.04 | 0/0 | Keep the ordered Apex page and both four-second observations. |
| `TestL07SalesforceConformanceAPI67Part2of2` | 363.80 | 362.48 | 0/0 | Keep the ordered Apex page and both four-second observations. |
| `TestL07SalesforceConformanceAPI68Part1of2` | 363.73 | 363.25 | 0/0 | Keep the ordered Apex page and both four-second observations. |
| `TestL07SalesforceConformanceAPI68Part2of2` | 362.05 | 360.64 | 0/0 | Keep the ordered Apex page and both four-second observations. |

The sweep profiles sampled 0.37 and 0.14 seconds of Go CPU. Sampled allocation totals fell from 47.69 to 22.83 MiB. Batching reduces compiler process starts from 228 to 19. Both runs passed V50 through V68 in order, including each expected diagnostic and emitted registration check.

L07's captured observation windows account for 336 seconds per part. The complete versioned project inputs had distinct digests. L04, L22 and L23 worker-count trials either slowed the tests or changed browser observations. The L11 field-comparison prototype saved 8.1%, and two larger read pools saved 6.1% and 7.5% over the three-deep trial. All fell below the 10% cutoff. [Discarded experiments](../docs/performance/lwc-compile-conformance.md#discarded-experiments)

## L11 decision

L11 APIs 67 and 68 already failed under the race detector on the integration base. The last scheduling trial observed only 1/213 and 2/213 DOM values, compared with 27/213 and 88/213 on the base. Faster termination followed propagation of startup timeouts to later rows. The delivery restores the integration base's L11 Go harness, browser driver and production storage comparison byte-for-byte. The storage comparison and L11 read-scheduling optimizations remain open. The release needs no ABI bump for these test-harness changes.

## Verification of retained changes

On the measured integration candidate, the repository build, touched-package vet, 249 compile native-conformance entries, 91 browser-helper and shard-planner entries (regular and race), and 3,644 repository-guard entries passed. The parked branch retained the measured compile harness after withdrawing the L11 trial. The relaunch changes only the sweep implementation in that package. Its top-level inventory still matches all 147 test declarations on the integration base.

The relaunch passed `go build -p 2 ./...`, vet on the five focused packages, the LWC shard partition test and all four Node scheduling checks. Changed Go files passed `gofmt -l`. The sweep passed all 20 entries in both regular and race runs. The sweep configuration, legacy compiler fallback and bundle floor tests together passed 201 entries in each mode. The native selection ran with `GLADE_HOME` pointing to the prepared checkout and passed all 249 compile entries. Storage passed all 29 native and differential entries, and the full repository guard passed 3,644 entries. These counts include subtests and have zero skips.

After restoring L11, `node --test lwcruntime/test/l11-browser-scheduling.test.mjs` passed all four cases on this host. Changed Go files passed `gofmt -l`. The patch passed `git diff --check` and `bash scripts/pr-check.sh --base campaign/int6-fold27-trial`. The latter reported its optional private denylist was unset and flagged removed harness lines for review. The replacement loops still compare every native expected row.

On this 15.5 GiB Linux host, the retained race run passed the sweep in 48.05 seconds, L10 in 268.19 seconds, and L19 part 3 in 571.87 seconds with its original serial project schedule. L10 matched 498/498 rows, including 354 DOM observations. L19 matched 128/128 primary rows, 38/38 controls and 16/16 diagnostics. All 19 sweep API versions and 249 compile native-conformance entries passed.

| Local check on the retained code | Wall s | Result |
| --- | ---: | --- |
| L10, L19 part 3, window sweep and compile NativeConformance with race detector | 1,317.00 | 273 passed, 0 failed, 0 skipped |
| Focused Go package build | 101.69 | Passed |
| Vet on all five focused packages | 255.27 | Passed |
| Compile NativeConformance | 63.87 | 249 passed, 0 failed, 0 skipped |
| Browser API helper | 1.60 | 30 passed, 0 failed, 0 skipped |
| Shard planner | 7.91 | 61 passed, 0 failed, 0 skipped |
| Browser API helper with race detector | 3.28 | 30 passed, 0 failed, 0 skipped |
| Shard planner with race detector | 6.73 | 61 passed, 0 failed, 0 skipped |
| Repository guard | 153.79 | 3,644 passed, 0 failed, 0 skipped |

## OUT OF SCOPE

P2 internal/lwc/compile/testdata/l11_browser.mjs:83 — On the integration base, page navigation can time out under the race detector during the L11 browser replays.

## Rejected combined trial

The measurements below record the L11 scheduling and storage experiments, including their passing regular runs. The 16.7% and 20.4% package reductions belong to those experiments. The delivered reduction is 10.2%.

With the L11 and storage experiments enabled, the unsharded compile package fell from 11,206.32 to 9,329.74 seconds. All 1,998 entries passed in both regular runs. L10 and the compiler window sweep exceeded 2×. L11 API 67 reached 1.75× and API 68 reached 1.97×. The [paired timings](#combined-trial-on-the-current-integration-base) cover all 15 named tests.

The earlier delivery measured below saved 35 minutes 39 seconds (20.4%). L10, L11 API 67, L11 API 68 and the compiler window sweep reached 2× in that comparison. All 1,998 entries passed in its regular and race runs.

The baseline was `9326426a6066830ecba3253f7d311f67eb6f7d2b`. The measured delivery code was `8bfa6182f472ba6eb11f42acced6037c15b02686`. The target branch incorporated a newer integration revision during validation, including changes to storage and compiler dependencies. The package times include those incoming changes and measure a single Cloud-host process. The release host uses six compile shards. Both runs used the same host, Go 1.27.4 with CGO, `GOMAXPROCS=1`, Node 24.22.3, the locked npm dependencies and Chromium 156. Each timing comes from a terminal JSON event in `go test -p 2 -json -count=1 -timeout=0 ./internal/lwc/compile`. Each named base test also ran alone with an exact-name filter, `-cpuprofile` and `-memprofile`.

| Test | Before s | After s | Subtests before/after | Technique |
| --- | ---: | ---: | ---: | --- |
| `TestL04SalesforceConformance` | 91.02 | 67.00 | 0/0 | Original six-page schedule |
| `TestL07SalesforceConformanceAPI59Part1of2` | 360.45 | 359.02 | 0/0 | Preserve ordered Apex and LDS observations |
| `TestL07SalesforceConformanceAPI59Part2of2` | 360.26 | 357.42 | 0/0 | Preserve ordered Apex and LDS observations |
| `TestL07SalesforceConformanceAPI67Part1of2` | 359.43 | 358.06 | 0/0 | Preserve ordered Apex and LDS observations |
| `TestL07SalesforceConformanceAPI67Part2of2` | 358.69 | 356.61 | 0/0 | Preserve ordered Apex and LDS observations |
| `TestL07SalesforceConformanceAPI68Part1of2` | 359.98 | 359.29 | 0/0 | Preserve ordered Apex and LDS observations |
| `TestL07SalesforceConformanceAPI68Part2of2` | 358.40 | 356.99 | 0/0 | Preserve ordered Apex and LDS observations |
| `TestL09SalesforceConformancePart1of2` | 361.51 | 355.29 | 1/1 | Ordered browser history for each API |
| `TestL10SalesforceConformance` | 555.28 | 223.37 | 1/1 | Assign the next independent read to a free page |
| `TestL11SalesforceConformanceAPI67` | 598.73 | 282.22 | 0/0 | Ordered starts, overlapping read completion and typed org comparison |
| `TestL11SalesforceConformanceAPI68` | 595.26 | 262.11 | 0/0 | Ordered starts, overlapping read completion and typed org comparison |
| `TestL19SalesforceConformancePart3of3` | 498.70 | 370.75 | 1/1 | Overlap isolated ordinary and control projects |
| `TestL22SalesforceConformance` | 330.25 | 319.52 | 3/3 | Original three-page schedule |
| `TestL23SalesforceConformance` | 180.40 | 149.77 | 0/0 | Original six workers, fresh context per row |
| `TestLWCGateWindowSweepCompile` | 137.83 | 9.58 | 19/19 | One compiler batch per API version |

### Measurements and conformance decisions

L10 hands each independent read to the next free page and raises the default pool from eight to eighteen. The three-page constrained mode and explicit page limit still apply. L11 preserves the original read groups, click order within each group and initialization-failure propagation. It overlaps completion in separate documents, uses the original schedule for legacy fixture preparation and runs mutations serially after every read finishes. The Node scheduling test covers ordering and failure propagation.

The L11 API 68 base profile spent 150.36 CPU seconds comparing persisted org states. Typed reads reduce reflection allocations while retaining the original deep-equality semantics. On the same browser schedule, the focused run fell from 444.30 to 319.62 seconds. A differential test checks both argument orders against the previous production path, including detached values, pointer fields, missing keys and nil versus empty maps and slices.

L19 runs its ordinary project alongside the serial control projects when the host meets the two-browser memory budget and has no explicit concurrency override. Each project owns its org, server and browser. The fifteen-row histories, primers, DOM windows and inspector windows retain their order. The compiler sweep stages twelve independent bundles and invokes one batch per API, reducing 228 compiler starts to 19. A batch error or duplicate basename falls back to isolated compilation. Every gate and emitted-JavaScript registration check still runs. [Earlier branch comparisons](../docs/performance/lwc-compile-conformance.md)

Before the newer integration arrived, a matched trial on the original dependencies measured L10 at 216.36 seconds, the two named L11 versions at 277.87 and 247.91, L19 part 3 at 370.41, and the sweep at 9.06. These numbers include the experimental L11 harness.

Each L07 part has 42 ordered Apex rows on a shared page. Two four-second observations per row account for 336 seconds. The API version is part of the generated bundle declaration. L09’s no-data rows require 192 seconds across its three API passes. Its six compiler processes accounted for about 1.5% of the combined browser and compiler time. The relative paths, file bytes and project configuration gave distinct digests for all 20 versioned project trees. Each API still compiles and compares its own full output.

The nine-page L22 trial took 129.68 seconds against 330.25. An independent comparison found five changed disabled-modal timeout messages despite passing assertions. Both L22 driver files on the delivery branch match the pinned base byte-for-byte.

L04 took 75.61 seconds alone on the base. Overlapping compilation and observation took 83.61 seconds. Three and twelve browser workers took 93.22 and 106.18 seconds. L23 with twelve workers took 219.83 seconds against 211.77 and failed a native comparison. These trials were dropped. An L11 field-by-field comparison prototype saved 8.1%. Raising the retained read depth from three to four or six saved 6.1% or 7.5%. Those trials fell below the 10% cutoff.

### Verification on the earlier base

All 15 named tests and their 25 subtests passed on the pinned base and in both delivery runs. All 1,998 names ran in the same top-level and per-parent subtest order. The 117 Go log messages from the named tests matched in order after removing source-line prefixes, including the 61 native result summaries.

Across both delivery runs, all 507 lines of the L10 report, all 298 lines for each of the three L11 APIs, and all 180 lines of the L19 part 3 report matched the pinned base byte-for-byte. The 713-line L22 report preserved every browser value, timeout message, status, expected value and row position. The only raw differences were checkout and temporary-directory prefixes in 26 compiler diagnostics in the normal run and 26 in the race run.

An additional pinned-base API 67 race control passed in 1,096.78 seconds and produced the same 298-line L11 report as the delivery race run.

| Check | Result |
| --- | --- |
| Formatting and patch checks | Every Go file changed since the pin passes gofmt. The delivery patch passes `git diff --check` against the target branch |
| Build and vet | `go build -p 2 ./...` and vet on the four affected Go packages passed |
| Node scheduler ordering and failure test | Passed |
| Full LWC runtime Node suite | 489 passed with zero skips in 120.72 seconds using the browser harness’s required absolute temporary directory |
| LWC compile | 1,998 passed in 8,368.46 seconds |
| LWC compile with race detector | 1,998 passed in 10,518.36 seconds |
| Storage | 8,776 passed in 583.47 seconds |
| Storage with race detector | 8,776 passed in 4,168.64 seconds |
| LWC NativeConformance | 249 passed in 15.88 seconds |
| Storage NativeConformance | 8 passed in 5.46 seconds |
| Browser API helper | 30 passed in 0.31 seconds |
| Browser API helper with race detector | 30 passed in 1.33 seconds |
| Scripts, including shard inventory | 2,088 passed in 408.12 seconds. One existing macOS-only test skipped on Linux |
| Scripts with race detector | 2,088 passed in 458.42 seconds. One existing macOS-only test skipped on Linux |
| Repository guard | 3,644 passed in 41.78 seconds |

The full base LWC run recorded 1,996 passes and two failure events. The mock compiler in `TestLWCCompilerProtocolFailures/invalid_references` closed its input pipe before the write completed. That subtest and its parent passed in ten isolated base repetitions and in both delivery runs. A whole-history whitespace check also reproduced the incoming integration’s 305 trailing-whitespace warnings in three unchanged data files. The pinned base repository guard reported 38 findings in two existing files. The incoming integration resolved them, and the full guard passed on the delivery branch.

### Combined trial on the current integration base

The integration base was `52f94eacf4a1f11157ae78ca13367deae4ae75e3`. The combined candidate was `00f6bb698924f749e5c5633623bf8e2eed0b66ec`, whose executable source matches `8bfa6182f`. Both ran serially on the same four-CPU Linux allocation with Go 1.27.4, CGO, `GOMAXPROCS=1`, Node 24.22.3, Playwright 1.60.0 and Chromium 156.0.8078.79. Each Go test command used `-count=1`. Native fixtures and compiler expectations were the same on both trees.

| Check | Wall s | Result |
| --- | ---: | --- |
| gofmt on changed Go files | | Clean |
| Repository build | 149.29 | Passed |
| Package vet | 141.75 | Passed |
| L11 Node scheduling test | 0.19 | Passed |
| Storage NativeConformance | 23.53 | Passed (8 passed, 0 failed, 0 skipped) |
| LWC NativeConformance | 34.75 | Passed (249 passed, 0 failed, 0 skipped) |
| Browser API helper | 0.90 | Passed (30 passed, 0 failed, 0 skipped) |
| Browser API helper race | 2.65 | Passed (30 passed, 0 failed, 0 skipped) |
| Shard planner | 5.13 | Passed (61 passed, 0 failed, 0 skipped) |
| Shard planner race | 3.59 | Passed (61 passed, 0 failed, 0 skipped) |
| Repository guard | 67.04 | Passed (3,644 passed, 0 failed, 0 skipped) |
| TestL11SalesforceConformanceAPI67 isolated profile | 346.05 | Passed (1 passed, 0 failed, 0 skipped) |
| TestL11SalesforceConformanceAPI68 isolated profile | 301.56 | Passed (1 passed, 0 failed, 0 skipped) |
| Storage | 700.33 | Passed (8,776 passed, 0 failed, 0 skipped) |
| Scripts | 634.73 | Failed (2,063 passed, 12 failed, 6 skipped) |
| Scripts race | 623.56 | Failed (2,078 passed, 10 failed, 1 skipped) |
| LWC compile | 9,329.74 | Passed (1,998 passed, 0 failed, 0 skipped) |
| LWC compile race | 9,495.12 | Failed (1,995 passed, 3 failed, 0 skipped) |

The regular unsharded compile package took 11,206.32 seconds on the integration base and 9,329.74 seconds on the combined candidate. The wall-time reduction was 1,876.58 seconds (16.7%).

The following timings are terminal JSON events from those two package runs. The isolated base profiles and intermediate timings are in the [earlier report](../docs/performance/lwc-compile-conformance.md).

| Test | Before s | After s | Subtests before/after | Technique |
| --- | ---: | ---: | ---: | --- |
| TestLWCGateWindowSweepCompile | 181.01 | 16.78 | 19/19 | Batch the 12 bundles at each API. |
| TestL10SalesforceConformance | 565.30 | 232.74 | 1/1 | Schedule each read on the next available page. |
| TestL19SalesforceConformancePart3of3 | 503.18 | 386.46 | 1/1 | Overlap isolated ordinary and control projects. |
| TestL04SalesforceConformance | 160.29 | 102.62 | 0/0 | Original harness. |
| TestL09SalesforceConformancePart1of2 | 363.61 | 372.81 | 1/1 | Original harness. |
| TestL22SalesforceConformance | 371.58 | 355.36 | 3/3 | Original harness. |
| TestL23SalesforceConformance | 332.38 | 283.82 | 0/0 | Original harness. |
| TestL11SalesforceConformanceAPI67 | 601.45 | 344.11 | 0/0 | Ordered L11 starts, overlapping reads and typed org comparison. |
| TestL11SalesforceConformanceAPI68 | 596.65 | 302.72 | 0/0 | Ordered L11 starts, overlapping reads and typed org comparison. |
| TestL07SalesforceConformanceAPI59Part1of2 | 363.89 | 362.58 | 0/0 | Original harness. |
| TestL07SalesforceConformanceAPI59Part2of2 | 360.87 | 359.43 | 0/0 | Original harness. |
| TestL07SalesforceConformanceAPI67Part1of2 | 363.38 | 361.91 | 0/0 | Original harness. |
| TestL07SalesforceConformanceAPI67Part2of2 | 361.34 | 359.29 | 0/0 | Original harness. |
| TestL07SalesforceConformanceAPI68Part1of2 | 362.30 | 359.91 | 0/0 | Original harness. |
| TestL07SalesforceConformanceAPI68Part2of2 | 361.14 | 356.79 | 0/0 | Original harness. |

The same 1,998 entries reached identical terminal outcomes on both revisions.

The combined race run recorded three failed entries. Its L11 API 59 replay matched 102 of 285 primary rows with eighteen pages. At `031ba2587f` the race build uses one in-flight observation per original read group. The regular build retains three on the read-only fixture. Both builds compare the same 285 primary rows and 32 rejection diagnostics per API. The [race controls](../docs/performance/lwc-compile-conformance.md#l11-race-controls-on-the-current-integration-base) record the API 59 results from the integration host.

The trial touched storage and would have required `testRuntimeCacheABI` at release. The delivery withdrew that production change.

#### Local L11 race replays

These runs use Go 1.27.4 with CGO, `GOMAXPROCS=2`, Node 22.23.4, Playwright 1.60.0 and its Chromium 148.0.7778.96 on a shared Linux host. Each command selects one complete API test with `go test -race -p 2 -json -count=1 -timeout=0`. Each original group uses one page. The table counts all 285 primary rows, including the 72 compile and metadata rows. Diagnostics are counted separately.

| Revision | API | Elapsed s | Primary matches | Compile and metadata | Rejection diagnostics | Data-race warnings |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `52f94eacf4` integration base | 67 | 641.56 | 99/285 | 72/72 | 32/32 | 0 |
| `031ba2587f` source | 67 | 1,236.25 | 128/285 | 72/72 | 32/32 | 0 |
| `52f94eacf4` integration base | 68 | 1,291.89 | 140 exact + 20 qualified / 285 | 72/72 | 32/32 | 0 |
| `031ba2587f` source | 68 | 530.86 | 87 exact + 13 qualified / 285 | 72/72 | 32/32 | 0 |
| `cf353de287` serial loop trial | 67 | 320.57 | 73/285 | 72/72 | 32/32 | 0 |
| `cf353de287` serial loop trial | 68 | 196.37 | 74/285 | 72/72 | 32/32 | 0 |

The API 67 candidate reported 150 browser navigation timeouts, including errors propagated to later rows in the original group. Six fixture observations reached their 30-second limit, and one read returned the no-data result. Both Node scheduler tests passed, including single-page reuse and propagation of a startup failure.

The base reported 180 navigation timeouts and six fixture timeouts. It observed 27 DOM values. The candidate observed 57. All 285 row IDs, native expectations, diagnostic columns and oracle references matched in order. Of the 99 base matches, 97 also matched on the candidate and two hit the fixture deadline. The candidate matched 31 rows that had timed out on the base. The elapsed times include the driver's propagation of initialization failures and cannot establish a race-mode speedup.

At API 68 the base observed 88 DOM values and the candidate observed 28. Each had four fixture timeouts. Navigation timeouts increased from 121 to 181, including propagation to later rows. The candidate lost 60 previously accepted rows to those navigation errors. One additional exact match and one fixture timeout exchanged outcomes. All 285 row IDs, expected values, diagnostic columns and oracle references again matched in order.

A separate scheduler comparison fed each of the four recorded browser traces into the original serial loop and the candidate's single-page scheduler. Given the same startup failures, both attempted the same rows in the same per-page order and reproduced every recorded value and propagated error across all 213 DOM rows. The live race observations differed as reported above.

The per-page comparison did not cover order across groups. A deterministic two-group test exposed a difference when one click failed while the other group completed its row. The original loop started `a1, b1, a2, b2`. The one-slot promise scheduler started `a1, b1, b2, a2`. The regression test failed at `9866b8dc05`. The follow-up trial awaited each complete observation in single-page groups. All three Node scheduler tests pass. Comparing both schedulers across 256 combinations of click outcomes and completion delays reproduced the original start order in every case.

#### Local verification after the race scheduling change

All Go commands used CGO, `-p 2` and `GOMAXPROCS=2`. Each finished before the next started. The regular and race storage selections included the differential comparison against `reflect.DeepEqual` and every matching `NativeConformance` test.

| Check | Wall s | Result |
| --- | ---: | --- |
| Vet on compile, storage, browser API helper, scripts and shard planner | 236.36 | Passed |
| Repository guard | 143.13 | 3,644 passed, zero skips |
| Storage differential and native conformance | 32.00 | 29 passed, zero skips |
| Storage differential and native conformance with race detector | 320.12 | 29 passed, zero skips |
| LWC compile native conformance | 40.27 | 249 passed, zero skips |
| L11 API 67 isolated regular profile | 406.51 | 285/285 primary matches, including all 213 DOM rows, and 32/32 rejection diagnostics |
| L11 API 68 isolated regular profile after the ordering fix | 549.45 | 241 exact matches and 44 qualified matches, all 213 DOM rows observed, 32/32 rejection diagnostics |

API 67 took 395.32 seconds inside the regular test and had zero subtests. The CPU profile sampled 358.83 seconds of Go CPU, including 132.05 cumulative seconds in the typed field-map comparison. The regular and race runs used the default browser page counts for their respective builds.

API 68 took 527.80 seconds inside the test at `cf353de287` and had zero subtests. The qualified rows used the existing native request-ID and release-URL checks. CPU and memory profiles were collected for both local regular runs.

The server's save decision calls `PersistedFieldsIdentical` from both LWC Apex and Apex REST. The clone, write, and REST persistence checks passed the same 13 test entries on the base and candidate with zero skips. The REST native cases included APIs 62, 67 and 68. The existing `BenchmarkLightningWireRequestSetup/OrgEqual` ran five comparisons per checkout on the same project fixture with `-benchmem -benchtime=5x`.

| Revision | ms/op | Bytes/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Integration base | 47.39 | 5,467,992 | 18,747 |
| Candidate | 14.86 | 2,239,240 | 16,436 |

The full regular scripts run took 1,194.35 seconds and recorded 2,073 passes, two failure events and six skips. The failure and its parent came from missing Ruby in `TestCIPrepareTreeReuse`. Four actionlint tests and the SQLite backup test skipped for missing executables. With Ruby 3.2.3, actionlint 1.7.12 and the SQLite 3.45.1 CLI, the complete Ruby-dependent test passed all ten entries in 3.77 seconds. The five dependency-skipped tests passed all 13 entries in 5.49 seconds. Combining these reruns by test name gives 2,088 passes and one skip, with every original test name retained. `TestCILocalReleaseLaneMetricsIncludeApexShards` requires macOS resource metrics.
