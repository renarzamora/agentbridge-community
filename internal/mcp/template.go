package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Property defines a single field within the input schema properties.
type Property struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

// InputSchema defines the JSON Schema structure required by MCP tools.
type InputSchema struct {
	Type       string              `json:"type"`
	Properties map[string]Property `json:"properties"`
	Required   []string            `json:"required,omitempty"`
}

// Tool represents a single executable tool exposed to the AI agent.
type Tool struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema InputSchema `json:"inputSchema"`
}

// Manifest represents the root structure of the MCP manifest file.
type Manifest struct {
	Version  string `json:"version"`
	Endpoint string `json:"endpoint"`
	Protocol string `json:"protocol"`
	Tools    []Tool `json:"tools"`
}

// GenerateManifest creates the mcp-manifest.json file in the specified output directory.
func GenerateManifest(outputDir string) error {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create MCP output directory: %w", err)
	}

	manifest := Manifest{
		Version:  "2.0",
		Endpoint: "/mcp",
		Protocol: "jsonrpc-2.0",
		Tools: []Tool{
			{
				Name:        "get_llms_txt",
				Description: "Returns the site's authoritative llms.txt index of AI-ready documentation and pages.",
				InputSchema: InputSchema{
					Type:       "object",
					Properties: map[string]Property{},
					Required:   []string{},
				},
			},
			{
				Name:        "get_page_markdown",
				Description: "Fetches a path from the origin website and converts it on the fly into clean, noise-free Markdown.",
				InputSchema: InputSchema{
					Type: "object",
					Properties: map[string]Property{
						"path": {
							Type:        "string",
							Description: "Relative URL path starting with '/' (e.g., /pricing or /docs/api).",
						},
					},
					Required: []string{"path"},
				},
			},
			{
				Name:        "search_docs",
				Description: "Searches the site's indexed llms-full.txt documentation corpus for matching sections.",
				InputSchema: InputSchema{
					Type: "object",
					Properties: map[string]Property{
						"query": {
							Type:        "string",
							Description: "Keyword or phrase to search across the documentation corpus.",
						},
					},
					Required: []string{"query"},
				},
			},
			{
				Name:        "get_system_status",
				Description: "Retrieves the current health and operational status of the upstream system.",
				InputSchema: InputSchema{
					Type:       "object",
					Properties: map[string]Property{},
					Required:   []string{},
				},
			},
		},
	}

	jsonData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal MCP manifest: %w", err)
	}

	manifestPath := filepath.Join(outputDir, "mcp-manifest.json")

	// Anti-TOCTOU barrier: require exclusive creation to prevent silent overwrites.
	file, err := os.OpenFile(manifestPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("CRITICAL: mcp-manifest.json already exists at %s. Refusing to overwrite", manifestPath)
		}
		return fmt.Errorf("failed to create mcp-manifest.json: %w", err)
	}
	defer file.Close()

	if _, err := file.Write(jsonData); err != nil {
		return fmt.Errorf("failed to write mcp-manifest.json to disk: %w", err)
	}

	fmt.Printf("Successfully generated MCP manifest at %s\n", manifestPath)
	return nil
}
