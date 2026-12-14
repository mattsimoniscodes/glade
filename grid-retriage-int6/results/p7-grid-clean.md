# P7 grid verdicts

Base `7ee84b26da`. The tables group identical verdicts by probe and source API.
A harness verdict identifies a capture, fixture, or comparison difference.
An exact match compares the complete observed outcomes.

- **H3.** The native outcomes come from the original chunks at `5c5dde830e`. Chunk 01 rows 795–813 cover the 19 `PclEditTest.run` cases selected for a fresh local replay. The other H3 verdicts reuse the archived comparison and the retained native conformance evidence. The comparator regression uses the exact fixture shape, method and truncated DML message, with synthetic Lead ID characters. Comparing 1,006 archived H3 and U1 pairs changed 17 verdicts, all from the generated Lead ID. The other 989 verdicts were identical. The archived replay also differed on the Case exception at 67.0 and 68.0, and on the Lead exception at 68.0. The current Glade build returns the captured exception types at both APIs. Across the 19 fresh observations, the base comparator reported 19 differences and the updated comparator matched all 19. [649 H3 keys](../../advisor/oracle/grid-int6-families/h3-harness-classified.tsv)
- **H6.** The 345 timeout keys come from `1cd3a6b79b` and the archived native recapture from `ecd5d17eee`. The local replay increased the outer command deadline from 180 to 600 seconds and used an eight-minute Apex test deadline. All 267 saved-method observations matched. For the 78 anonymous cases, Salesforce stopped during dependency setup and the local adapter produced no comparable observation. A retry of one case per fixture confirmed local compilation diagnostics before the anonymous runtime started. The scratch overlay used the current project-wide exclusion helper `reportedExclusions(nil)`, which retains the archived sort order.
- **U1-rest.** The 357 keys come from `u1-automation.tsv`, `u1-limits.tsv`, and `u1-objects.tsv` at `31c4d39b30`, with 139 Approval keys excluded. The original result files and the fresh local replay each cover all 357. The final verdicts contain 116 matches, 198 harness differences, and 43 product discrepancies. The grid comparator continues to compare CPU and UUID values literally.

## Fixes already on rolling-043

| Case | Commit |
| --- | --- |
| H3 queried custom DateTime text | `ec6c15409a` |
| H3 Developer Administrator permission inventory | `7170a02275`, `ed48c6d185` |
| H3 Q11 Contact identity projection | `8571a586b8`, `e30072c619` |
| H3 read-only Case and Lead row exception types | `74a339e430` |
| H3 calendar and two week-window clock comparisons | `fc014a960f`, `9c8b5be3ce` |
| H6 native dependency staging | `7a22f84708` |
| H6 assignment-save native behavior and coverage | `28f6bd9199`, `e8ea5ab779`, `26db1e4c9c` |
| U1 SUM constructor scale, OpportunityLineItem scale, and sparse Pricebook2 grants | `ba7a7c4cda`, `2a0d5ccfef`, `1c8fd92629` |
| U1 captured FlowInterview.InterviewStatus compile gate and event Flow-first routes | `d3132d8e00`, `8d869d65d9` |
| U1 PrivacyRTBFRequest RecordTypeId and Task.WhatId targets | `7dd5c956a9`, `efb6a4fdc4` |
| U1 unset standard checkboxes in saved Apex | `650ba6c99e` |
| U1 subscriber user mode and standard event callback rejection | `346c5d946a`, `a1395fd8c8`, `ddab30d169` |

## Native observations needed

- H6 batches F01–F05 need the original anonymous observation after dependency deployment. F01 is `anonfixture-3b58efcdb7b4423ea686d416` at 50.0–68.0 in Enterprise with Account Teams. F02, F03 and F05 are `loose-217905f2bdba31979f12ac49`, `loose-7c9073cb3aea705e89b0b10d`, and `loose-cc6ea85b85e4173fb3d84ea6` at 50.0–68.0. F04 is `loose-7f7ff49d64b319901f8c11f8` at 67.0–68.0. F02–F05 use Enterprise with Public Sector Access.
- H3 rows marked as needing native clocks or full inventories require the corresponding execution timestamps or full payloads. The Profile winner rows require complete ordered results across independently seeded inventories before choosing a general rule. [H3 rules](../../advisor/oracle/grid-int6-families/h3-normalization.md)
- U1 Flow observer failures require same-API observations with matching grants for the exact methods listed below. The native generated bind failure and missing local fixture grant are documented in `b35c29ded7`. The Knowledge category cases require the original companion metadata and category group. The hidden-reference case requires a native capture with the same dependency metadata as the replay.
- U1 event Flow context and callback heap cases still require matching Flow activation or startup heap evidence, respectively. The exact probes and APIs are in the U1-rest table.

## H3 (649 rows)

| Probe | APIs | Rows | Replay | Verdict |
| --- | --- | ---: | --- | --- |
| `anonfixture-11b8e8b0022cfc162ed622a0` | 50.0–68.0 | 19 | archived different | harness, recorded comparator or fixture difference (`seed_country`) |
| `anonfixture-5ee29e15927a46fc49295c1a` | 50.0–68.0 | 19 | archived different | harness, recorded comparator or fixture difference (`seed_country`) |
| `anonfixture-60a5732b5b41e46ac1137990` | 50.0–68.0 | 19 | archived different | harness, recorded comparator or fixture difference (`seed_country`) |
| `anonfixture-d8e8176b448bdea83ed10619` | 50.0–68.0 | 19 | archived different | product, Profile selection needs a controlled inventory capture (`profile_license_limit_winner`) |
| `fixture-418450f2cfca9a7d1a7d` | 51.0–57.0, 59.0–61.0, 63.0–67.0 | 15 | archived different | covered by the saved Developer Administrator permission-inventory fix (`versioned_permission_describe`) |
| `json-6f4f54a99a519d255aa7becf` | 50.0–68.0 | 19 | archived different | harness, recorded comparator or fixture difference (`object_identity_hash`) |
| `json-f40719b6cd7eeb6e0fe4de6f` | 50.0–68.0 | 19 | archived different | harness, recorded comparator or fixture difference (`object_identity_hash`) |
| `loose-0a83691bfce80cc9306407fc` | 50.0–68.0 | 19 | equal after Lead ID comparison | equal after Lead ID comparison (`lead_dml_id_prefix`) |
| `loose-1021c0f8def7c627fc6c5a78` | 50.0–68.0 | 19 | archived different | harness, full native inventory required (`isp_inventory_payload_missing`) |
| `loose-4cb57a104818def4749c7df4` | 50.0–68.0 | 19 | archived different | harness, full native inventory required (`isp_inventory_payload_missing`) |
| `loose-b23898622a5e6eea445354e5` | 50.0–68.0 | 19 | archived different | harness, full native inventory required (`global_describe_inventory_missing`) |
| `loose-b58726a4e7b9110712a6960a` | 56.0 | 1 | archived different | harness, recorded comparator or fixture difference (`createddate_natural_tie`) |
| `loose-c1ba50f0beaa95125eace1d8` | 50.0–68.0 | 19 | archived different | harness, full native inventory required (`global_describe_inventory_missing`) |
| `loose-c4bca2d84d9c91160a0157a7` | 50.0–68.0 | 19 | archived different | harness, full native inventory required (`global_describe_inventory_missing`) |
| `loose-d67b8d39c8c13aa442b82fbc` | 50.0–68.0 | 19 | archived different | harness, recorded comparator or fixture difference (`unordered_profile_grants`) |
| `methodfixture-250d65a675291dbd436fd220` | 50.0–68.0 | 19 | archived different | harness, archived clock validation passed (`clock_week_windows`) |
| `methodfixture-642f5a14d928fb3d26991649` | 50.0–68.0 | 19 | archived different | harness, archived clock validation passed (`clock_week_windows`) |
| `methodfixture-71412fe3f32b04bfd455edbb` | 50.0–68.0 | 19 | archived different | harness, native clock evidence required (`clock_week_windows`) |
| `methodfixture-74d7fa5a0ee6d4a465673ac5` | 50.0–68.0 | 19 | archived different | harness, native clock evidence required (`clock_q11_fixture_dates`) |
| `methodfixture-a55dcf9061d99437fa22bbbb` | 50.0–68.0 | 19 | archived different | harness, native clock evidence required (`clock_week_windows`) |
| `methodfixture-d3c775a6fc9f1975c20040cc` | 50.0–68.0 | 19 | archived different | harness, native clock evidence required (`clock_q11_fixture_dates`) |
| `methodfixture-ef45fcc97c7b110f8b0da4e8` | 50.0–68.0 | 19 | archived different | harness, native clock evidence required (`clock_q11_fixture_dates`) |
| `remaining-1f0907c3d9a1e40c8f5f4192` | 50.0–66.0 | 17 | archived different | covered by the queried DateTime text fix (`queried_custom_datetime_text`) |
| `remaining-25996c30968c295bf5a8c327` | 51.0–68.0 | 18 | archived different | product, Profile selection needs a controlled inventory capture (`profile_license_limit_winner`) |
| `remaining-2b2b976399989258cecc2ff6` | 50.0–68.0 | 19 | archived different | harness, native clock evidence required (`clock_t4_batch`) |
| `remaining-4c8b296dd755497db5457906` | 50.0–68.0 | 19 | archived different | harness, archived clock validation passed (`clock_calendar_row`) |
| `remaining-5abd9ede2bb03b9ac4cc2de5` | 51.0–68.0 | 18 | archived different | product, Profile selection needs a controlled inventory capture (`profile_license_limit_winner`) |
| `remaining-73527184304bbfd9a9f65ba2` | 50.0–68.0 | 19 | archived different | harness, archived clock validation passed (`clock_calendar_row`) |
| `remaining-7b3c2b29239892219eeff752` | 50.0–68.0 | 19 | archived different | harness, native clock evidence required (`clock_t4_update`) |
| `remaining-94bb505c4e5fa6dd491a45d1` | 50.0–68.0 | 19 | archived different | harness, archived clock validation passed (`clock_calendar_row`) |
| `remaining-ad16656de40a71fad395bc1f` | 54.0–68.0 | 15 | archived different | harness, recorded comparator or fixture difference (`seed_site_count`) |
| `remaining-b631df76eb06fb2a3cae90d0` | 50.0–68.0 | 19 | archived different | harness, native clock evidence required (`clock_t4_created_override_statements`) |
| `remaining-dd7a0ff8aa8a375ec05a9c94` | 50.0–68.0 | 19 | archived different | product, Profile selection needs a controlled inventory capture (`profile_small_limit_window`) |
| `remaining-ef6e88e45c2fa4dd257864f8` | 50.0–68.0 | 19 | archived different | harness, native clock evidence required (`clock_t4_created_override_update`) |
| `remaining-f825734f2459b4ac0cd4bd13` | 51.0–68.0 | 18 | archived different | product, Profile selection needs a controlled inventory capture (`profile_small_limit_window`) |
| `remaining-fd6d0587cb5a0da7ee1c014e` | 54.0–68.0 | 15 | archived different | harness, recorded comparator or fixture difference (`seed_site_count`) |

Replay totals 630 different, 19 equal after Lead ID comparison.

## H6 (345 rows)

| Probe | APIs | Rows | Replay | Verdict |
| --- | --- | ---: | --- | --- |
| `anonfixture-3b58efcdb7b4423ea686d416` | 50.0–68.0 | 19 | local harness-error, native setup failed | harness, native capture required |
| `loose-217905f2bdba31979f12ac49` | 50.0–68.0 | 19 | local harness-error, native setup failed | harness, native capture required |
| `loose-7c9073cb3aea705e89b0b10d` | 50.0–68.0 | 19 | local harness-error, native setup failed | harness, native capture required |
| `loose-7f7ff49d64b319901f8c11f8` | 67.0–68.0 | 2 | local harness-error, native setup failed | harness, native capture required |
| `loose-cc6ea85b85e4173fb3d84ea6` | 50.0–68.0 | 19 | local harness-error, native setup failed | harness, native capture required |
| `remaining-041a5aa81bb9f96d4b4a22a9` | 50.0–53.0, 57.0, 59.0–60.0 | 7 | equal | match |
| `remaining-07f7350139a80af8b7ceb851` | 50.0–57.0, 59.0 | 9 | equal | match |
| `remaining-0d8543fa1c4445a7d91d2e94` | 50.0–56.0 | 7 | equal | match |
| `remaining-16433214843146d72fce38f2` | 50.0–56.0 | 7 | equal | match |
| `remaining-24ccef3d173f0e488a5bc283` | 65.0 | 1 | equal | match |
| `remaining-2950b2459ff7a17dfce27734` | 52.0, 55.0 | 2 | equal | match |
| `remaining-2a238f2fa0f1ef58c2e2f80b` | 50.0–58.0, 60.0–68.0 | 18 | equal | match |
| `remaining-381495f285e48b386a28a96d` | 50.0–54.0, 60.0–68.0 | 14 | equal | match |
| `remaining-3df3d266cfe19606a7f49f3d` | 55.0 | 1 | equal | match |
| `remaining-3f7f65a214537d11e5eaee18` | 50.0–58.0, 60.0–68.0 | 18 | equal | match |
| `remaining-43cd28dc27e0b97ebd8a752a` | 51.0 | 1 | equal | match |
| `remaining-4ce28ffbefa6cc29f8133d64` | 51.0, 56.0–57.0, 59.0, 68.0 | 5 | equal | match |
| `remaining-583c0d28d7ccadf801a7601c` | 50.0–51.0, 60.0–68.0 | 11 | equal | match |
| `remaining-6e546438956acc6b63645636` | 50.0–56.0 | 7 | equal | match |
| `remaining-86441404eba9d3cd006e54a6` | 50.0–58.0, 60.0–61.0, 63.0, 67.0–68.0 | 14 | equal | match |
| `remaining-8efd145410f1438a2b4ab786` | 50.0–56.0 | 7 | equal | match |
| `remaining-955744b3f53b3deb243d714f` | 50.0–52.0, 57.0 | 4 | equal | match |
| `remaining-9fd27fbfb7c078e043cf049a` | 50.0–54.0, 60.0–68.0 | 14 | equal | match |
| `remaining-a4e1344a8fbda40f492b3a84` | 50.0–56.0 | 7 | equal | match |
| `remaining-b718c498bcdc7f0870cdbd1d` | 50.0–54.0, 60.0–68.0 | 14 | equal | match |
| `remaining-c6e3dc3b086bc4cf7d53b8f1` | 50.0–52.0 | 3 | equal | match |
| `remaining-c89bfa6ab70216492feb6382` | 50.0–58.0, 60.0, 63.0, 67.0–68.0 | 13 | equal | match |
| `remaining-ca94c72e66cac6034255396d` | 50.0–54.0 | 5 | equal | match |
| `remaining-cb2d752ae536fd75f40949d0` | 50.0–58.0, 60.0, 63.0–68.0 | 16 | equal | match |
| `remaining-cf050f91dca2f97fbbd4d467` | 50.0–57.0, 60.0, 63.0–68.0 | 15 | equal | match |
| `remaining-d38d1c364499395ff49f05f4` | 59.0, 63.0, 66.0–68.0 | 5 | equal | match |
| `remaining-d903563a093c970868ba6f76` | 50.0–54.0 | 5 | equal | match |
| `remaining-d98ccdc913b7626df3c8858d` | 51.0 | 1 | equal | match |
| `remaining-de4b517676a168d04cbe2a03` | 50.0–54.0 | 5 | equal | match |
| `remaining-dec77de9994f8731a3d6af6a` | 66.0–68.0 | 3 | equal | match |
| `remaining-e435ae096489b4c5b3d1fd8a` | 51.0 | 1 | equal | match |
| `remaining-e4ba2273316f282d9fcd33df` | 50.0–57.0, 60.0, 63.0, 67.0–68.0 | 12 | equal | match |
| `remaining-f1aca5cdd3556c35974ee69b` | 66.0–68.0 | 3 | equal | match |
| `remaining-f413c54da2680590b68e7495` | 50.0–55.0 | 6 | equal | match |
| `remaining-ff092ec5a6a34283754df4f0` | 50.0–55.0 | 6 | equal | match |

Replay totals 78 native setup failed, 267 equal.

## U1-rest (357 rows)

| Probe | APIs | Rows | Replay | Verdict |
| --- | --- | ---: | --- | --- |
| `anonfixture-4b5eb5d6ead5db08ec32e5e4` | 50.0–68.0 | 19 | debug transport only | harness, encoded debug pipe |
| `anonfixture-5f4306945de0d9d5d2740e71` | 50.0–58.0 | 9 | component errors match | harness, deployment receipt differs |
| `fixture-2dd6af416cc998839c44` | 50.0–58.0 | 9 | equal | match |
| `fixture-435eb124efe93826159b` | 50.0–58.0 | 9 | equal | match |
| `fixture-6923e22b70d2ef1808a6` | 59.0–68.0 | 10 | equal | match |
| `fixture-97c1e94e0c2e254a0f36` | 50.0 | 1 | component errors match | harness, deployment receipt differs |
| `fixture-9ab61cc3559a3877ca74` | 50.0 | 1 | component errors match | harness, deployment receipt differs |
| `fixture-a6d6208a39fc57a3df92` | 50.0–58.0 | 9 | equal | match |
| `fixture-a6ff622fe6ab69a82432` | 50.0–58.0 | 9 | equal | match |
| `fixture-c8556c371e4e894dd9df` | 65.0 | 1 | equal | match |
| `fixture-f9fc31620e9e8f201ffc` | 50.0–58.0 | 9 | equal | match |
| `floor50-more-refto-filter` | 50.0–68.0 | 19 | incompatible-capture | harness, captured and replayed org shapes differ |
| `loose-0379ca76bf012c2633c775e4` | 50.0–68.0 | 19 | different | product, CPU counter undercounts nonempty inserts |
| `loose-2ab77eed65d6b30ce16320fe` | 56.0–58.0 | 3 | component errors match | harness, deployment receipt differs |
| `loose-3682df7ab37675f624b147bd` | 56.0–58.0 | 3 | component errors match | harness, deployment receipt differs |
| `loose-6f74e0c67033ef815e25969c` | 50.0, 57.0–68.0 | 13 | debug transport only | harness, encoded debug pipe |
| `loose-b4109091a3ac1889034da097` | 50.0–68.0 | 19 | different | product, CPU counter undercounts nonempty inserts |
| `loose-c52e713bad75cb199e68eaa4` | 59.0–60.0, 64.0–65.0, 68.0 | 5 | different | product, callback heap differs alongside CPU readings |
| `loose-c6198eee4b8e2371336f5dad` | 56.0–58.0 | 3 | component errors match | harness, deployment receipt differs |
| `methodfixture-0ed47a8200ebd5e8a6e452b3` | 50.0–58.0 | 9 | equal | match |
| `methodfixture-a34cbd9dd5bbc15bf272e4d4` | 50.0–53.0 | 4 | component errors match | harness, deployment receipt differs |
| `methodfixture-a5a66d6d100fb9cbb4b8c96d` | 50.0–61.0, 63.0–66.0 | 16 | equal | match |
| `methodfixture-cb0d242c013c7c40764bb409` | 50.0–68.0 | 19 | equal | match |
| `remaining-02c66f46d73fd8f0fe2692b6` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-04084a2dbc5fe9001b5a6c0e` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-05efe2c5bfc432972ec47d02` | 50.0–68.0 | 19 | different | harness, native Knowledge category deployment |
| `remaining-0dc90d0ce25137a6bd20a62c` | 50.0–66.0 | 17 | different | harness, generated event UUIDs |
| `remaining-15c0fc158130ce4b08e5e4ee` | 56.0, 65.0 | 2 | different | harness, event Flow deployment context needs confirmation |
| `remaining-335161fcd9531b2cafedf303` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-3f0e7b5a5054cdf6d403a65b` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-639dc355ebe8b71d82ca0a62` | 50.0–63.0 | 14 | component errors match | harness, deployment receipt differs |
| `remaining-67e1500c2d17f9be47e518c4` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-7545174a09b26033c7ae512b` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-8ae7e997520a23ab2d996310` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-905f6dcd4d50e603cbfc98e3` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-9a4a202b2578a3ba0112dfa9` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-9c89ce397814654563a78542` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-a4abfa2f78ac976c54a542ef` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-af74dffee29ac5f6236652e8` | 50.0–68.0 | 19 | different | harness, native Knowledge category deployment |
| `remaining-b3aa7adb4df65f7b1fed073a` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-b58644cda71f43923b431ee1` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-c4195ee7fc6f8d495a96f1db` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-c4b08232ca2bb57da5351eb7` | 50.0 | 1 | equal | match |
| `remaining-c4b08232ca2bb57da5351eb7` | 52.0–54.0, 56.0, 58.0, 62.0, 66.0 | 7 | equal | match |
| `remaining-d0dbe29a859732ec0f24254c` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-d271752d8950329e85e551bf` | 50.0–63.0 | 14 | component errors match | harness, deployment receipt differs |
| `remaining-d835d3aa1a9e03300128df56` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-e084627b68e676f9072589dd` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-e9f595325023806cc794ce90` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-ee6260b98b6da71cfbee40f8` | 67.0–68.0 | 2 | different | harness, native observer bind or fixture grant |
| `remaining-ee9a2b665fd5bbe24b3bc5bb` | 50.0 | 1 | equal | match |
| `remaining-ee9a2b665fd5bbe24b3bc5bb` | 52.0–54.0, 56.0, 58.0, 62.0, 66.0 | 7 | equal | match |

Replay totals 32 debug transport only, 52 matching component error sets with different deployment receipts, 138 other differences, 116 equal, 19 incompatible-capture.

Verdict totals 198 harness, 43 product, 116 match.

**Deployment comparison.** At each row’s source API, all 52 replays matched
Salesforce’s rejected components, full error messages, line and column numbers,
and error multiplicity. Salesforce’s receipts also carry timestamps and
component lifecycle fields. The strict comparison still reports a difference
against Glade’s CLI diagnostic format. Both recordings stop at deployment.

The [compile](../../advisor/oracle/fold11-deployment/native-deploy-compile-both-rejected/keys.tsv)
and [dependency](../../advisor/oracle/fold11-deployment/native-deploy-dependency-both-rejected/keys.tsv)
indexes bind 46 rows to their native receipts. The other six are the
`anonfixture-5f4306945de0d9d5d2740e71` rows at APIs 53.0–58.0 in
`5c5dde830e:grid-retriage-int6/chunks/chunk-00.jsonl`, lines 156–161.

**PE07 deployment version.** Both API 50.0 rows failed before execution when
the replay sent the Flow metadata through Metadata API 50.0. The same staged
sources and sidecars passed deployment with the captured Metadata API 68.0 and
both complete Apex method outcomes matched Salesforce exactly.
The original `PE07_deliver` and `PE07_stop` observations are in
`5c5dde830e:grid-retriage-int6/chunks/chunk-09.jsonl`, line 4683, and
`5c5dde830e:grid-retriage-int6/chunks/chunk-10.jsonl`, line 4976.

**CPU counter undercount.** Across 38 method captures at APIs 50.0–68.0,
Salesforce’s CPU counter advanced on each of the 150 nonempty inserts.
Glade’s counter advanced on zero. The DML counters agree at every step.
Total Salesforce CPU for the sequence ranged from 842 to 1,478 ms. The
undercount is reproducible across both methods, while the size of each
millisecond increment varies across native observations.

The original same-API payloads are at `5c5dde830e` in chunk 01, lines 738–756,
and chunk 02, lines 2004–2022. The probe and version index is
[u1-governor-limits/comparison.tsv](../../advisor/oracle/fold11-heap/u1-governor-limits/comparison.tsv).
The independent DML sequence controls preserve the per-step millisecond
readings at [62.0](../../internal/vm/testdata/conformance/dml_statement_sequence/native/api62/org.tsv),
[67.0](../../internal/vm/testdata/conformance/dml_statement_sequence/native/api67/org.tsv),
and [68.0](../../internal/vm/testdata/conformance/dml_statement_sequence/native/api68/org.tsv).
