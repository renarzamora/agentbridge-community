package aeo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateContextFilesAndSymlinkRejection(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "docs")
	outDir := filepath.Join(tmp, "public")

	if err := os.MkdirAll(srcDir, 0755); err != nil {
		t.Fatal(err)
	}

	validDoc := filepath.Join(srcDir, "guide.md")
	if err := os.WriteFile(validDoc, []byte("# Safe Enterprise Guide\nZero-Trust AEO."), 0644); err != nil {
		t.Fatal(err)
	}

	secretFile := filepath.Join(tmp, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("ROOT_SECRET_TOKEN=leaked"), 0600); err != nil {
		t.Fatal(err)
	}

	// Create a symlink inside srcDir pointing to secretFile with .md extension
	symlinkPath := filepath.Join(srcDir, "trap.md")
	if err := os.Symlink(secretFile, symlinkPath); err != nil {
		t.Skipf("Symlink creation not supported in environment: %v", err)
	}

	if err := GenerateContextFiles(srcDir, outDir); err != nil {
		t.Fatalf("GenerateContextFiles failed: %v", err)
	}

	fullBytes, err := os.ReadFile(filepath.Join(outDir, "llms-full.txt"))
	if err != nil {
		t.Fatalf("Failed to read llms-full.txt: %v", err)
	}
	fullContent := string(fullBytes)

	if !strings.Contains(fullContent, "Safe Enterprise Guide") {
		t.Fatalf("Expected valid markdown content in llms-full.txt, got: %s", fullContent)
	}
	if strings.Contains(fullContent, "ROOT_SECRET_TOKEN") {
		t.Fatal("BREACH: Symlink target leaked into llms-full.txt")
	}
}
