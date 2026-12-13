// Package externalskills is the catalog of third-party skills and MCP servers
// that ctxforge knows how to recommend. Context Forge ships exactly one skill of
// its own (ctxforge-analyze); for everything else it defers to an external skill
// or MCP server the user approves and installs, instead of reimplementing it.
//
// This package only describes those options and which project evidence
// recommends them. It installs nothing, runs no third-party code and sends no
// data anywhere; the user installs and authorizes each option themselves.
package externalskills

import (
	"sort"
	"strings"
)

// Delivery is how an option reaches the AI tool.
const (
	KindSkill = "skill"     // an Agent Skills bundle only
	KindMCP   = "mcp"       // an MCP server, registered beside ctxforge mcp
	KindBoth  = "skill+mcp" // a skill bundle plus an MCP server
)

// Option is one external skill or MCP server ctxforge can recommend. It records
// what the option is, how it is installed, the project signals that recommend
// it, and the honest limits of the option.
type Option struct {
	ID            string   `json:"id"`
	DisplayName   string   `json:"display_name"`
	Kind          string   `json:"kind"`
	Vendor        string   `json:"vendor"`
	Purpose       string   `json:"purpose"`
	Triggers      []string `json:"triggers"`
	Install       string   `json:"install"`
	Endpoint      string   `json:"endpoint,omitempty"`
	Documentation []string `json:"documentation"`
	Limitations   []string `json:"limitations"`
	VerifiedDate  string   `json:"verified_date"`
	Verification  string   `json:"verification"`
}

// Match is an option plus the signals that recommended it. Evidence is the
// subset of the input signals the option's triggers matched.
type Match struct {
	Option   Option   `json:"option"`
	Evidence []string `json:"evidence"`
}

// All returns every bundled option in priority order. The order is meaningful:
// Suggest preserves it, so a more specific option (REA for a source-less
// artifact) is offered before a general one.
func All() []Option {
	return []Option{
		{
			ID:          "rea",
			DisplayName: "REA — Reverse Engineer Anything",
			Kind:        KindBoth,
			Vendor:      "Community (morluto/rea)",
			Purpose:     "Reverse-engineer a shipped artifact with no source: native binaries and libraries (.exe, .dll, .so, .dylib, .wasm), managed .NET PE, Android APK / iOS IPA, Apple bundles, JavaScript/Electron/ASAR bundles and game archives — by disassembly, metadata and runtime observation.",
			Triggers:    []string{"binary-artifact", "native-binary", "binary-package", "game-archive", "xbox-series"},
			Install:     "Install the rea-agents npm package and run its setup (npx rea-agents@latest setup), then approve registration of REA's MCP server beside Context Forge. Get REA only from the official repository, rea.tools or the rea-agents npm package; a similar repository name does not establish that a download is official. A skill-only install supplies instructions and does not register the server.",
			Documentation: []string{
				"https://github.com/morluto/rea",
				"https://rea.tools",
			},
			Limitations: []string{
				"Installing the skill does not register the MCP server or install analysis engines (Ghidra, IDA, Hopper, JADX, Kuna, Binwalk, Unblob).",
				"Deep native analysis needs one of those engines; Hopper can be installed after approval, and Ghidra and IDA use your existing installations. Static JavaScript and .NET inspection need no native engine.",
			},
			VerifiedDate: "2026-12-13",
			Verification: "official repository and documentation reviewed 2026-12-13; installed behavior not tested",
		},
		{
			ID:          "rust-anything",
			DisplayName: "Rust Anything (port to Rust)",
			Kind:        KindBoth,
			Vendor:      "Community (erkamyaman/rust-anything)",
			Purpose:     "Port an existing app — or a single hot function — to Rust piece by piece, checked against the original at every step: it records how the original behaves, replays the same inputs against the Rust port and shows where the two differ. Works with TypeScript, JavaScript, Python, Go, Ruby, Java, C, PHP, C#, Kotlin, PowerShell and Swift.",
			Triggers: []string{
				"javascript-package", "nodejs-backend", "bun-project",
				"go-project", "python-project", "ruby-project",
				"java-maven", "java-gradle", "dotnet", "php-composer",
				"android", "swift-package",
			},
			Install: "Install the CLI (cargo install rust-anything, or npm install -g rust-anything for a prebuilt binary) and run `rust-anything setup`, which adds it to Claude Code, Codex, Cursor, Gemini CLI and OpenCode. It offers both a CLI and a local MCP server; import the skill from `skills/rust-anything/SKILL.md` in the official repository.",
			Documentation: []string{
				"https://github.com/erkamyaman/rust-anything",
				"https://rustanything.ai/",
			},
			Limitations: []string{
				"Recording runs the original's real code: work on a copy and point a server at a test database.",
				"It needs the Rust toolchain and the original's own runtimes; a CI or cloud session must have the binary on PATH before the agent starts.",
				"A passing gate means the port cleared the configured behavior, build and test checks for the recorded inputs; untested inputs can still differ.",
			},
			VerifiedDate: "2026-12-13",
			Verification: "official repository and README reviewed 2026-12-13; installed behavior not tested",
		},
		{
			ID:          "figma",
			DisplayName: "Figma MCP server (Dev Mode)",
			Kind:        KindMCP,
			Vendor:      "Figma",
			Purpose:     "Structured access to a Figma file — components, variables, layout data, FigJam content and Make resources — so a user interface can be rebuilt from the design rather than from a screenshot.",
			Triggers:    []string{"figma", "design-and-product-sources"},
			Install:     "Recommended: add the remote server at https://mcp.figma.com/mcp and sign in. The desktop server runs at http://127.0.0.1:3845/mcp while the Figma desktop app is open in Dev Mode. Some clients install a Figma plugin that bundles the server settings and Figma's skills.",
			Endpoint:    "https://mcp.figma.com/mcp",
			Documentation: []string{
				"https://developers.figma.com/docs/figma-mcp-server/",
				"https://help.figma.com/hc/en-us/articles/39888612464151-Claude-and-Figma-Set-up-the-MCP-server",
			},
			Limitations: []string{
				"The desktop server needs the Figma desktop app and a Dev or Full seat on a paid plan; the remote server can add skills separately.",
				"Rate limits apply to tools that read Figma data (Starter, View and Collab seats are limited); some write tools are plan-restricted.",
				"It reads the design, not the running product.",
			},
			VerifiedDate: "2026-12-13",
			Verification: "official Figma developer and help documentation reviewed 2026-12-13; installed behavior not tested",
		},
		{
			ID:          "atlassian",
			DisplayName: "Atlassian MCP server (Jira, Confluence, Bitbucket)",
			Kind:        KindMCP,
			Vendor:      "Atlassian",
			Purpose:     "Live, permission-scoped access to Jira work items, Confluence pages, Jira Service Management and Bitbucket, so tracker and wiki context is read in real time rather than imported first.",
			Triggers:    []string{"jira", "confluence"},
			Install:     "Add the official remote server at https://mcp.atlassian.com/v1/mcp/authv2 and authorize with OAuth 2.1 or an API token. A community self-hostable alternative is sooperset/mcp-atlassian.",
			Endpoint:    "https://mcp.atlassian.com/v1/mcp/authv2",
			Documentation: []string{
				"https://github.com/atlassian/atlassian-mcp-server",
				"https://support.atlassian.com/atlassian-ai-gateway/docs/use-atlassian-mcp-server/",
			},
			Limitations: []string{
				"Atlassian Cloud sites only.",
				"It acts with your existing permissions and consumes Rovo credits on some operations.",
				"Context Forge's own offline Jira/Confluence connectors (ctxforge rag) remain the source for an air-gapped, local index; the MCP server is for live reads.",
			},
			VerifiedDate: "2026-12-13",
			Verification: "official Atlassian repository and support documentation reviewed 2026-12-13; installed behavior not tested",
		},
		{
			ID:          "github",
			DisplayName: "GitHub MCP server",
			Kind:        KindMCP,
			Vendor:      "GitHub",
			Purpose:     "Live access to GitHub repositories, issues, pull requests and code search from the AI tool.",
			Triggers:    []string{"github"},
			Install:     "Add the remote server at https://api.githubcopilot.com/mcp/ with OAuth (no token to store). To run it locally, use the official Docker image ghcr.io/github/github-mcp-server.",
			Endpoint:    "https://api.githubcopilot.com/mcp/",
			Documentation: []string{
				"https://github.com/github/github-mcp-server",
				"https://docs.github.com/en/copilot/how-tos/provide-context/use-mcp-in-your-ide/set-up-the-github-mcp-server",
			},
			Limitations: []string{
				"Each MCP host may need to register its own GitHub App or OAuth app for the remote server.",
				"Some hosts support only a personal access token (PAT) with the remote server; the local Docker server always needs a PAT or an OAuth login.",
				"The npm package @modelcontextprotocol/server-github is no longer supported; use the official server.",
			},
			VerifiedDate: "2026-12-13",
			Verification: "official GitHub repository and documentation reviewed 2026-12-13; installed behavior not tested",
		},
	}
}

// Find returns one option by its short id (for example "rea").
func Find(id string) (Option, bool) {
	for _, o := range All() {
		if o.ID == id {
			return o, true
		}
	}
	return Option{}, false
}

// Suggest returns the options recommended by any of the given signals, in
// catalog priority order, each with the sorted signals that matched. An option
// with no matching signal is omitted. An empty input returns no matches.
func Suggest(signals []string) []Match {
	want := map[string]bool{}
	for _, s := range signals {
		if s = strings.TrimSpace(s); s != "" {
			want[s] = true
		}
	}
	out := []Match{}
	for _, o := range All() {
		var evidence []string
		for _, t := range o.Triggers {
			if want[t] {
				evidence = append(evidence, t)
			}
		}
		if len(evidence) == 0 {
			continue
		}
		sort.Strings(evidence)
		out = append(out, Match{Option: o, Evidence: evidence})
	}
	return out
}
