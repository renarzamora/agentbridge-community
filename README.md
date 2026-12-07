# AgentBridge Community — AI Crawler Auditor, `llms.txt` Generator & Gateway

Make any website readable by **ChatGPT (`GPTBot`), Claude (`ClaudeBot`), and Perplexity (`PerplexityBot`)** in 30 seconds — **zero dependencies, ~7 MB static Go binary, MIT licensed.**

---

## Try It in 30 Seconds

### 1. Audit any website's AI crawler readiness
See your `AEO Readiness Score (0–100)`, verify `/llms.txt`, detect `/robots.txt` AI blocks, and calculate how many tokens your HTML wastes per crawl:

```bash
# With Go installed:
go run . audit https://example.com

# Or with Docker (zero local toolchain required):
docker build -t agentbridge .
docker run --rm agentbridge audit https://example.com
```

Need CI/CD output? Add `--json`:
```bash
agentbridge audit https://example.com --json
```

### 2. Generate spec-compliant `llms.txt` & `llms-full.txt`
From local Markdown docs:
```bash
agentbridge generate \
  --source ./docs \
  --output ./public \
  --base-url https://example.com \
  --site-name "Acme Docs" \
  --site-desc "Official technical documentation."
```

Or crawl any legacy website's `sitemap.xml` (WordPress, Java, .NET, Next.js — no local Markdown needed):
```bash
agentbridge generate \
  --sitemap https://example.com/sitemap.xml \
  --max-pages 25 \
  --output ./public
```

### 3. Serve `/llms.txt` in front of a legacy backend (Zero Code Refactoring)
```bash
TARGET_URL=https://example.com PORT=8080 agentbridge serve
```

---

## Community vs. Pro & Enterprise

AgentBridge Community gives you the full CLI auditor, `llms.txt` generator, and basic reverse proxy **free forever**. When you are ready for full production traffic transformation, crawler governance, MCP integration, and real-time AI telemetry — with **one-time pricing and zero SaaS tax** — upgrade to Pro or Enterprise:

| Capability | Community (Free / MIT) | Pro ($299 one-time) | Enterprise ($1,495 one-time) |
| :--- | :---: | :---: | :---: |
| `agentbridge audit <url>` + JSON CI output | Yes | Yes | Yes |
| `agentbridge generate` (Markdown + `sitemap.xml`) | Yes | Yes | Yes |
| Static `/llms.txt` & `/llms-full.txt` basic proxy | Yes | Yes | Yes |
| **Dynamic HTML → Markdown on every route** + TTL/ETag cache | — | **Yes** | **Yes** |
| **Declarative `agentbridge.yaml` policy engine** (per-bot & per-path rules) | — | **Yes** | **Yes** |
| **Real MCP JSON-RPC 2.0 server (`POST /mcp`)** + YAML REST tools | — | **Yes** | **Yes** |
| **Embedded Zero-LFI Control Plane UI** (`/_agentbridge/ui`) + per-bot Prometheus metrics | — | **Yes** | **Yes** |
| Private GitHub Repo access + ZIP + SHA256 multi-arch binaries | — | **Yes** (1 Org) | **Yes** (Multi-domain / Agency / Commercial) |

**Get Pro ($299) or Enterprise ($1,495) — One-Time License, Full Go Source Code, Private GitHub Repo Access:**
https://plantaiaadvisory.com/products/agentbridge-gateway
