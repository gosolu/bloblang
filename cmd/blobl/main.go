// Copyright 2025 Redpanda Data, Inc.

package main

import (
	"fmt"
	"os"

	// Register all built-in pure and IO Bloblang functions and methods.
	_ "github.com/gosolu/bloblang"
)

func main() {
	app := newApp(os.Stdout, os.Stderr)
	if err := app.Run(os.Args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
