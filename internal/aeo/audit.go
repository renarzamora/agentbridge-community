package aeo

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"agentbridge-gateway/internal/markdown"
	"agentbridge-gateway/internal/security"
)

// AuditReport summarizes how ready a website is for AI crawlers (GPTBot, ClaudeBot, PerplexityBot).
type AuditReport struct {
	TargetURL         string          `json:"target_url"`
	StatusCode        int             `json:"status_code"`
	ContentType       string          `json:"content_type"`
	HasLLMsTxt        bool            `json:"has_llms_txt"`
	LLMsTxtURL        string          `json:"llms_txt_url"`
	HasLLMsFullTxt    bool            `json:"has_llms_full_txt"`
	ServesMarkdown    bool            `json:"serves_markdown_to_bots"`
	BlockedAIBots     []string        `json:"blocked_ai_bots"`
	OriginalBytes     int             `json:"original_bytes"`
	CleanMarkdownBytes int            `json:"clean_markdown_bytes"`
	ByteSavingsPct    float64         `json:"byte_savings_percent"`
	EstTokensSaved    int             `json:"est_tokens_saved_per_crawl"`
	Score             int             `json:"aeo_readiness_score"`
	Grade             string          `json:"grade"`
	Recommendations   []string        `json:"recommendations"`
	AuditedAt         string          `json:"audited_at"`
}

// AuditURL probes a public or staging URL as an AI crawler and measures its AEO readiness.
func AuditURL(rawURL string, client *http.Client) (*AuditReport, error) {
	parsed, err := security.ValidateHTTPURL(rawURL)
	if err != nil {
		return nil, err
	}

	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}

	report := &AuditReport{
		TargetURL:     parsed.String(),
		LLMsTxtURL:    originURL(parsed) + "/llms.txt",
		BlockedAIBots: []string{},
		AuditedAt:     time.Now().UTC().Format(time.RFC3339),
	}

	// 1. Fetch target page pretending to be GPTBot requesting Markdown/HTML
	req, err := http.NewRequest(http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; GPTBot/1.0; +https://openai.com/gptbot)")
	req.Header.Set("Accept", "text/markdown, text/plain;q=0.9, text/html;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch target URL: %w", err)
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	resp.Body.Close()
	if readErr != nil {
		return nil, fmt.Errorf("failed to read response body: %w", readErr)
	}

	report.StatusCode = resp.StatusCode
	report.ContentType = resp.Header.Get("Content-Type")
	report.OriginalBytes = len(body)

	ctLower := strings.ToLower(report.ContentType)
	if strings.Contains(ctLower, "text/markdown") || strings.Contains(ctLower, "text/plain") {
		report.ServesMarkdown = true
		report.CleanMarkdownBytes = len(body)
	} else {
		doc, convErr := markdown.ConvertHTML(body, parsed.String())
		if convErr == nil {
			report.CleanMarkdownBytes = doc.MarkdownBytes
			report.ByteSavingsPct = doc.SavingsPercent
			report.EstTokensSaved = doc.EstTokensSaved
		}
	}

	// 2. Check /llms.txt and /llms-full.txt
	origin := originURL(parsed)
	report.HasLLMsTxt = probeTextResource(client, origin+"/llms.txt")
	report.HasLLMsFullTxt = probeTextResource(client, origin+"/llms-full.txt")

	// 3. Inspect /robots.txt for explicit AI crawler blocks
	report.BlockedAIBots = checkRobotsBlockedAIBots(client, origin+"/robots.txt")

	// 4. Compute deterministic AEO Readiness Score (0-100)
	score := 0
	if report.StatusCode >= 200 && report.StatusCode < 300 {
		score += 20
	} else {
		report.Recommendations = append(report.Recommendations, fmt.Sprintf("Endpoint returned HTTP %d to GPTBot; verify WAF/CDN rules.", report.StatusCode))
	}

	if report.HasLLMsTxt {
		score += 30
	} else {
		report.Recommendations = append(report.Recommendations, "Publish /llms.txt (run `agentbridge generate` or deploy AgentBridge Gateway).")
	}

	if report.HasLLMsFullTxt {
		score += 10
	} else {
		report.Recommendations = append(report.Recommendations, "Publish /llms-full.txt for deep RAG ingestion by AI answer engines.")
	}

	if report.ServesMarkdown {
		score += 25
	} else if report.ByteSavingsPct >= 50 {
		report.Recommendations = append(report.Recommendations, fmt.Sprintf("Page serves heavy HTML (%.1f%% noise / ~%d wasted tokens per crawl). Serve clean Markdown to AI bots with AgentBridge Pro.", report.ByteSavingsPct, report.EstTokensSaved))
	} else {
		score += 10
		report.Recommendations = append(report.Recommendations, "Serve native text/markdown to AI bots to maximize citation accuracy.")
	}

	if len(report.BlockedAIBots) == 0 {
		score += 15
	} else {
		report.Recommendations = append(report.Recommendations, fmt.Sprintf("robots.txt blocks AI crawlers (%s). Review policy if you want AI search visibility.", strings.Join(report.BlockedAIBots, ", ")))
	}

	report.Score = score
	switch {
	case score >= 85:
		report.Grade = "A"
	case score >= 70:
		report.Grade = "B"
	case score >= 50:
		report.Grade = "C"
	case score >= 30:
		report.Grade = "D"
	default:
		report.Grade = "F"
	}

	return report, nil
}

// FormatReport renders a concise, executive-readable CLI audit report.
func FormatReport(r *AuditReport) string {
	var sb strings.Builder
	sb.WriteString("=========================================================\n")
	sb.WriteString("  AgentBridge AEO Readiness Audit\n")
	sb.WriteString("=========================================================\n")
	sb.WriteString(fmt.Sprintf("Target URL         : %s\n", r.TargetURL))
	sb.WriteString(fmt.Sprintf("HTTP Status (Bot)  : %d (%s)\n", r.StatusCode, r.ContentType))
	sb.WriteString(fmt.Sprintf("AEO Readiness Score: %d/100 (Grade %s)\n", r.Score, r.Grade))
	sb.WriteString("---------------------------------------------------------\n")
	sb.WriteString(fmt.Sprintf("  /llms.txt        : %s\n", boolLabel(r.HasLLMsTxt)))
	sb.WriteString(fmt.Sprintf("  /llms-full.txt   : %s\n", boolLabel(r.HasLLMsFullTxt)))
	sb.WriteString(fmt.Sprintf("  Markdown for Bots: %s\n", boolLabel(r.ServesMarkdown)))
	if len(r.BlockedAIBots) > 0 {
		sb.WriteString(fmt.Sprintf("  robots.txt Blocks: %s\n", strings.Join(r.BlockedAIBots, ", ")))
	} else {
		sb.WriteString("  robots.txt Blocks: None detected\n")
	}
	sb.WriteString("---------------------------------------------------------\n")
	sb.WriteString(fmt.Sprintf("  Raw Payload Size : %d bytes\n", r.OriginalBytes))
	sb.WriteString(fmt.Sprintf("  Clean Markdown   : %d bytes\n", r.CleanMarkdownBytes))
	sb.WriteString(fmt.Sprintf("  Noise Reduction  : %.1f%% (~%d tokens saved/crawl)\n", r.ByteSavingsPct, r.EstTokensSaved))
	if len(r.Recommendations) > 0 {
		sb.WriteString("---------------------------------------------------------\n")
		sb.WriteString("Recommendations:\n")
		for i, rec := range r.Recommendations {
			sb.WriteString(fmt.Sprintf("  %d. %s\n", i+1, rec))
		}
	}
	sb.WriteString("=========================================================\n")
	return sb.String()
}

func originURL(u *url.URL) string {
	return u.Scheme + "://" + u.Host
}

func probeTextResource(client *http.Client, target string) bool {
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "AgentBridge-Auditor/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") {
		return false
	}
	buf, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return err == nil && len(strings.TrimSpace(string(buf))) > 0
}

func checkRobotsBlockedAIBots(client *http.Client, robotsURL string) []string {
	req, err := http.NewRequest(http.MethodGet, robotsURL, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "AgentBridge-Auditor/1.0")
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return nil
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return nil
	}

	tracked := map[string]string{
		"gptbot":          "GPTBot",
		"claudebot":       "ClaudeBot",
		"perplexitybot":   "PerplexityBot",
		"oai-searchbot":   "OAI-SearchBot",
		"google-extended": "Google-Extended",
	}

	blockedSet := map[string]bool{}
	var currentAgent string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if idx := strings.Index(line, "#"); idx != -1 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "user-agent:") {
			currentAgent = strings.TrimSpace(strings.TrimPrefix(lower, "user-agent:"))
		} else if strings.HasPrefix(lower, "disallow:") {
			val := strings.TrimSpace(strings.TrimPrefix(lower, "disallow:"))
			if val == "/" {
				if displayName, ok := tracked[currentAgent]; ok {
					blockedSet[displayName] = true
				}
			}
		}
	}

	var blocked []string
	for _, name := range []string{"GPTBot", "ClaudeBot", "PerplexityBot", "OAI-SearchBot", "Google-Extended"} {
		if blockedSet[name] {
			blocked = append(blocked, name)
		}
	}
	return blocked
}

func boolLabel(b bool) string {
	if b {
		return "YES"
	}
	return "NO"
}
