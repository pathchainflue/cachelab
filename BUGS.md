# Bugs

## Проход 3 (TTL-записи, новый UI)

| Баг | Статус | Тест |
|---|---|---|
| P0-4 `writes` и хранение не зависят от TTL | fixed | `TestP0_4_TTLWritesAndStorage` |
| M1 `includeSnippets: false` вшито | fixed | `TestIndexStructure`; чекбокс `#include-snippets` |
| M2 два label «ключ API / service account JSON» | fixed | `TestIndexStructure` |
| M3 auth-key не password + «показать» | fixed | `TestIndexStructure`; `#btn-show-key` |

## Проход 2 (вердикт, сниппеты, UI)

| Баг | Статус | Тест |
|---|---|---|
| P0-1(2) `recommended: true` при h=0 и explicit дороже | fixed | `TestP0_1_RequestNotRecommended` |
| P0-2 clip головы/хвоста ломает сниппет и auto-day | fixed | `TestP0_2_AutoDaySnippetAndHit`, `TestClipCentersOnFirstDiff`, `TestLiteralLooksScheduledIgnoresHeadTailClip` |
| P0-3 окупаемость «за TTL» vs нагрузка «за месяц» | fixed | `TestP0_3_HourUnits` |
| U-1 demo заполняет `#payload` | fixed | `docs/manual-qa.md` U-1; `TestIndexPayloadNotPrefilled` |
| U-2 байтовый offset как индекс символа | fixed | `TestU2_CyrillicOffsetChars` |
| U-3 нет volatile-every / ttlHours в UI | fixed | `docs/manual-qa.md` U-3 |
| U-4 два поля «JSON» | fixed | `docs/manual-qa.md` U-4 |
| U-5 один запрос = пустой экран | fixed | `docs/manual-qa.md` U-5 |
| U-6 live estimate только после клика | fixed | `docs/manual-qa.md` U-6 |
| P2 `WantKind` не сравнивается | fixed | `ScenarioRow.verdict` PASS/FAIL; CLI exit 1 |
| P2 `--volatile-every=bogus` молча | fixed | `TestP2_BogusVolatileEvery`, `TestBogusVolatileEvery` |
| P2 `*.exe~` / before-out в git | fixed | `.gitignore`; `git check-ignore -v` |
| P2 `testdata/gen.py` без документации | fixed | README «Для мейнтейнеров» |

## Проход 1

| Баг | Статус | Тест |
|---|---|---|
| P0-1 asymmetric hit rate / always recommend explicit | fixed | `TestP0_1_VolatileExplicitNotRecommended` |
| P0-2 implicit > no-cache from per-request rounding | fixed | `TestP0_2_ImplicitNotMoreExpensiveThanNoCache`, `TestP0_2_PropertyNoCacheGteImplicit` |
| P0-3 scenarios `hit` ignores activation threshold | fixed | `TestScenariosOffline` |
| P0-4 fixtures below cache floor | fixed | `TestFixturesMinTokens`, `TestGolden` |
| P0-5 hit rate = stable token ratio | fixed | `TestP0_5_VolatileEveryDaySaves` |
| P0-6 raw bytes vs segment token basis | fixed | `TestP0_6_SegmentSum`, `TestWhitespaceRaw` |
| P1-1 `tools_after_contents` from static layout | fixed | `TestP1_1_StaticToolsAfterNotPrimary` |
| P1-2 `--segment-order` unused | fixed | `layout_mismatch` in `secondaryKinds` (see DECISIONS.md) |
| P1-3 key insert classified as reorder | fixed | `TestP1_3_KeyInsertNotReorder` |
| P1-4 single request overconfident | fixed | `TestP1_4_SingleRequestInsufficient`, `TestGolden/single` |
| P1-5 `breakEvenRequests: 0` means missing | fixed | field is `*int64`, JSON `null` when unknown |
| P1-6 unverified storage prices billed | fixed | `storageVerified`; 3.x explicit cost omitted |
| P1-7 dead `WriteMultiplier` | fixed | deleted |
| P2 dead `physB` / `names` switch / `Sanitize` | fixed | deleted |
| Property: h=1 → implicit ≈ 5% no-cache | fixed | `TestP0_2_PropertyH1IsFivePercent` |
| Property: diverged explicit writes = n | fixed | `TestP0_DivergedExplicitWritesEqualsN` |
| Secret leak on live report fields | fixed | `TestKeyDoesNotLeakLiveFields` |

Deferred: none that still ship a lying number. UI layout unchanged; JSON gained additive fields only (`assumption`, `range`, `basis`, `secondaryKinds`, `assumedHitRate: null`, `breakEvenRequests: null`, `storageVerified`).
