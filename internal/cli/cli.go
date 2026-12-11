// Package cli provides the command-line interface.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/tsiract/ctxforge/internal/repository"
)

const version = "0.1.0-dev"
const help = `Context Forge: offline repository inventory

Usage:
  ctxforge version
  ctxforge analyze [--output FILE] [DIRECTORY]

Analyze emits a JSON inventory to stdout, or creates FILE without overwriting it.
Default DIRECTORY is the current directory. No repository scripts are run.
Other proposed commands are not implemented.
`

func Run(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(out, help)
		return 0
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Fprint(out, help)
		return 0
	case "version":
		if len(args) != 1 {
			fmt.Fprintln(errOut, "version accepts no arguments")
			return 2
		}
		fmt.Fprintln(out, version)
		return 0
	case "analyze":
		return analyze(args[1:], out, errOut)
	default:
		fmt.Fprintf(errOut, "unsupported command %q; see ctxforge help\n", args[0])
		return 2
	}
}
func analyze(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("analyze", flag.ContinueOnError)
	flags.SetOutput(errOut)
	output := flags.String("output", "", "create JSON inventory at this path (must not already exist)")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge analyze [--output FILE] [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintln(errOut, "analyze accepts at most one directory")
		return 2
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	inv, err := repository.Scan(root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	data, err := json.MarshalIndent(inv, "", "  ")
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	data = append(data, '\n')
	if *output == "" {
		if _, err = out.Write(data); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	}
	// The caller must explicitly create the parent directory; no existing file is replaced.
	// Refuse symlinks as the final parent, including the standard .ai-context directory.
	parent := filepath.Dir(*output)
	info, err := os.Lstat(parent)
	if err != nil {
		fmt.Fprintf(errOut, "output directory: %v\n", err)
		return 1
	}
	if !info.IsDir() {
		fmt.Fprintln(errOut, "output parent must be a real directory, not a symlink")
		return 1
	}
	f, err := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		fmt.Fprintf(errOut, "create output: %v\n", err)
		return 1
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(*output)
		fmt.Fprintf(errOut, "write output: %v\n", errors.Join(writeErr, closeErr))
		return 1
	}
	fmt.Fprintf(out, "Created %s\n", *output)
	return 0
}
