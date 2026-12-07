package cmd

import (
	"log"

	"agentbridge-gateway/internal/aeo"
	"github.com/spf13/cobra"
)

var (
	sourceDir   string
	outputDir   string
	baseURL     string
	siteName    string
	siteDesc    string
	sitemapURL  string
	maxPages    int
)

var generateCmd = &cobra.Command{
	Use:   "generate",
	Short: "Generates llmstxt.org-compliant llms.txt and llms-full.txt from local Markdown or a sitemap.xml",
	RunE: func(cmd *cobra.Command, args []string) error {
		if sitemapURL != "" {
			log.Printf("Starting AEO sitemap generation. Sitemap: %s | Output: %s", sitemapURL, outputDir)
		} else {
			log.Printf("Starting AEO generation. Source: %s | Output: %s", sourceDir, outputDir)
		}

		return aeo.GenerateContextFilesWithOptions(aeo.GenerateOptions{
			SourceDir:  sourceDir,
			OutputDir:  outputDir,
			BaseURL:    baseURL,
			SiteName:   siteName,
			SiteDesc:   siteDesc,
			SitemapURL: sitemapURL,
			MaxPages:   maxPages,
		})
	},
}

func init() {
	rootCmd.AddCommand(generateCmd)

	generateCmd.Flags().StringVarP(&sourceDir, "source", "s", "./docs", "Source directory containing markdown files")
	generateCmd.Flags().StringVarP(&outputDir, "output", "o", "./public", "Output directory for llms.txt and llms-full.txt")
	generateCmd.Flags().StringVar(&baseURL, "base-url", "", "Public base URL for canonical links in llms.txt (e.g., https://example.com)")
	generateCmd.Flags().StringVar(&siteName, "site-name", "", "Organization or site title for the llms.txt header")
	generateCmd.Flags().StringVar(&siteDesc, "site-desc", "", "Short site summary included as a blockquote in llms.txt")
	generateCmd.Flags().StringVar(&sitemapURL, "sitemap", "", "Optional remote sitemap.xml URL to crawl and convert legacy HTML sites")
	generateCmd.Flags().IntVar(&maxPages, "max-pages", 25, "Maximum number of pages to fetch when using --sitemap")
}
