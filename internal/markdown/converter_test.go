package markdown

import (
	"strings"
	"testing"
)

func TestConvertHTMLStripsNoiseAndPreservesSemantics(t *testing.T) {
	rawHTML := `<!DOCTYPE html>
<html>
<head>
  <title>Enterprise Pricing - Acme</title>
  <meta name="description" content="Transparent B2B plans for engineering teams.">
  <style>.hero { color: red; }</style>
</head>
<body>
  <nav><a href="/home">Home</a><a href="/login">Login</a></nav>
  <div class="cookie-banner">We use cookies to track you.</div>
  <main>
    <h1>Enterprise Pricing</h1>
    <p>Deploy behind your firewall with <strong>zero refactoring</strong>.</p>
    <ul>
      <li>Static Go binary</li>
      <li><a href="/docs/security">Security Docs</a></li>
    </ul>
    <table>
      <tr><th>Plan</th><th>Price</th></tr>
      <tr><td>Pro</td><td>$299</td></tr>
    </table>
    <pre><code>docker run ghcr.io/acme/gateway</code></pre>
  </main>
  <footer>Copyright 2026 Acme</footer>
  <script>console.log("secret tracker");</script>
</body>
</html>`

	doc, err := ConvertHTML([]byte(rawHTML), "https://acme.example.com/pricing")
	if err != nil {
		t.Fatalf("ConvertHTML failed: %v", err)
	}

	if doc.Title != "Enterprise Pricing - Acme" {
		t.Fatalf("unexpected title: %q", doc.Title)
	}
	if doc.Description != "Transparent B2B plans for engineering teams." {
		t.Fatalf("unexpected description: %q", doc.Description)
	}
	if strings.Contains(doc.Markdown, "secret tracker") || strings.Contains(doc.Markdown, "We use cookies") || strings.Contains(doc.Markdown, "Copyright 2026") {
		t.Fatalf("noise leaked into markdown:\n%s", doc.Markdown)
	}
	if !strings.Contains(doc.Markdown, "**zero refactoring**") {
		t.Fatalf("expected bold markdown, got:\n%s", doc.Markdown)
	}
	if !strings.Contains(doc.Markdown, "[Security Docs](https://acme.example.com/docs/security)") {
		t.Fatalf("expected resolved link, got:\n%s", doc.Markdown)
	}
	if !strings.Contains(doc.Markdown, "| Plan | Price |") || !strings.Contains(doc.Markdown, "| Pro | $299 |") {
		t.Fatalf("expected markdown table, got:\n%s", doc.Markdown)
	}
	if !strings.Contains(doc.Markdown, "docker run ghcr.io/acme/gateway") {
		t.Fatalf("expected code block, got:\n%s", doc.Markdown)
	}
	if doc.SavingsPercent <= 0 {
		t.Fatalf("expected positive byte savings, got %.2f%%", doc.SavingsPercent)
	}
}
