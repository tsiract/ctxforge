package main

import (
	"github.com/tsiract/ctxforge/internal/cli"
	"os"
)

func main() { os.Exit(cli.RunWithInput(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
