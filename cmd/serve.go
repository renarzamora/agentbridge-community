package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/spf13/cobra"
)

var aiBotSignatures = []string{
	"gptbot",
	"chatgpt-user",
	"oai-searchbot",
	"claudebot",
	"claude-web",
	"anthropic-ai",
	"perplexitybot",
	"google-extended",
	"amazonbot",
	"applebot-extended",
	"bytespider",
	"ccbot",
}

// GatewayMetrics holds zero-PII atomic counters and bounded maps for Prometheus and dashboard telemetry.
type GatewayMetrics struct {
	HumanRequests     atomic.Uint64
	AIBotRequests     atomic.Uint64
	BlockedRequests   atomic.Uint64
	LLMsTxtServed     atomic.Uint64
	LLMsFullServed    atomic.Uint64
	MarkdownServed    atomic.Uint64
	BytesSaved        atomic.Uint64
	MCPManifestServed atomic.Uint64
	MCPToolCalls      atomic.Uint64

	mu       sync.RWMutex
	bots     map[string]uint64
	topPaths map[string]uint64
}

func newGatewayMetrics() *GatewayMetrics {
	return &GatewayMetrics{
		bots:     make(map[string]uint64),
		topPaths: make(map[string]uint64),
	}
}

func (m *GatewayMetrics) recordBotHit(botName, path string) {
	m.AIBotRequests.Add(1)
	m.mu.Lock()
	defer m.mu.Unlock()
	if botName != "" {
		m.bots[botName]++
	}
	// Bounded map (max 200 distinct paths) to prevent memory-exhaustion DoS via random URLs
	if _, exists := m.topPaths[path]; exists || len(m.topPaths) < 200 {
		m.topPaths[path]++
	}
}

func (m *GatewayMetrics) snapshotMaps() (map[string]uint64, map[string]uint64) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	bCopy := make(map[string]uint64, len(m.bots))
	for k, v := range m.bots {
		bCopy[k] = v
	}
	pCopy := make(map[string]uint64, len(m.topPaths))
	for k, v := range m.topPaths {
		pCopy[k] = v
	}
	return bCopy, pCopy
}

// IdentifyAIBot returns the normalized bot signature if the User-Agent belongs to an AI crawler.
func IdentifyAIBot(ua string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(ua))
	if lower == "" {
		return "", false
	}
	for _, sig := range aiBotSignatures {
		if strings.Contains(lower, sig) {
			return sig, true
		}
	}
	return "", false
}

// IsAIBotUserAgent classifies whether an HTTP User-Agent belongs to an AI crawler/agent.
func IsAIBotUserAgent(ua string) bool {
	_, ok := IdentifyAIBot(ua)
	return ok
}

func serveSafeFile(w http.ResponseWriter, filePath string, contentType string) error {
	info, err := os.Lstat(filePath)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
		return fmt.Errorf("unsafe or non-regular file blocked: %s", filePath)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

type mcpCallRequest struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

func registerCommonRoutes(
	mux *http.ServeMux,
	target *url.URL,
	upstreamClient *http.Client,
	publicDir string,
	mcpDir string,
	metrics *GatewayMetrics,
	extraMetricsFn func(*strings.Builder),
) {
	// Active Readiness Probe
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		probeReq, err := http.NewRequestWithContext(ctx, http.MethodHead, target.String(), nil)
		if err != nil {
			http.Error(w, "Upstream probe formulation failed", http.StatusServiceUnavailable)
			return
		}

		resp, err := upstreamClient.Do(probeReq)
		if err != nil {
			http.Error(w, "Upstream target unreachable or network failure", http.StatusServiceUnavailable)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode >= 500 {
			http.Error(w, "Upstream target unhealthy", http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK: Gateway operational and upstream reachable"))
	})

	// Prometheus Zero-PII Egress Telemetry Endpoint
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

		var sb strings.Builder
		sb.WriteString("# HELP agentbridge_requests_total Total HTTP requests processed by traffic class.\n")
		sb.WriteString("# TYPE agentbridge_requests_total counter\n")
		fmt.Fprintf(&sb, "agentbridge_requests_total{traffic=\"human\"} %d\n", metrics.HumanRequests.Load())
		fmt.Fprintf(&sb, "agentbridge_requests_total{traffic=\"ai_bot\"} %d\n", metrics.AIBotRequests.Load())
		fmt.Fprintf(&sb, "agentbridge_requests_total{traffic=\"blocked\"} %d\n", metrics.BlockedRequests.Load())
		sb.WriteString("# HELP agentbridge_aeo_payloads_served_total Total AEO/MCP artifacts served.\n")
		sb.WriteString("# TYPE agentbridge_aeo_payloads_served_total counter\n")
		fmt.Fprintf(&sb, "agentbridge_aeo_payloads_served_total{artifact=\"llms.txt\"} %d\n", metrics.LLMsTxtServed.Load())
		fmt.Fprintf(&sb, "agentbridge_aeo_payloads_served_total{artifact=\"llms-full.txt\"} %d\n", metrics.LLMsFullServed.Load())
		fmt.Fprintf(&sb, "agentbridge_aeo_payloads_served_total{artifact=\"markdown\"} %d\n", metrics.MarkdownServed.Load())
		fmt.Fprintf(&sb, "agentbridge_aeo_payloads_served_total{artifact=\"mcp-manifest.json\"} %d\n", metrics.MCPManifestServed.Load())
		sb.WriteString("# HELP agentbridge_markdown_bytes_saved_total Total HTML noise bytes stripped for AI crawlers.\n")
		sb.WriteString("# TYPE agentbridge_markdown_bytes_saved_total counter\n")
		fmt.Fprintf(&sb, "agentbridge_markdown_bytes_saved_total %d\n", metrics.BytesSaved.Load())
		sb.WriteString("# HELP agentbridge_mcp_calls_total Total MCP tool invocations.\n")
		sb.WriteString("# TYPE agentbridge_mcp_calls_total counter\n")
		fmt.Fprintf(&sb, "agentbridge_mcp_calls_total %d\n", metrics.MCPToolCalls.Load())

		if extraMetricsFn != nil {
			extraMetricsFn(&sb)
		}

		bots, _ := metrics.snapshotMaps()
		if len(bots) > 0 {
			keys := make([]string, 0, len(bots))
			for k := range bots {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			sb.WriteString("# HELP agentbridge_bot_requests_total Requests broken down by AI crawler signature.\n")
			sb.WriteString("# TYPE agentbridge_bot_requests_total counter\n")
			for _, k := range keys {
				fmt.Fprintf(&sb, "agentbridge_bot_requests_total{bot=%q} %d\n", k, bots[k])
			}
		}

		_, _ = w.Write([]byte(sb.String()))
	})

	// Static AEO & MCP Endpoints
	mux.HandleFunc("/llms.txt", func(w http.ResponseWriter, r *http.Request) {
		if bot, ok := IdentifyAIBot(r.UserAgent()); ok {
			metrics.recordBotHit(bot, r.URL.Path)
		} else {
			metrics.HumanRequests.Add(1)
		}
		w.Header().Set("X-AgentBridge-Route", "aeo-static")
		if err := serveSafeFile(w, filepath.Join(publicDir, "llms.txt"), "text/plain; charset=utf-8"); err != nil {
			http.Error(w, "AEO index payload not found", http.StatusNotFound)
			return
		}
		metrics.LLMsTxtServed.Add(1)
	})

	mux.HandleFunc("/llms-full.txt", func(w http.ResponseWriter, r *http.Request) {
		if bot, ok := IdentifyAIBot(r.UserAgent()); ok {
			metrics.recordBotHit(bot, r.URL.Path)
		} else {
			metrics.HumanRequests.Add(1)
		}
		w.Header().Set("X-AgentBridge-Route", "aeo-static")
		if err := serveSafeFile(w, filepath.Join(publicDir, "llms-full.txt"), "text/plain; charset=utf-8"); err != nil {
			http.Error(w, "AEO comprehensive payload not found", http.StatusNotFound)
			return
		}
		metrics.LLMsFullServed.Add(1)
	})

	mux.HandleFunc("/mcp-manifest.json", func(w http.ResponseWriter, r *http.Request) {
		if bot, ok := IdentifyAIBot(r.UserAgent()); ok {
			metrics.recordBotHit(bot, r.URL.Path)
		} else {
			metrics.HumanRequests.Add(1)
		}
		w.Header().Set("X-AgentBridge-Route", "mcp-manifest")
		primaryPath := filepath.Join(publicDir, "mcp-manifest.json")
		fallbackPath := filepath.Join(mcpDir, "mcp-manifest.json")
		if err := serveSafeFile(w, primaryPath, "application/json; charset=utf-8"); err != nil {
			if errFallback := serveSafeFile(w, fallbackPath, "application/json; charset=utf-8"); errFallback != nil {
				http.Error(w, "MCP manifest not found", http.StatusNotFound)
				return
			}
		}
		metrics.MCPManifestServed.Add(1)
	})

	// Legacy Read-Only REST MCP Tool Bridge (real operational probe only — zero hardcoded mocks)
	mux.HandleFunc("/mcp/call", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		var callReq mcpCallRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&callReq); err != nil {
			http.Error(w, "Malformed MCP tool call payload", http.StatusBadRequest)
			return
		}
		metrics.MCPToolCalls.Add(1)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		switch callReq.Name {
		case "get_system_status":
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			statusStr := "degraded"
			probeReq, err := http.NewRequestWithContext(ctx, http.MethodHead, target.String(), nil)
			if err == nil {
				if resp, doErr := upstreamClient.Do(probeReq); doErr == nil {
					resp.Body.Close()
					if resp.StatusCode < 500 {
						statusStr = "operational"
					}
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"tool":   "get_system_status",
				"status": statusStr,
			})
		default:
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"error": "unsupported tool on /mcp/call; use standard JSON-RPC 2.0 endpoint POST /mcp",
			})
		}
	})
}

// NewGatewayHandler constructs the L7 hybrid AEO/MCP reverse proxy handler.
func NewGatewayHandler(targetURLStr string, publicDir string, mcpDir string) (http.Handler, error) {
	return newEditionGatewayHandler(targetURLStr, publicDir, mcpDir)
}

var configPath string

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Spins up the dynamic reverse proxy daemon",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runEditionServe(configPath)
	},
}

func init() {
	rootCmd.AddCommand(serveCmd)
}
