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
		{
			ID:          "unity",
			DisplayName: "MCP for Unity",
			Kind:        KindMCP,
			Vendor:      "Community (CoplayDev/unity-mcp)",
			Purpose:     "Drive the Unity Editor from an MCP client — create scenes and GameObjects, edit C# scripts, manage assets, run tests and builds — so a Unity project is inspected and exercised in the editor instead of read only as files.",
			Triggers:    []string{"unity"},
			Install:     "In Unity, add the package from git: Package Manager → Add from git URL https://github.com/CoplayDev/unity-mcp.git?path=/MCPForUnity#main (pin a release tag, or `openupm add com.coplaydev.unity-mcp`), then Window → MCP for Unity → Configure All Detected Clients. It needs Unity 2021.3 LTS–6.x and a Python 3.10+ runtime via uv; the Unity package runs an editor bridge and a local (stdio) MCP server.",
			Documentation: []string{
				"https://github.com/CoplayDev/unity-mcp",
			},
			Limitations: []string{
				"It is a community tool by CoplayDev and is not affiliated with Unity Technologies.",
				"It needs the Unity Editor open with the bridge running and a Python/uv runtime on the machine; it drives the editor, so it is live authoring, not a read of a shipped build.",
				"Several Unity instances need the multi-instance routing the project documents.",
			},
			VerifiedDate: "2026-12-13",
			Verification: "official repository README reviewed 2026-12-13; installed behavior not tested",
		},
		{
			ID:          "unreal",
			DisplayName: "Unreal MCP (Epic Games)",
			Kind:        KindMCP,
			Vendor:      "Epic Games",
			Purpose:     "An MCP server embedded in the Unreal Editor that lets an agent spawn actors, build Blueprints and materials, set up levels, Niagara, UMG and Sequencer, and run automation tests — editor control for an Unreal Engine project.",
			Triggers:    []string{"unreal"},
			Install:     "On Unreal Engine 5.8 or newer, enable the built-in Unreal MCP plugin (internal name ModelContextProtocol; enable All Toolsets for the default tools) and start its server, then point an MCP client at the editor's local endpoint. On 5.7 or older, use a community server instead, such as ChiR24/Unreal_mcp (EngineWire) or chongdashu/unreal-mcp.",
			Endpoint:    "http://127.0.0.1:8000/mcp",
			Documentation: []string{
				"https://dev.epicgames.com/documentation/unreal-engine/unreal-mcp-in-unreal-editor",
				"https://github.com/ChiR24/Unreal_mcp",
			},
			Limitations: []string{
				"Epic's plugin is Experimental and ships only with Unreal Engine 5.8 or newer; APIs and data formats can change at any time.",
				"It is localhost only, with no authentication.",
				"Calls run one at a time on the editor's game thread, so a client must not send overlapping calls; it serves tools and resources, not prompts.",
			},
			VerifiedDate: "2026-12-13",
			Verification: "official Epic documentation and community repository READMEs reviewed 2026-12-13; installed behavior not tested",
		},
		{
			ID:          "godot",
			DisplayName: "Godot MCP",
			Kind:        KindMCP,
			Vendor:      "Community (Coding-Solo/godot-mcp)",
			Purpose:     "Launch the Godot editor, run a project in debug mode, capture its console output and control execution, create scenes and nodes and read the project structure — so a Godot project is exercised, not only read.",
			Triggers:    []string{"godot"},
			Install:     "Add the npm server: `claude mcp add godot -- npx @coding-solo/godot-mcp` (or configure any MCP client to run `npx @coding-solo/godot-mcp`). It needs the Godot engine on the machine and a directory that holds a project.godot; set GODOT_PATH to point at the executable. It talks over stdio.",
			Documentation: []string{
				"https://github.com/Coding-Solo/godot-mcp",
			},
			Limitations: []string{
				"It is a community server by Coding-Solo and is not an official Godot Engine product.",
				"It starts Godot in debug mode, which wants a display; on a headless machine point GODOT_PATH at a launcher that passes --display-driver headless.",
				"Several independent Godot MCP servers exist with different tool sets, so compare them before choosing.",
			},
			VerifiedDate: "2026-12-13",
			Verification: "official repository README reviewed 2026-12-13; installed behavior not tested",
		},
		{
			ID:          "qt",
			DisplayName: "Sonde (Qt application MCP)",
			Kind:        KindBoth,
			Vendor:      "Community (asgeir/sonde, formerly qt-mcp)",
			Purpose:     "An embeddable MCP server for a Qt 6.8+ application that lets an agent see the live QObject, widget and Qt Quick trees, property values and item models, drive the app with synthetic clicks and keys, take screenshots and watch its log — inspecting a running Qt app instead of guessing from source.",
			Triggers:    []string{"qt"},
			Install:     "Link the library into the app you build (CMake add_subdirectory or find_package(Sonde ...), then link Sonde::Widgets or Sonde::Quick) and call listenFromEnvironment(); it stays off until a SONDE_HTTP or SONDE_LOCAL variable is set, exposing a Streamable HTTP /mcp endpoint or a local socket. For Claude Code the bundled skill installs with `claude plugin marketplace add asgeir/sonde` then `claude plugin install sonde@sonde`. There is no official Qt server; a second community option, davecotter/Qt-Creator-MCP-Plugin, drives Qt Creator instead.",
			Documentation: []string{
				"https://github.com/asgeir/sonde",
				"https://asgeir.github.io/sonde/",
			},
			Limitations: []string{
				"It is a community project (asgeir/sonde, formerly qt-mcp); there is no official Qt MCP server.",
				"The probe is linked into an application you build and is switched off unless a SONDE_* variable is set, so it inspects a build you control, not a shipped app you only have as a binary.",
				"It targets Qt 6.8+ and needs the matching Widgets or Quick integration component; the core uses only QtCore and QtNetwork.",
			},
			VerifiedDate: "2026-12-13",
			Verification: "official repository README and documentation reviewed 2026-12-13; installed behavior not tested",
		},
		{
			ID:          "fallow",
			DisplayName: "Fallow (TypeScript/JavaScript code health)",
			Kind:        KindBoth,
			Vendor:      "fallow-rs",
			Purpose:     "Find dead code, duplicated and near-duplicate blocks, architecture-rule violations, import cycles, complexity hotspots, styling drift and weak tests in a TypeScript or JavaScript codebase, gate pull requests on the result and hand the findings to a coding agent — so a JS/TS project's hidden duplication and structure are surfaced as extra evidence instead of read by hand.",
			Triggers:    []string{"javascript-package", "nodejs-backend", "bun-project"},
			Install:     "Run `npx fallow agent install` (or `npm i -D fallow`); it detects Claude Code, Codex and Cursor in one pass, writes an AGENTS.md guide, installs the fallow and fallow-setup skills, registers the MCP server and adds a commit/push gate. `npx fallow agent status` shows the changes and `--dry-run` previews them. The npm package ships the fallow, fallow-lsp and fallow-mcp launchers; standalone skills come from the fallow-rs/fallow-skills marketplace (`/plugin marketplace add fallow-rs/fallow-skills`).",
			Documentation: []string{
				"https://github.com/fallow-rs/fallow",
				"https://docs.fallow.tools/integrations/agent-skills",
				"https://github.com/fallow-rs/fallow-skills",
			},
			Limitations: []string{
				"It targets TypeScript and JavaScript; it does not analyze other language families, so a project in another language needs the general duplicate detector (jscpd) instead.",
				"Default clone detection is exact token-for-token; renamed or near-miss clones need the similar-code path, which inspects a saved candidate snapshot before judging it rather than trusting a raw list.",
				"Some checks draw on production runtime evidence and a hosted Fallow Cloud; those are not part of the local, zero-account run.",
			},
			VerifiedDate: "2026-12-14",
			Verification: "official repository and documentation reviewed 2026-12-14; installed behavior not tested",
		},
		{
			ID:          "jscpd",
			DisplayName: "jscpd (copy/paste detector, 224 languages)",
			Kind:        KindBoth,
			Vendor:      "kucherenko",
			Purpose:     "Detect duplicated and near-duplicate (renamed) code across a project in 224 languages — including Go, Python, Java, Ruby, PHP, C#, Swift, C/C++ and Rust as well as JS/TS — and serve the same detector to a coding agent so it checks whether code already exists before writing more.",
			Triggers: []string{
				"javascript-package", "nodejs-backend", "bun-project",
				"go-project", "python-project", "ruby-project",
				"java-maven", "java-gradle", "dotnet", "php-composer",
				"android", "swift-package",
			},
			Install: "Use the self-contained Rust binary (`npm i -g jscpd` or run `npx jscpd@5`; also published as platform wheels and `uvx jscpd`) — no Node runtime is required. Run `jscpd --reporters ai .` for a token-efficient report, or `jscpd --mcp /absolute/path/to/project` to serve the detector to Claude, Cursor or Copilot over stdio. A GitHub Action (`kucherenko/jscpd@v5`) and pre-commit hooks cover CI.",
			Documentation: []string{
				"https://jscpd.dev",
				"https://github.com/kucherenko/jscpd",
			},
			Limitations: []string{
				"Clone detection is token-based: it finds exact clones and, with the near-miss options, renamed ones — it does not judge whether two blocks should be merged.",
				"The default --min-tokens of 50 flags import blocks and constructors; raise it to 70–100 to cut false positives.",
				"The whole-function --similarity mode is narrower and heavier than the default token scan, and the MCP server answers from its last scan, so a client must call check_current_directory after edits.",
			},
			VerifiedDate: "2026-12-14",
			Verification: "official documentation and repository reviewed 2026-12-14; installed behavior not tested",
		},
		{
			ID:          "dashboard-design",
			DisplayName: "Dashboard Design (data-screen UI quality)",
			Kind:        KindSkill,
			Vendor:      "Community (abdiraimov-otabek)",
			Purpose:     "Give a coding agent the judgment of a senior product designer for data screens: it names the one question a screen answers and the handful of numbers that answer it, proposes two named layouts, builds the KPI tiles, charts, tables and states, and checks the result on real screenshots — so an admin or analytics UI reads at a glance instead of as undifferentiated cards.",
			Triggers: []string{
				"front-end", "react", "svelte", "vue", "solid", "angular", "nextjs", "nuxt",
			},
			Install: "It is a plain Agent Skill (a SKILL.md folder), so every agent that reads skills loads the same files. Claude Code: `npx skills add abdiraimov-otabek/dashboard-design-skill -g` or the plugin (`/plugin marketplace add abdiraimov-otabek/dashboard-design-skill`, then `/plugin install dashboard-design@dashboard-design-skill`). Codex: `codex plugin marketplace add abdiraimov-otabek/dashboard-design-skill`. Gemini CLI: `gemini extensions install https://github.com/abdiraimov-otabek/dashboard-design-skill`. Cursor, Copilot, OpenCode and the rest: `npx skills add abdiraimov-otabek/dashboard-design-skill -g` and pick your agents.",
			Documentation: []string{
				"https://github.com/abdiraimov-otabek/dashboard-design-skill",
			},
			Limitations: []string{
				"It designs and critiques data screens; it does not read an existing app's backend or reproduce its data model, so pair it with the reconstruction findings rather than treating it as a discovery tool.",
				"The screenshot QA pass needs a browser the agent can drive (Playwright) and a way to look at the screenshots it takes; without those the agent skips the verification step.",
				"A project's own design system, and the taste the user states, win over the skill's house style, so it will not impose a look on a project that already has one.",
				"Its code snippets are React + Tailwind and SwiftUI; another stack follows the patterns but not the literal code.",
			},
			VerifiedDate: "2026-12-14",
			Verification: "official repository and documentation reviewed 2026-12-14; installed behavior not tested",
		},
		{
			ID:          "build-admin-panel",
			DisplayName: "Build Admin Panel (research, scope, build, verify)",
			Kind:        KindSkill,
			Vendor:      "Community (Owais232)",
			Purpose:     "Research an existing app's real backend — schemas, guards and response contracts, not just a route list — then scope and build a back-office admin panel for it phase by phase: backend admin API, then auth and dashboard, then one feature domain at a time, verified by driving a real browser through login, every page and a real write before it is called done.",
			Triggers: []string{
				"front-end", "react", "svelte", "vue", "solid", "angular", "nextjs", "nuxt",
				"laravel", "django", "ruby-project",
			},
			Install: "It is an Agent Skill (a SKILL.md folder with references). Copy `skill/build-admin-panel/` from the repository into your agent's skills directory: Claude Code globally `~/.claude/skills/build-admin-panel/`, or per project `.claude/skills/build-admin-panel/`. It then activates on its own when you ask the agent to build, add or scope an admin panel, dashboard, backoffice or CMS; you can also point it at a codebase first to run only the research and scoping phases.",
			Documentation: []string{
				"https://github.com/Owais232/Admin-Panel-Skill-LLM-Models",
			},
			Limitations: []string{
				"It builds a panel for an app that already exists; point it at the codebase first so it can read the real schemas, guards and response contracts.",
				"The verification step needs a browser the agent can drive; without one the agent can only check that the build compiles.",
				"Scope decisions (in-scope domains, ownership and access rules, uploads) are raised as explicit questions first, so the agent will ask before it builds.",
			},
			VerifiedDate: "2026-12-14",
			Verification: "official repository and documentation reviewed 2026-12-14; installed behavior not tested",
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
