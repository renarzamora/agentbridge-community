package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:           "agentbridge",
	Short:         "AgentBridge CLI & Dynamic Gateway",
	Long:          `AgentBridge is a production-ready tool to make your site AI-agent compatible by generating AEO standards and proxying requests.`,
	SilenceErrors: true, // FIX: Cobra won't duplicate errors printed by Execute()
}

// Execute adds all child commands to the root command and sets flags appropriately.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}