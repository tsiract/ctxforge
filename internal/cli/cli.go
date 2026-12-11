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

	"github.com/tsiract/ctxforge/internal/freshness"
	"github.com/tsiract/ctxforge/internal/gostructure"
	"github.com/tsiract/ctxforge/internal/repository"
)

const version = "0.1.0-dev"
const help = `Context Forge: offline repository inventory

Usage:
  ctxforge version
  ctxforge analyze [--output FILE] [DIRECTORY]
  ctxforge symbols [DIRECTORY]
  ctxforge validate --inventory FILE [DIRECTORY]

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
	case "symbols":
		return symbols(args[1:], out, errOut)
	case "validate":
		return validate(args[1:], out, errOut)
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

// emitJSON writes a single machine-readable document.
func emitJSON(out io.Writer, value any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}
func symbols(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("symbols", flag.ContinueOnError)
	flags.SetOutput(errOut)
	flags.Usage = func() { fmt.Fprintln(errOut, "Usage: ctxforge symbols [DIRECTORY]") }
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintln(errOut, "symbols accepts at most one directory")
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
	report, err := gostructure.Analyze(root, inv)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if err := emitJSON(out, report); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}
func validate(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("validate", flag.ContinueOnError)
	flags.SetOutput(errOut)
	inventory := flags.String("inventory", "", "previous inventory JSON file")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: ctxforge validate --inventory FILE [DIRECTORY]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *inventory == "" || flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	f, err := os.Open(*inventory)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	data, err := io.ReadAll(io.LimitReader(f, 64<<20+1))
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		fmt.Fprintln(errOut, errors.Join(err, closeErr))
		return 1
	}
	if len(data) > 64<<20 {
		fmt.Fprintln(errOut, "inventory exceeds 64 MiB")
		return 1
	}
	var old repository.Inventory
	if err = json.Unmarshal(data, &old); err != nil {
		fmt.Fprintln(errOut, "invalid inventory JSON")
		return 1
	}
	root := "."
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	current, err := repository.Scan(root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	result, err := freshness.Compare(old, current)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if err = emitJSON(out, result); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if !result.Fresh {
		return 1
	}
	return 0
}
