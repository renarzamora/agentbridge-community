package aeo

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentbridge-gateway/internal/markdown"
	"agentbridge-gateway/internal/security"
)

// GenerateOptions configures llms.txt and llms-full.txt generation from either
// local Markdown directories or remote XML sitemaps.
type GenerateOptions struct {
	SourceDir  string
	OutputDir  string
	BaseURL    string
	SiteName   string
	SiteDesc   string
	SitemapURL string
	MaxPages   int
	HTTPClient *http.Client
}

// GenerateContextFiles preserves backward compatibility for local Markdown generation.
func GenerateContextFiles(sourceDir, outputDir string) error {
	return GenerateContextFilesWithOptions(GenerateOptions{
		SourceDir: sourceDir,
		OutputDir: outputDir,
	})
}

// GenerateContextFilesWithOptions assembles llmstxt.org-compliant llms.txt and llms-full.txt
// payloads using atomic OS-level writes and strict symlink/SSRF protections.
func GenerateContextFilesWithOptions(opts GenerateOptions) error {
	if strings.TrimSpace(opts.OutputDir) == "" {
		return fmt.Errorf("outputDir is mandatory")
	}

	if strings.TrimSpace(opts.SitemapURL) != "" {
		return generateFromSitemap(opts)
	}
	return generateFromLocalMarkdown(opts)
}

func generateFromLocalMarkdown(opts GenerateOptions) error {
	sourceDir := opts.SourceDir
	outputDir := opts.OutputDir

	info, err := os.Stat(sourceDir)
	if err != nil {
		return fmt.Errorf("failed to stat source directory %q: %w", sourceDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("source payload path %q is not a valid directory", sourceDir)
	}

	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to provision output directory: %w", err)
	}

	absSource, err := filepath.Abs(sourceDir)
	if err != nil {
		return fmt.Errorf("failed to resolve absolute source path: %w", err)
	}
	absOutput, err := filepath.Abs(outputDir)
	if err != nil {
		return fmt.Errorf("failed to resolve absolute output path: %w", err)
	}

	if strings.HasPrefix(absOutput, absSource+string(os.PathSeparator)) {
		return fmt.Errorf("architecture violation: outputDir cannot be nested inside sourceDir")
	}

	siteName := strings.TrimSpace(opts.SiteName)
	if siteName == "" {
		siteName = "AgentBridge AI Context Index"
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")

	fullPath := filepath.Join(outputDir, "llms-full.txt")
	fullTmpPath := fullPath + ".tmp"
	fullFile, err := os.Create(fullTmpPath)
	if err != nil {
		return fmt.Errorf("failed to initialize full content temporary stream: %w", err)
	}
	defer os.Remove(fullTmpPath)

	indexPath := filepath.Join(outputDir, "llms.txt")
	indexTmpPath := indexPath + ".tmp"
	indexFile, err := os.Create(indexTmpPath)
	if err != nil {
		fullFile.Close()
		return fmt.Errorf("failed to initialize index temporary stream: %w", err)
	}
	defer os.Remove(indexTmpPath)

	if err := writeHeaders(indexFile, fullFile, siteName, opts.SiteDesc); err != nil {
		fullFile.Close()
		indexFile.Close()
		return err
	}

	err = filepath.WalkDir(sourceDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("traversal error at %q: %w", path, walkErr)
		}
		if d.IsDir() {
			return nil
		}
		// Strict symlink rejection to prevent local file inclusion (LFI)
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}

		relPath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return fmt.Errorf("failed to map relative path for %s: %w", path, err)
		}

		title, summary := extractMarkdownMeta(path, d.Name())
		linkTarget := filepath.ToSlash(relPath)
		if baseURL != "" {
			cleanRoute := strings.TrimSuffix(linkTarget, ".md")
			cleanRoute = strings.TrimSuffix(cleanRoute, ".MD")
			linkTarget = baseURL + "/" + strings.TrimLeft(cleanRoute, "/")
		}

		entryLine := fmt.Sprintf("- [%s](%s)", title, linkTarget)
		if summary != "" {
			entryLine += ": " + summary
		}
		entryLine += "\n"

		if _, err := indexFile.WriteString(entryLine); err != nil {
			return fmt.Errorf("failed to write index entry for %s: %w", relPath, err)
		}

		if _, err := fullFile.WriteString(fmt.Sprintf("\n## %s (%s)\n\n", title, linkTarget)); err != nil {
			return fmt.Errorf("failed to write file header for %s: %w", relPath, err)
		}

		sourceFile, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("failed to open source document %q: %w", path, err)
		}

		_, copyErr := io.Copy(fullFile, sourceFile)
		closeErr := sourceFile.Close()

		if copyErr != nil {
			return fmt.Errorf("streaming copy failed for %q: %w", path, copyErr)
		}
		if closeErr != nil {
			return fmt.Errorf("failed to close source document %q: %w", path, closeErr)
		}

		if _, err := fullFile.WriteString("\n\n---\n"); err != nil {
			return fmt.Errorf("failed to write file separator for %s: %w", relPath, err)
		}
		return nil
	})

	fullCloseErr := fullFile.Close()
	indexCloseErr := indexFile.Close()

	if err != nil {
		return fmt.Errorf("pipeline execution halted during filesystem walk: %w", err)
	}
	if fullCloseErr != nil {
		return fmt.Errorf("failed to safely flush full content stream: %w", fullCloseErr)
	}
	if indexCloseErr != nil {
		return fmt.Errorf("failed to safely flush index stream: %w", indexCloseErr)
	}

	if err := os.Rename(fullTmpPath, fullPath); err != nil {
		return fmt.Errorf("failed to atomically commit full content artifact: %w", err)
	}
	if err := os.Rename(indexTmpPath, indexPath); err != nil {
		return fmt.Errorf("failed to atomically commit index artifact: %w", err)
	}

	fmt.Printf("SUCCESS: Knowledge payloads generated successfully at %s\n", outputDir)
	return nil
}

type sitemapURLSet struct {
	URLs []struct {
		Loc string `xml:"loc"`
	} `xml:"url"`
}

func generateFromSitemap(opts GenerateOptions) error {
	sitemapURL, err := security.ValidateHTTPURL(opts.SitemapURL)
	if err != nil {
		return fmt.Errorf("invalid sitemap URL: %w", err)
	}

	if err := os.MkdirAll(opts.OutputDir, 0755); err != nil {
		return fmt.Errorf("failed to provision output directory: %w", err)
	}

	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	req, err := http.NewRequest(http.MethodGet, sitemapURL.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "AgentBridge-Generator/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to fetch sitemap %s: %w", sitemapURL.String(), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("sitemap returned non-200 status: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return fmt.Errorf("failed to read sitemap body: %w", err)
	}

	var urlSet sitemapURLSet
	if err := xml.Unmarshal(body, &urlSet); err != nil {
		return fmt.Errorf("failed to parse sitemap XML: %w", err)
	}
	if len(urlSet.URLs) == 0 {
		return fmt.Errorf("sitemap contained zero <url><loc> entries")
	}

	maxPages := opts.MaxPages
	if maxPages <= 0 {
		maxPages = 25
	}

	siteName := strings.TrimSpace(opts.SiteName)
	if siteName == "" {
		siteName = sitemapURL.Host
	}

	fullPath := filepath.Join(opts.OutputDir, "llms-full.txt")
	fullTmpPath := fullPath + ".tmp"
	fullFile, err := os.Create(fullTmpPath)
	if err != nil {
		return err
	}
	defer os.Remove(fullTmpPath)

	indexPath := filepath.Join(opts.OutputDir, "llms.txt")
	indexTmpPath := indexPath + ".tmp"
	indexFile, err := os.Create(indexTmpPath)
	if err != nil {
		fullFile.Close()
		return err
	}
	defer os.Remove(indexTmpPath)

	if err := writeHeaders(indexFile, fullFile, siteName, opts.SiteDesc); err != nil {
		fullFile.Close()
		indexFile.Close()
		return err
	}

	processed := 0
	for _, entry := range urlSet.URLs {
		if processed >= maxPages {
			break
		}
		pageLoc := strings.TrimSpace(entry.Loc)
		if pageLoc == "" {
			continue
		}
		if _, err := security.ValidateHTTPURL(pageLoc); err != nil {
			continue
		}

		pReq, err := http.NewRequest(http.MethodGet, pageLoc, nil)
		if err != nil {
			continue
		}
		pReq.Header.Set("User-Agent", "AgentBridge-Generator/1.0")
		pResp, err := client.Do(pReq)
		if err != nil {
			continue
		}
		pageBytes, readErr := io.ReadAll(io.LimitReader(pResp.Body, 2*1024*1024))
		pResp.Body.Close()
		if readErr != nil || pResp.StatusCode != http.StatusOK {
			continue
		}

		doc, err := markdown.ConvertHTML(pageBytes, pageLoc)
		if err != nil || strings.TrimSpace(doc.Markdown) == "" {
			continue
		}

		title := doc.Title
		if title == "" {
			title = pageLoc
		}
		line := fmt.Sprintf("- [%s](%s)", title, pageLoc)
		if doc.Description != "" {
			line += ": " + truncateString(doc.Description, 140)
		}
		line += "\n"

		if _, err := indexFile.WriteString(line); err != nil {
			fullFile.Close()
			indexFile.Close()
			return err
		}
		if _, err := fullFile.WriteString(fmt.Sprintf("\n## %s (%s)\n\n%s\n\n---\n", title, pageLoc, doc.Markdown)); err != nil {
			fullFile.Close()
			indexFile.Close()
			return err
		}
		processed++
	}

	fullCloseErr := fullFile.Close()
	indexCloseErr := indexFile.Close()
	if fullCloseErr != nil {
		return fullCloseErr
	}
	if indexCloseErr != nil {
		return indexCloseErr
	}
	if processed == 0 {
		return fmt.Errorf("no pages could be fetched and converted from sitemap")
	}

	if err := os.Rename(fullTmpPath, fullPath); err != nil {
		return err
	}
	if err := os.Rename(indexTmpPath, indexPath); err != nil {
		return err
	}

	fmt.Printf("SUCCESS: Generated llms.txt and llms-full.txt from %d sitemap pages at %s\n", processed, opts.OutputDir)
	return nil
}

func writeHeaders(indexFile, fullFile *os.File, siteName, siteDesc string) error {
	var idxHeader strings.Builder
	idxHeader.WriteString("# " + siteName + "\n\n")
	if strings.TrimSpace(siteDesc) != "" {
		idxHeader.WriteString("> " + strings.TrimSpace(siteDesc) + "\n\n")
	}
	idxHeader.WriteString("## Documentation & Pages\n\n")

	if _, err := indexFile.WriteString(idxHeader.String()); err != nil {
		return fmt.Errorf("failed to write index header: %w", err)
	}
	if _, err := fullFile.WriteString("# " + siteName + " — Comprehensive AI Context\n\n"); err != nil {
		return fmt.Errorf("failed to write full header: %w", err)
	}
	return nil
}

func extractMarkdownMeta(path string, fallbackName string) (title string, summary string) {
	f, err := os.Open(path)
	if err != nil {
		return fallbackName, ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineCount := 0
	for scanner.Scan() && lineCount < 40 {
		lineCount++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "---") {
			continue
		}
		if title == "" && strings.HasPrefix(line, "# ") {
			title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
			continue
		}
		if summary == "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "```") {
			summary = truncateString(line, 140)
			if title != "" {
				break
			}
		}
	}
	if title == "" {
		title = fallbackName
	}
	return title, summary
}

func truncateString(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return strings.TrimSpace(s[:maxLen-3]) + "..."
}
