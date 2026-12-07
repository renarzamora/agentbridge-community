package cmd

import (
	"encoding/json"
	"fmt"

	"agentbridge-gateway/internal/aeo"
	"github.com/spf13/cobra"
)

var auditJSON bool

var auditCmd = &cobra.Command{
	Use:   "audit <url>",
	Short: "Audits a website's AI crawler readiness (llms.txt, robots.txt, HTML-to-Markdown token savings)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		report, err := aeo.AuditURL(args[0], nil)
		if err != nil {
			return err
		}
		if auditJSON {
			enc, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(enc))
			return nil
		}
		fmt.Print(aeo.FormatReport(report))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(auditCmd)
	auditCmd.Flags().BoolVar(&auditJSON, "json", false, "Output audit report as machine-readable JSON")
}
