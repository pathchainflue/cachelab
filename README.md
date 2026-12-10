# cachelab

**Paste your JSON requests and see the byte where your Gemini cache dies.**

![cachelab: English UI showing a date in the system prompt breaking the prefix cache](docs/screens/hero-en-1280x800.png)

Local diagnostics for **implicit and explicit context caching** in Gemini and Vertex AI. Works on **already captured** JSON requests: no app-code changes, no required API key, any language. One static binary, no telemetry, nothing written to your GCP project.

**Guide:** [Why is cachedContentTokenCount 0?](docs/why-gemini-cache-misses.md) · **Security:** [SECURITY.md](SECURITY.md)

People land here from these questions — each one is a section in the guide:

- [Why is cachedContentTokenCount 0?](docs/why-gemini-cache-misses.md#why-is-cachedcontenttokencount-0)
- [Cache hit rate drops after one system message](docs/why-gemini-cache-misses.md#cache-hit-rate-drops-after-one-system-message)
- [How much does a date in the system prompt cost?](docs/why-gemini-cache-misses.md#how-much-does-a-date-in-the-system-prompt-cost)
- [Gemini 4: implicit caching is on by default. Why is my bill unchanged?](docs/why-gemini-cache-misses.md#gemini-4-implicit-caching-is-on-by-default-why-is-my-bill-unchanged)
- [Why explicit caching is not a discount](docs/why-gemini-cache-misses.md#why-explicit-caching-is-not-a-discount)

## Implicit vs explicit

| | Implicit | Explicit |
|---|---|---|
| Enabled | default in all projects | opt-in via API |
| Read discount | Gemini 4+: 95%, Gemini 3 and 2.5: 90%, Gemini 2 and older: 75% | same as implicit for models that have explicit |
| Storage | free | billed per token-hour |
| Writes | billed as normal input | 1.0× (from 2027-01-12, Gemini 4 Hydrogen/Neon — 1.25×) |
| Lifetime | up to 24 h, often less | TTL you set, default 60 minutes, no maximum |
| Availability | all supported models | **not on Gemini 4** (Hydrogen, Neon, Carbon, Argon) |

Numbers checked against the [caching docs](https://docs.cloud.google.com/gemini/platform/models/capabilities/context-caching) and [pricing](https://cloud.google.com/vertex-ai/generative-ai/pricing) on 2026-12-09. If the prices inside the binary are older than 90 days, the report says so.

## Why explicit caching is not a discount

The *read* discount is the same. Explicit buys **determinism**: a named cache, a TTL you control, a guaranteed hit when you reference the resource. You pay for writes and storage.

Formula the tool prints:

```
explicit is worth it if  D · N · (1 − h)  >  W + s·H/p
```

If implicit already hits, explicit hurts you. If a date in the system prompt breaks the prefix, explicit will not save you — you will rewrite the cache every day.

## Key safety

- The key lives in process memory. “Remember” is a `0600` file (Unix) or a DPAPI blob (Windows). Never plaintext on disk on Windows.
- The key does not appear in logs, HTML, JSON, or Markdown. A test checks this.
- The default report has no prompt text, only paths, offsets, and short snippets. `--include-snippets` includes texts and puts a warning in the header.
- Offline (`cachelab`, `analyze`, `scenarios --offline`) does not create an HTTP client. Live talks only to `generativelanguage.googleapis.com` and `*.aiplatform.googleapis.com`.
- The tool does not create, change, or delete `cachedContents` in your project.

## Install

**Windows (amd64)** is available now: download `cachelab_0.1.0_windows_amd64.zip` from [GitHub Releases](https://github.com/pathchainflue/cachelab/releases), unzip, and put `cachelab.exe` on PATH.

**macOS and Linux builds are in development.** Native binaries for those platforms are coming; this repo is the source of truth while those packages are unfinished. You can already compile from source on macOS/Linux with Go (`CGO_ENABLED=0 go build -o cachelab .`).

```
# winget (when the package is published)
winget install cachelab

# brew (when the tap is published)
brew install cachelab

# docker — optional, not required
docker build -t cachelab .
docker run --rm -p 127.0.0.1:0:0 cachelab --no-open
```

Build from source:

```
CGO_ENABLED=0 go build -o cachelab .
```

## Usage

```
cachelab                                  # browser demo, offline
cachelab analyze req.jsonl
cachelab analyze req.jsonl --json
cachelab scenarios --offline
cachelab live --key-env GEMINI_API_KEY --model gemini-4-hydrogen req.jsonl
cachelab live --sa creds.json --project p --location global req.jsonl
```

Shared flags: `--mode structural|raw`, `--segment-order system-first|contents-first|tools-last`, `--prices file.json`, `--out report.html`, `--max-cost-usd`, `--no-open`, `--include-snippets`, `--volatile-every request|hour|day|never`.

## What the tool does not know

- Offline tokens are a “4 characters ≈ 1 token” estimate, ±15% (non-ASCII ±25%). This is not `countTokens`.
- How often a volatile literal (date, UUID) changes is not visible from two requests. Without `--volatile-every` the tool uses `day` only if the literal looks like a date/UUID, otherwise `request`, and writes that in `cost.assumption`. Worst/best sit next to it. If frequency is unknown — `h: null`, not a plausible zero.
- Explicit storage prices for Gemini 3.x are not confirmed in the public table as of 2026-12-09 (`storageVerified: false`). The `explicit` scenario is **not computed** in that case — you get “pass `--prices`”, not a zero.
- One request does not prove prefix stability (`kind: insufficient_data`).
- `structural` ignores whitespace; Gemini’s cache does not. For bytes use `--mode raw`.

Drop a JSONL of two consecutive `generateContent` bodies into the window. The segment strip shows where the prefix is still green and from which byte everything is red.

## For maintainers

Fixtures `testdata/*.jsonl` (except `below-minimum` and `tiny/`) are generated by `testdata/gen.py`. Python 3 is required:

```
python testdata/gen.py
```

That is not a binary dependency: users do not need Python. Golden snapshots update with:

```
go test ./internal/analyze -update
```

## License

MIT. See `DECISIONS.md` for disagreements with the docs and for cases where the tool deliberately refuses to guess.

---

## Tags

`gemini` · `vertex-ai` · `google-gemini` · `gemini-api` · `gemini-4` · `context-caching` · `prompt-caching` · `implicit-caching` · `explicit-caching` · `prefix-cache` · `cache-miss` · `cachedContentTokenCount` · `cache-hit-rate` · `system-prompt` · `llm-cost` · `token-cost` · `llmops` · `ai-observability` · `generative-ai` · `google-cloud` · `golang` · `cli`

**Find us with:** Why is cachedContentTokenCount 0? · Cache hit rate drops after one system message · How much does a date in the system prompt cost? · Gemini 4: implicit caching is on by default. Why is my bill unchanged? · Why explicit caching is not a discount
