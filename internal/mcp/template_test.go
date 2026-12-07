package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateManifestAntiTOCTOU(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "mcp")

	// First invocation should succeed
	if err := GenerateManifest(outDir); err != nil {
		t.Fatalf("First GenerateManifest call failed: %v", err)
	}

	manifestPath := filepath.Join(outDir, "mcp-manifest.json")
	if _, err := os.Stat(manifestPath); err != nil {
		t.Fatalf("Expected mcp-manifest.json to exist: %v", err)
	}

	// Second invocation must fail with O_EXCL refusal
	err := GenerateManifest(outDir)
	if err == nil || !strings.Contains(err.Error(), "Refusing to overwrite") {
		t.Fatalf("Expected O_EXCL overwrite refusal error, got: %v", err)
	}
}
