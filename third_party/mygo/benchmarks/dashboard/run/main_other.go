//go:build !darwin

// Command run measures the dashboard comparison of benchmarks/README.md on
// a Mac.
package main

import "log"

func main() { log.Fatal("the dashboard comparison runs on macOS") }
