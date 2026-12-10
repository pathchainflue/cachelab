# Why is cachedContentTokenCount 0?

**cachelab** is a local offline tool that compares two consecutive `generateContent` JSON bodies, finds the **first differing byte**, and explains why implicit or explicit context caching missed.

- Repository: [github.com/pathchainflue/cachelab](https://github.com/pathchainflue/cachelab)
- Install: [Releases](https://github.com/pathchainflue/cachelab/releases) (static binary, no Go toolchain, no cloud project)

If usage logs show a cache and the invoice does not, start here. This page answers the five searches people actually type: why is cachedContentTokenCount 0, why cache hit rate drops after one system message, how much a date in the system prompt costs, why a Gemini 4 bill stays flat when implicit caching is on by default, and why explicit caching is not a discount.

---

## Why is cachedContentTokenCount 0?

`usageMetadata.cachedContentTokenCount` is 0 when the **left-to-right byte prefix** of this request does not match a prefix the API still holds. The feature is usually on. The payload changed.

Typical Gemini API and Vertex AI picture:

- `cachedContentTokenCount: 0` on every request;
- input-token spend does not drop even though the system prompt and tools “did not change”;
- after you turn on **explicit caching**, there is no savings — only write and storage charges;
- on **Gemini 4**, explicit caching is not available, so you are stuck with implicit, and that misses too.

The prefix usually **breaks in the middle of the payload**: field order, a space, a date in the system message, a new tool call in history, a UUID in a template.

A 30-second check with no install: capture **two back-to-back** full `generateContent` bodies as JSON or JSONL. Compare them **byte-for-byte** (not “same meaning”).

1. If the first mismatch is **inside `contents[i]`**, the **conversation history** is killing the cache (a new message, a changed tool result, a different message order).
2. If the mismatch is **before `contents`**, look at `systemInstruction`, `tools`, JSON key order, and whitespace.
3. If the system prompt contains **today’s date, time, a UUID, or a session id**, the prefix changes every request or every hour. An implicit TTL of up to 24 hours will not give you a stable hit.

cachelab automates the same check: a colored segment strip, offsets in bytes and characters, and an implicit vs explicit cost estimate with explicit assumptions.

```text
cachelab analyze requests.jsonl
cachelab analyze requests.jsonl --mode raw --json
```

`--mode raw` matters: Gemini caches **raw bytes**, not “structurally equivalent” JSON.

---

## Cache hit rate drops after one system message

One extra system (or “reminder”) message is enough. Implicit and explicit caches are a **shared prefix**. Insert a line in the middle of `contents` and every token after that line is a miss, even if the original system prompt is byte-identical.

In logs this looks like “cache enabled, 3% hit rate” after a product change as small as:

- an agent reminder appended on every turn;
- a second `systemInstruction` / leading `contents` message with the current time;
- a tool result or function call spliced into history;
- SDK serialization that emits `messages` before `system` / `tools`.

If cache hit rate drops after one system message, the first differing byte is almost always **inside or just after that new message**, not in the model settings. cachelab paints that offset on the segment strip so you stop guessing which field “feels” unstable.

Some SDKs and proxies emit `messages` before `system` / `tools`. To the API that is a **different prefix**. The cache misses on every call even though the system text is “the same”.

---

## How much does a date in the system prompt cost?

`Today's date is 2026-12-10` is a classic volatile literal. How much it costs depends on **how often the literal changes**, not on how long the rest of the prompt is.

| How often the date (or UUID) changes | What you pay |
|---|---|
| Every request | Full input, every time. `cachedContentTokenCount` stays 0. Implicit TTL does not help. |
| Every hour | First request in the hour is a miss; later ones can hit until the prefix moves again. |
| Once a day | You rewrite the cached prefix at midnight (or whenever the clock string flips). The rest of the day can hit — **if nothing else in the prefix moves**. |

Without a stable prefix you pay full input again. cachelab flags date, time, and UUID fragments and computes worst/best using `--volatile-every request|hour|day`. Two captured requests cannot see the clock; the report writes that assumption next to the dollar range instead of inventing a hit rate.

A date in the system prompt also poisons **explicit** caches: you pay to rewrite `cachedContents` each time the string changes, then storage on top. Fix the prompt (put the date in the user turn, or a non-cached field) before you buy a named cache.

---

## Gemini 4: implicit caching is on by default. Why is my bill unchanged?

On Gemini 4 (Hydrogen, Neon, Carbon, Argon and the cyber variants) **implicit caching is on by default**. There is no explicit `cachedContents` API. Cached tokens, when they hit, show up as `cachedContentTokenCount` and are billed at the cache-read SKU (about 95% off input on Gemini 4+).

If implicit caching is on by default and the bill is unchanged, the cache is not being read. The usual causes are the same prefix breaks as on Gemini 2.5 / 3:

- a volatile date or id in the system prompt;
- cache hit rate drops after one system message;
- JSON key order or whitespace;
- history that grows or reshuffles every turn;
- payloads under the model’s minimum cache size (4096 tokens on Gemini 4).

Migrating to Gemini 4 does not create a discount by itself. It only discounts **cache reads**. Zero cached tokens means you still pay full input. If you migrated expecting explicit `cachedContents`, they are not there — fix the prefix for implicit instead of buying something the API does not offer.

---

## Why explicit caching is not a discount

The read discount is the same. Explicit buys **determinism**: a named cache, a TTL you control, a guaranteed hit when you reference the resource. If implicit already hits, explicit **raises** the bill. If a date in the system prompt breaks the prefix, explicit will make you **rewrite the cache** over and over.

| | Implicit | Explicit |
|---|---|---|
| How it turns on | default | API / `cachedContents` |
| Discount on cache **reads** | 75–95% depending on model generation | same as implicit |
| Storage | free | billed (token-hour) |
| TTL | up to ~24 h, not guaranteed | you set it |
| Gemini 4 (Hydrogen, Neon, …) | yes | **no** |

Simplified formula that cachelab prints:

```text
explicit is worth it if  D · N · (1 − h)  >  W + s·H/p
```

`h` is the implicit hit rate; `W` and storage are explicit costs; `D` and `N` are your traffic. One request does not prove a stable `h`; the tool labels those cases `insufficient_data`.

---

## Other prefix breaks

### Whitespace and key order

cachelab `--mode structural` ignores insignificant whitespace; **Gemini’s cache does not**. For production always check `raw`.

### Tools after contents, keys reordered

A proxy that serializes `tools` after `contents`, or reorders JSON keys between two “identical” requests, starts a new prefix at byte 0. Compare raw bodies, not pretty-printed dumps.

---

## Security for corporate use

- API keys **do not appear** in HTML / JSON / Markdown reports (covered by tests).
- Offline modes **do not open** an HTTP client.
- Live talks only to `generativelanguage.googleapis.com` and `*.aiplatform.googleapis.com`.
- The tool **does not create or delete** `cachedContents` in your GCP project — it only diagnoses captured payloads.

Details: [SECURITY.md](../SECURITY.md) in the repository root.

---

## What cachelab deliberately does not promise

- Offline token estimate: ~4 characters per token, ±15% (non-ASCII ±25%). This is not `countTokens`.
- Explicit storage prices for some Gemini 3.x models may be unverified in the public table — the report flags that instead of inventing a number.
- A JSONL of two requests does not prove a long-term hit rate.

Honest limits in the README are part of trust. The tool will not print “90% savings” when the data is not there.

---

## Quick start

```text
# browser demo, offline
cachelab

# two requests in JSONL
cachelab analyze my-requests.jsonl --out report.html

# live against the API (optional)
cachelab live --key-env GEMINI_API_KEY --model gemini-2.5-flash my-requests.jsonl
```

Download the **Windows** binary from [Releases](https://github.com/pathchainflue/cachelab/releases). **macOS and Linux builds are in development**; until those packages ship, build from source with Go.

---

## Related

- [Google docs: context caching](https://cloud.google.com/vertex-ai/generative-ai/docs/context-cache/context-cache-overview)
- [Vertex AI pricing](https://cloud.google.com/vertex-ai/generative-ai/pricing)
- Source and CI: [pathchainflue/cachelab](https://github.com/pathchainflue/cachelab)

*Updated 2026-12-10. Recheck discount rates and explicit availability against current Google docs — cachelab embeds prices in `prices.json` and warns if they are older than 90 days.*

---

## Tags

`gemini` · `vertex-ai` · `google-gemini` · `gemini-api` · `gemini-4` · `context-caching` · `prompt-caching` · `implicit-caching` · `explicit-caching` · `prefix-cache` · `cache-miss` · `cachedContentTokenCount` · `cache-hit-rate` · `system-prompt` · `volatile-prefix` · `llm-cost` · `token-cost` · `llmops` · `ai-observability` · `generative-ai` · `google-cloud` · `vertex-ai-pricing` · `golang` · `cli` · `offline-diagnostics`

**Search phrases:** Why is cachedContentTokenCount 0? · Cache hit rate drops after one system message · How much does a date in the system prompt cost? · Gemini 4: implicit caching is on by default. Why is my bill unchanged? · Why explicit caching is not a discount
