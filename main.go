package main

import (
	"agentbridge-gateway/cmd"
)

func main() {
	// Delegate execution to the Cobra CLI root command
	cmd.Execute()
}