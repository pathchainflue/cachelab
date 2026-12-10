# Why `cachedContentTokenCount` is zero: the byte where Gemini and Vertex AI prefix cache dies

**cachelab** is a local offline tool that compares two consecutive `generateContent` JSON bodies, finds the **first differing byte**, and explains why implicit or explicit context caching missed.

- Repository: [github.com/pathchainflue/cachelab](https://github.com/pathchainflue/cachelab)
- Install: [Releases](https://github.com/pathchainflue/cachelab/releases) (static binary, no Go toolchain, no cloud project)

---

## Symptom: logs say the cache is on, the bill says it is not

Typical Gemini API and Vertex AI picture:

- `cachedContentTokenCount: 0` on every request;
- input-token spend does not drop even though the system prompt and tools “did not change”;
- after you turn on **explicit caching**, there is no savings — only write and storage charges;
- on **Gemini 4**, explicit caching is not available, so you are stuck with implicit, and that misses too.

The cache is almost never “off”. The prefix usually **breaks in the middle of the payload**: field order, a space, a date in the system message, a new tool call in history, a UUID in a template.

Search queries this page is written for:

- why is cachedContentTokenCount 0 gemini
- gemini context caching not working
- vertex ai cache hit rate drops
- implicit caching gemini 4 bill unchanged
- explicit caching not worth it vertex ai

---

## A 30-second check with no install

Capture **two back-to-back** full `generateContent` request bodies as JSON or JSONL. Compare them **byte-for-byte** (not “same meaning”).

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

## Implicit vs explicit: explicit is not a discount

| | Implicit | Explicit |
|---|---|---|
| How it turns on | default | API / `cachedContents` |
| Discount on cache **reads** | 75–95% depending on model generation | same as implicit |
| Storage | free | billed (token-hour) |
| TTL | up to ~24 h, not guaranteed | you set it |
| Gemini 4 (Hydrogen, Neon, …) | yes | **no** |

The read discount is the same. Explicit buys **determinism**: a named cache, a TTL you control, a guaranteed hit when you reference the resource. If implicit already hits, explicit **raises** the bill. If a date in the system prompt breaks the prefix, explicit will make you **rewrite the cache** over and over.

Simplified formula that cachelab prints:

```text
explicit is worth it if  D · N · (1 − h)  >  W + s·H/p
```

`h` is the implicit hit rate; `W` and storage are explicit costs; `D` and `N` are your traffic. One request does not prove a stable `h`; the tool labels those cases `insufficient_data`.

---

## Common prefix breaks (real bug classes)

### 1. System message is not first in serialization

Some SDKs and proxies emit `messages` before `system` / `tools`. To the API that is a **different prefix**. The cache misses on every call even though the system text is “the same”.

### 2. An agent reminder on every turn

Inserting one extra line in the middle of `contents` zeros the shared prefix for every token after it. In logs this looks like “cache enabled, 3% hit rate”.

### 3. Date or UUID in the system prompt

`Today's date is 2026-12-10` is a classic volatile literal. Without a stable prefix you pay full input again. cachelab flags those fragments and computes worst/best using `--volatile-every request|hour|day`.

### 4. Whitespace and key order

cachelab `--mode structural` ignores insignificant whitespace; **Gemini’s cache does not**. For production always check `raw`.

### 5. Gemini 4 is implicit-only

If you migrated to Gemini 4 expecting explicit `cachedContents`, they are not there. Fix the prefix for implicit instead of buying something the API does not offer.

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

**Search phrases:** why is cachedContentTokenCount 0 · gemini context caching not working · vertex ai cache hit rate drops · implicit caching gemini 4 bill unchanged · explicit caching not a discount · date in system prompt kills cache · tools after contents cache miss · key reorder json prefix cache
