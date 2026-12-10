# Security policy

## What cachelab does with secrets

- API keys and service account JSON exist only in process memory for **live** mode.
- Optional "remember key" stores credentials as file mode `0600` (Unix) or a DPAPI-encrypted blob (Windows). Plaintext keys are never written to disk on Windows.
- Keys and private key material must not appear in logs, HTML, JSON, or Markdown reports. Automated tests enforce this for report output.

## Network

- Offline commands (`cachelab`, `analyze`, `scenarios --offline`) do not open outbound HTTP connections.
- **Live** mode contacts only `generativelanguage.googleapis.com` and `*.aiplatform.googleapis.com`.
- There is no telemetry, analytics, or third-party phone-home in the binary.

## Your cloud project

- cachelab does not create, update, or delete `cachedContents` or other Vertex/Gemini resources in your project. It reads payloads you provide locally (or responses in live mode) and produces diagnostics.

## Reporting vulnerabilities

Open a [GitHub issue](https://github.com/pathchainflue/cachelab/issues) with reproduction steps. Do not paste production API keys or service account JSON into public issues.