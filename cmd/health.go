package cmd

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"
)

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Performs an internal health check against the running daemon",
	Args:  cobra.NoArgs, // FIX: Reject invalid positional arguments
	RunE: func(cmd *cobra.Command, args []string) error {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}

		portNum, err := strconv.Atoi(port)
		if err != nil || portNum < 1 || portNum > 65535 {
			return fmt.Errorf("CRITICAL: Invalid PORT %q: must be a number between 1 and 65535", port)
		}

		// FIX: Use JoinHostPort to prevent host confusion or delimiter injection
		healthURL := "http://" + net.JoinHostPort("127.0.0.1", port) + "/health"

		client := &http.Client{
			Timeout: 3 * time.Second,
		}

		resp, err := client.Get(healthURL)
		if err != nil {
			return fmt.Errorf("health check connection failed: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("health check failed with status code: %d", resp.StatusCode)
		}

		fmt.Println("HEALTHCHECK OK")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(healthCmd)
}