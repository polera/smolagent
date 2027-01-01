package main

import (
	"fmt"
	"os"

	"github.com/polera/smolagent/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "smolagent: %v\n", err)
		os.Exit(1)
	}
}
