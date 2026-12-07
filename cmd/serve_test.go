package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGatewayHybridRoutingAndSSRF(t *testing.T) {
	// 1. SSRF Cloud Metadata Wall
	if _, err := NewGatewayHandler("http://169.254.169.254/latest/meta-data/", "./public", "./mcp-config"); err == nil {
		t.Fatal("Expected SSRF block error for 169.254.169.254, got nil")
	}

	// 2. Setup mock legacy upstream and temporary AEO/MCP directories
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Upstream-Host", r.Host)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("HUMAN_LEGACY_BACKEND"))
	}))
	defer upstream.Close()

	tmpDir := t.TempDir()
	pubDir := filepath.Join(tmpDir, "public")
	mcpDir := filepath.Join(tmpDir, "mcp-config")
	if err := os.MkdirAll(pubDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mcpDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pubDir, "llms.txt"), []byte("# AEO Index Payload"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pubDir, "llms-full.txt"), []byte("# AEO Full Payload\nZero-Trust Architecture."), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mcpDir, "mcp-manifest.json"), []byte(`{"version":"2.0","tools":[]}`), 0644); err != nil {
		t.Fatal(err)
	}

	handler, err := NewGatewayHandler(upstream.URL, pubDir, mcpDir)
	if err != nil {
		t.Fatalf("Failed to initialize gateway handler: %v", err)
	}

	// 3. Human request to "/" -> routes to legacy upstream
	reqHuman := httptest.NewRequest(http.MethodGet, "/", nil)
	reqHuman.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Chrome/125.0.0.0")
	recHuman := httptest.NewRecorder()
	handler.ServeHTTP(recHuman, reqHuman)
	if recHuman.Code != http.StatusOK || recHuman.Body.String() != "HUMAN_LEGACY_BACKEND" {
		t.Fatalf("Expected human traffic to hit upstream, got %d: %s", recHuman.Code, recHuman.Body.String())
	}
	if recHuman.Header().Get("X-AgentBridge-Route") != "human-upstream" {
		t.Fatalf("Expected X-AgentBridge-Route=human-upstream, got %s", recHuman.Header().Get("X-AgentBridge-Route"))
	}

	// 4. AI Crawler (GPTBot) to "/" -> serves AEO llms.txt directly
	reqBot := httptest.NewRequest(http.MethodGet, "/", nil)
	reqBot.Header.Set("User-Agent", "Mozilla/5.0 (compatible; GPTBot/1.0; +https://openai.com/gptbot)")
	recBot := httptest.NewRecorder()
	handler.ServeHTTP(recBot, reqBot)
	if recBot.Code != http.StatusOK || !strings.Contains(recBot.Body.String(), "# AEO Index Payload") {
		t.Fatalf("Expected AI bot to receive AEO index payload, got %d: %s", recBot.Code, recBot.Body.String())
	}
	if recBot.Header().Get("X-AgentBridge-Route") != "aeo-bot" {
		t.Fatalf("Expected X-AgentBridge-Route=aeo-bot, got %s", recBot.Header().Get("X-AgentBridge-Route"))
	}

	// 5. Direct MCP manifest fetch
	reqMCP := httptest.NewRequest(http.MethodGet, "/mcp-manifest.json", nil)
	recMCP := httptest.NewRecorder()
	handler.ServeHTTP(recMCP, reqMCP)
	if recMCP.Code != http.StatusOK || !strings.Contains(recMCP.Body.String(), `"version":"2.0"`) {
		t.Fatalf("Expected MCP manifest 200 OK, got %d: %s", recMCP.Code, recMCP.Body.String())
	}

	// 6. Legacy /mcp/call operational check
	callBody := bytes.NewBufferString(`{"name":"get_system_status","arguments":{}}`)
	reqCall := httptest.NewRequest(http.MethodPost, "/mcp/call", callBody)
	recCall := httptest.NewRecorder()
	handler.ServeHTTP(recCall, reqCall)
	if recCall.Code != http.StatusOK || !strings.Contains(recCall.Body.String(), `"status":"operational"`) {
		t.Fatalf("Expected operational status from MCP tool call, got %d: %s", recCall.Code, recCall.Body.String())
	}

	// 7. Prometheus Egress Metrics check
	reqMetrics := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	recMetrics := httptest.NewRecorder()
	handler.ServeHTTP(recMetrics, reqMetrics)
	metricsBody := recMetrics.Body.String()
	if !strings.Contains(metricsBody, `agentbridge_requests_total{traffic="human"} 2`) {
		t.Fatalf("Expected human counter == 2 in metrics, got:\n%s", metricsBody)
	}
	if !strings.Contains(metricsBody, `agentbridge_mcp_calls_total 1`) {
		t.Fatalf("Expected mcp_calls counter == 1 in metrics, got:\n%s", metricsBody)
	}
}
