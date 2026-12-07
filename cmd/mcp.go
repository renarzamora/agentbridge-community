package cmd

import (
	"fmt"
	"log"

	"agentbridge-gateway/internal/mcp"
	"github.com/spf13/cobra"
)

var mcpOutputDir string

// mcpCmd represents the parent command for MCP related actions
var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Manage Model Context Protocol (MCP) configurations",
	Long:  `Generate and manage MCP manifest files to expose local tools and APIs to AI agents.`,
}

// mcpInitCmd represents the init subcommand
var mcpInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Initializes a default mcp-manifest.json template",
	Args:  cobra.NoArgs, // FIX: Protect against unhandled positional arguments
	RunE: func(cmd *cobra.Command, args []string) error {
		log.Printf("Initializing MCP manifest template in output directory: %s", mcpOutputDir)

		if err := mcp.GenerateManifest(mcpOutputDir); err != nil {
			// FIX: Bubble up errors to Cobra for graceful state management instead of fatal process killing
			return fmt.Errorf("MCP manifest generation failed: %w", err)
		}
		return nil
	},
}

func init() {
	// Register the mcp parent command to the root command
	rootCmd.AddCommand(mcpCmd)
	
	// Register the init command to the mcp parent command
	mcpCmd.AddCommand(mcpInitCmd)

	// Define the output flag for the init command
	mcpInitCmd.Flags().StringVarP(&mcpOutputDir, "output", "o", "./mcp", "Output directory for the generated mcp-manifest.json")
}