package cmd

import (
	"fmt"

	"agentbridge-gateway/internal/edition"
	"github.com/spf13/cobra"
)

const AppVersion = "2.0.0"

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Prints the AgentBridge version and edition",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("AgentBridge v%s (%s Edition)\n", AppVersion, edition.Name)
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
