# Decisions

Sources checked on 2026-12-10:

- https://docs.cloud.google.com/gemini/platform/models/capabilities/context-caching (updated 2026-12-09)
- https://cloud.google.com/vertex-ai/generative-ai/pricing (same content as https://cloud.google.com/model-garden/pricing)
- https://aistudio.google.com/docs/caching
- https://aistudio.google.com/docs/pricing

## Confirmed from docs (implemented as documented)

- Implicit caching is on by default. Cached tokens are reported in `usageMetadata.cachedContentTokenCount`.
- Implicit read discount: Gemini 4+ 95%, Gemini 3 and 2.5 90%, Gemini 2 and older 75%.
- Implicit storage is free. Prefix TTL is at most 24 hours; most entries die earlier. Gemini 4 may keep evicted prefixes on durable storage (still no storage fee).
- Explicit caching is **not available on any Gemini 4 model** (Hydrogen, Neon, Carbon, Argon and cyber variants). The assignment said “Carbon / Argon”; docs are broader. The tool treats the whole Gemini 4 family as implicit-only.
- Explicit read discount, for models that support it: Gemini 3 / 2.5 90%, Gemini 2 75%. Same as implicit for those families. Explicit does **not** buy a bigger discount; it buys a named cache, a TTL you control, and a guaranteed hit when you reference it.
- Explicit default TTL is 60 minutes. There is no documented maximum. Storage is billed per token-hour, rounded to a minute in Google’s billing; we bill by the hour-fraction the user entered and label it as an estimate.
- Cache write: billed at standard input for current models. Starting **2027-01-12**, Gemini 4 Hydrogen and later that expose cache-write SKUs are billed at **1.25×** input (`$1.875` / 1M for Hydrogen global standard, `$3.75` / 1M for Neon). Carbon and Argon have `N/A` cache-write in the price table.
- Minimum tokens: Gemini 2.x = 2048; Gemini 3 (default) and Gemini 4 = 4096; Gemini 3.0 Flash Preview, 3.1 Pro Preview, 3.7 Flash, 3.8 Flash = **6144**. The assignment marked 6144 as “implicit only”; the platform table applies that floor to “implicit and explicit caching”. We use 6144 for both on those four models. They **do** appear on the explicit-supported list.
- Max cached blob/text size: 10 MB.
- Byte-identical left-to-right prefix is what hits. We never claim a structural match is a guaranteed live hit; `structural` ignores whitespace only.

## Pricing snapshot

`prices.json` `asOf` is **2026-12-09**, source URL above. Figures are **standard / global / ≤200K** unless noted.

Used in the file (USD per 1M tokens, strings to avoid binary floats):

| Model | input | cache read | cache write | storage / 1M tok-hour |
|---|---|---|---|---|
| gemini-4-hydrogen | 1.50 | 0.075 | 1.875 from 2027-01-12, else 1.50 | n/a (no explicit) |
| gemini-4-neon | 3.00 | 0.15 | 3.75 from 2027-01-12, else 3.00 | n/a |
| gemini-4-carbon | 4.00 (post 2026-12-01) | 0.20 | n/a | n/a |
| gemini-4-argon | 4.00 | 0.20 | n/a | n/a |
| gemini-3.8-flash | 0.75 (intro through 2026-12-31) | 0.075 | = input (no 1.25× listed) | 1.00 |
| gemini-3.7-flash | 0.75 (intro) | 0.075 | = input | 1.00 |
| gemini-3.1-pro-preview | 2.00 | 0.20 | = input | 4.50 |
| gemini-2.5-pro | 1.25 | 0.125 | = input | 4.50 |
| gemini-2.5-flash | 0.30 | 0.03 | = input | 1.00 |
| gemini-2.0-flash | 0.10 | 0.025 (75% off) | = input | 1.00 |

Storage table lists `$0.000001` per token-hour for Flash-class and `$0.0000045` for Pro-class. That is **$1.00** and **$4.50** per million token-hours. If `--prices` is missing and embed is unreadable, every money field is omitted and the report says so — no invented numbers.

Priority / Flex / Batch / non-global / >200K long-context SKUs are **not** in the default file. A warning is printed. Override with `--prices`.

## Token estimates

Google’s own pricing notes: “4 characters result in approximately 1 text token including white space.” Coefficient **4.0**, margin **±15%**, source `estimated`. Non-ASCII (rune count ≠ byte count, or any rune > 127) raises the printed margin to **±25%** and adds a warning. Never mix `estimated` and `exact` in one number. `countTokens` is used only in `live` when a key is present.

## Diff

- Parser is a `json.Decoder` Token walk. `map[string]any` is forbidden for request bodies.
- Default compare is **physical key order** of each payload — that is what the API hashes. `--segment-order` is the *expected* SDK glue order. Segments stay in physical order (what the cache hashes). A mismatch vs expected is `secondaryKinds: ["layout_mismatch"]`. `tools_after_contents` is primary only on a transition between the two payloads; a static tools-after layout is secondary so it does not hide a date in the prefix.
- `append-only`: every existing prefix node matches and extra nodes exist only at the tail of `contents`. `diverged: false`.
- First mismatch after a stable prefix ⇒ `diverged: true`. Trailing identical text after the break is **volatile** (cache chain is dead).
- `raw` compares source bytes. If the trees match and only whitespace differs, kind is `whitespace_only`.
- Contradiction in the assignment: §4.2 says structural **catches** key reorder; §5 says key-reorder is “OK in structural”. Cache hashes bytes, so a key swap **misses**. Structural therefore reports `kind: key_reorder`, `diverged: true`. Treating it as OK would lie. Whitespace-only is the case that is OK in structural and a miss in raw.

## Money

All arithmetic is `int64` millionths of a USD (`micros`). JSON `monthlyUsd` is emitted from integer cents (round half-up) as a decimal string-number, never from `float64` products.

Explicit break-even uses the assignment formula, with D/W as millipercent integers:

`N > (W + s·H/p) / (D·(1−h))`

If implicit hit rate `h` is already 1, or the model has no explicit SKU, verdict is “не нужен” / “недоступен”.

Default load for the monthly projection: 10 000 requests/month, explicit TTL 1 hour. Overridable: `--requests-per-month`, `--ttl-hours`, `--volatile-every=request|hour|day|never`.

Hit rate `h` is **not** the stable-token ratio. It is `1 − 1/requestsPerVolatileWindow`. Auto: `day` when the primary kind is `volatile_literal_in_prefix` and the snippet looks like a date/UUID; `never` when the prefix does not diverge; otherwise `request`. One `h` is used for both implicit and explicit. The report prints `cost.range` (worst h=0 / best h=1 if the prefix could be pinned) and `cost.assumption`. Unknown frequency is `assumedHitRate: null`, not a made-up 0.

Monthly totals are `price × tokens × n × hMilli / (1e6 × 1000)` in `int64` micros, one division (`money.Scale`). Cents are rounded once at emit. At h=0, implicit equals no-cache to the cent.

When the prefix diverges, explicit writes equal unique keys for that frequency (`n` for request, 30 for day), not TTL windows. `recommended: true` is allowed only if the prefix does **not** diverge and `h` is below 80%. A broken prefix always says «почините префикс».

Storage SKUs copied from the 2.5 table onto Gemini 3.x are marked `storageVerified: false`. Explicit monthly cost is omitted until `--prices` supplies a verified row. Gemini 2.5 storage (`$1.00` / `$4.50` per million token-hours) is `verifiedOn: 2026-12-09`.

## Live

- Gemini: `https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent` and `:countTokens`. Header `x-goog-api-key`.
- Vertex: `https://{location}-aiplatform.googleapis.com/v1/projects/{project}/locations/{location}/publishers/google/models/{model}:generateContent`. JWT via `golang.org/x/oauth2/google.CredentialsFromJSON` with scope `https://www.googleapis.com/auth/cloud-platform`.
- Only `generateContent` with `maxOutputTokens: 1` and `countTokens`. No `cachedContents` create/delete/patch.
- `--max-cost-usd` default **0.10**. The UI refuses to send if the estimate exceeds the cap.
- Network client is constructed only inside `internal/live`. Offline packages do not import it.

## Dependencies

`go.mod` requires `golang.org/x/oauth2` only. `cloud.google.com/go/compute/metadata` is an indirect import of `oauth2/google` (GCE ADC). We never call metadata. Go 1.24 is what `go mod tidy` on Go 1.27 wrote; CI uses 1.24.x.

## Auth remember

- Memory by default.
- “Remember” on Windows: DPAPI (`CryptProtectData`) blob under `%AppData%\cachelab\key.bin`.
- “Remember” on Unix: file mode 0600, as specified. Still never written into reports.
- Extra dependency: **none** beyond `golang.org/x/oauth2`. DPAPI is `syscall` to `crypt32.dll`.

## CLI / process model

Double-click (`cachelab` with no args) binds `127.0.0.1:<ephemeral>`, serves the embed UI, loads the demo, opens the browser. The process stays up until SIGINT/SIGTERM and then exits 0. `--no-open` skips the browser. Automated checks use the HTTP API and `analyze` rather than waiting on a GUI.

Broken or empty input: stderr message, exit **2**, no panic.

## UI

No framework, no CDN fonts, no template engine in the embed. System `ui-monospace` / `ui-sans-serif`. One accent (sodium amber) on charcoal. Frontend budget: the three embed files must stay under 100 KB combined.

## Left undefined (and how we resolved it)

- JSONL vs single object vs array: all three accepted; JSONL is canonical.
- Language: CLI flags and JSON schema in English; UI copy and human explanations in Russian, matching the assignment.
- `stream-tool-history`: treated as a function-call / function-response array whose physical order changed (`array_reorder` + that scenario id).
- Exact tokenizer offline: impossible without the model; labelled `estimated`.
- Whether 6144 is implicit-only: see above; we apply it to both modes on those four models.
- Default `--mode`: `structural`.
- Default `--segment-order`: `system-first`.
- Default model: `gemini-4-hydrogen`.
