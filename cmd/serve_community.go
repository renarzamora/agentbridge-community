
package cmd

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"agentbridge-gateway/internal/edition"
	"agentbridge-gateway/internal/security"
)

func newEditionGatewayHandler(targetURLStr string, publicDir string, mcpDir string) (http.Handler, error) {
	target, err := security.ValidateHTTPURL(targetURLStr)
	if err != nil {
		return nil, err
	}

	if publicDir == "" {
		publicDir = "./public"
	}
	if mcpDir == "" {
		mcpDir = "./mcp-config"
	}

	metrics := newGatewayMetrics()
	upstreamClient := &http.Client{Timeout: 10 * time.Second}

	proxy := httputil.NewSingleHostReverseProxy(target)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Host = target.Host
	}

	mux := http.NewServeMux()
	registerCommonRoutes(mux, target, upstreamClient, publicDir, mcpDir, metrics, nil)

	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "MCP JSON-RPC 2.0 server requires AgentBridge Pro/Enterprise edition (https://plantaiaadvisory.com)", http.StatusNotImplemented)
	})

	// Community Edition Multiplexer: static /llms.txt on root for AI bots, transparent proxy for all other routes
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if botName, isBot := IdentifyAIBot(r.UserAgent()); isBot {
			metrics.recordBotHit(botName, r.URL.Path)
			w.Header().Set("X-AgentBridge-Route", "aeo-bot")
			if r.URL.Path == "/" {
				if err := serveSafeFile(w, filepath.Join(publicDir, "llms.txt"), "text/plain; charset=utf-8"); err == nil {
					metrics.LLMsTxtServed.Add(1)
					return
				}
			}
		} else {
			metrics.HumanRequests.Add(1)
			w.Header().Add("Link", `</llms.txt>; rel="alternate"; type="text/markdown"`)
			w.Header().Set("X-AgentBridge-Route", "human-upstream")
		}
		proxy.ServeHTTP(w, r)
	})

	return mux, nil
}

func runEditionServe(cfgFile string) error {
	if cfgFile != "" {
		log.Println("WARN: --config YAML policy engine is a Pro/Enterprise feature and is ignored in Community Edition.")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	targetURLStr := os.Getenv("TARGET_URL")
	publicDir := os.Getenv("PUBLIC_DIR")
	if publicDir == "" {
		publicDir = "./public"
	}
	mcpDir := os.Getenv("MCP_DIR")
	if mcpDir == "" {
		mcpDir = "./mcp-config"
	}

	mux, err := newEditionGatewayHandler(targetURLStr, publicDir, mcpDir)
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:         fmt.Sprintf(":%s", port),
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("INFO: AgentBridge v%s (%s Edition) listening on :%s -> %s", AppVersion, edition.Name, port, targetURLStr)
		log.Printf("INFO: Running in Community mode (static /llms.txt + basic proxy). Upgrade to Pro/Enterprise for dynamic HTML-to-Markdown, YAML policies, MCP JSON-RPC 2.0, and Control Plane UI.")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("CRITICAL: Daemon crashed unexpectedly: %v", err)
		}
	}()

	<-stopChan
	log.Println("WARN: Intercepted SIGTERM/SIGINT. Initiating graceful shutdown sequence...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("ERROR: Graceful shutdown timed out or failed: %w", err)
	}

	log.Println("INFO: Gateway shutdown successful. All connections drained.")
	return nil
}
