package aeo

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditURLDetectsMissingLLMsTxtAndHTMLNoise(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("User-agent: GPTBot\nDisallow: /\n"))
		case "/llms.txt", "/llms-full.txt":
			http.NotFound(w, r)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><head><title>Legacy Corp</title><style>` + strings.Repeat(".x{color:red}", 80) + `</style></head><body><nav>Menu</nav><main><h1>Legacy Corp</h1><p>Real business content.</p></main></body></html>`))
		}
	}))
	defer srv.Close()

	report, err := AuditURL(srv.URL, srv.Client())
	if err != nil {
		t.Fatalf("AuditURL failed: %v", err)
	}
	if report.HasLLMsTxt {
		t.Fatal("expected HasLLMsTxt=false")
	}
	if len(report.BlockedAIBots) != 1 || report.BlockedAIBots[0] != "GPTBot" {
		t.Fatalf("expected GPTBot blocked, got %v", report.BlockedAIBots)
	}
	if report.ByteSavingsPct <= 50 {
		t.Fatalf("expected >50%% noise reduction, got %.2f%%", report.ByteSavingsPct)
	}
	if report.Score >= 50 {
		t.Fatalf("expected low readiness score (<50), got %d", report.Score)
	}
}

func TestGenerateContextFilesWithBaseURLAndSitemap(t *testing.T) {
	// 1. Local Markdown with BaseURL + H1/summary extraction
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "docs")
	outDir := filepath.Join(tmp, "out")
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "pricing.md"), []byte("# Enterprise Pricing\nFlat one-time licenses for engineering teams.\n"), 0644); err != nil {
		t.Fatal(err)
	}

	err := GenerateContextFilesWithOptions(GenerateOptions{
		SourceDir: srcDir,
		OutputDir: outDir,
		BaseURL:   "https://acme.example.com",
		SiteName:  "Acme Docs",
		SiteDesc:  "Official technical documentation.",
	})
	if err != nil {
		t.Fatalf("GenerateContextFilesWithOptions local failed: %v", err)
	}

	idxBytes, err := os.ReadFile(filepath.Join(outDir, "llms.txt"))
	if err != nil {
		t.Fatal(err)
	}
	idx := string(idxBytes)
	if !strings.Contains(idx, "# Acme Docs") || !strings.Contains(idx, "[Enterprise Pricing](https://acme.example.com/pricing): Flat one-time licenses") {
		t.Fatalf("unexpected llms.txt output:\n%s", idx)
	}

	// 2. Sitemap crawl generation
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sitemap.xml":
			w.Header().Set("Content-Type", "application/xml")
			fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><urlset><url><loc>%s/about</loc></url></urlset>`, srvURL)
		case "/about":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><head><title>About Acme</title><meta name="description" content="Zero-trust software"></head><body><main><h1>About Acme</h1><p>We build Go gateways.</p></main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	sitemapOut := filepath.Join(tmp, "sitemap_out")
	err = GenerateContextFilesWithOptions(GenerateOptions{
		OutputDir:  sitemapOut,
		SitemapURL: srv.URL + "/sitemap.xml",
		MaxPages:   5,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("sitemap generation failed: %v", err)
	}

	smIdx, err := os.ReadFile(filepath.Join(sitemapOut, "llms.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(smIdx), "[About Acme]("+srv.URL+"/about): Zero-trust software") {
		t.Fatalf("unexpected sitemap llms.txt:\n%s", string(smIdx))
	}
}
