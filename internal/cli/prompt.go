package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/tsiract/ctxforge/internal/prompt"
)

// promptCommand renders the tool-aware analysis prompt. It mirrors the tooling
// UI, which shows the exact same text.
func promptCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: ctxforge prompt show [--tool NAME] [--json] [DIRECTORY]")
		return 2
	}
	switch args[0] {
	case "show":
		flags := flag.NewFlagSet("prompt show", flag.ContinueOnError)
		flags.SetOutput(errOut)
		tool := flags.String("tool", "claude", "target tool id")
		asJSON := flags.Bool("json", false, "emit the profile as JSON instead of the prompt text")
		if err := flags.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if flags.NArg() > 1 {
			fmt.Fprintln(errOut, "prompt show accepts at most one directory")
			return 2
		}
		root := "."
		if flags.NArg() == 1 {
			root = flags.Arg(0)
		}
		t := prompt.For(*tool)
		if *asJSON {
			enc := json.NewEncoder(out)
			enc.SetIndent("", "  ")
			if err := enc.Encode(map[string]any{
				"tool": t.ID, "label": t.Label, "cli": t.CLI,
				"template": prompt.Generate(t.ID, root), "profile": t,
			}); err != nil {
				fmt.Fprintln(errOut, err)
				return 1
			}
			return 0
		}
		if _, err := io.WriteString(out, prompt.Generate(t.ID, root)); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(errOut, "unsupported prompt command:", args[0])
		return 2
	}
}
