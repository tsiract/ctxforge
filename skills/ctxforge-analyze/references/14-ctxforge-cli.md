# Use the Context Forge CLI

The `ctxforge` binary gives you **facts**, not conclusions. It reads file names, small text files and dependency manifests. It never parses, compiles or executes project code. Use its output as evidence. Do not treat its output as the analysis result.

At startup, find which Context Forge command is available:

1. Look for an installed skill directory: run `ctxforge` from the environment if the command is on PATH.
2. If the `ctxforge` command is missing, say so and continue with manual file inspection. Do not pretend you ran it.
3. Record in the checkpoint the exact command line you ran, its version (`ctxforge version`) and the output path.

Ask the user before you run any command if it reads a path outside the approved roots. Do not pass secrets, credentials or personal data on a command line.

## Command list

| Command | What it gives you | When to use it |
| --- | --- | --- |
| `ctxforge extract [--output FILE] [--max-files N] [--tag NAME] [DIRECTORY]` | Language-neutral facts: detected platforms, languages, manifests, dependency groups, topic signals, documents, config files, totals | First. This is the starting inventory for any language or platform. |
| `ctxforge extract --tag laravel --tag` (repeat `--tag` with commas) | Exit code 1 when a tag has no evidence | To test one expectation, for example "is this really a Laravel app?" |
| `ctxforge inventory [--output FILE] [DIRECTORY]` | Every file with a SHA-256 hash and extension label | To compare two scans and to record what you saw. |
| `ctxforge validate --inventory FILE [DIRECTORY]` | Changed, added and deleted files since the saved inventory; exit 1 when it differs | At the end of a session, to state whether the tree changed under you. |
| `ctxforge symbols [DIRECTORY]` | Go package-level declarations and imports | Only for Go code, only as a location hint. Never as a behavior claim. |
| `ctxforge agents detect` | Offline executable and configuration evidence for supported agents | To record which agent client the team uses. |
| `ctxforge agents list` / `inspect NAME` | Documented skill locations and limitations per client | To write the client-specific part of the handoff. |
| `ctxforge agents install --agent NAMES --dry-run` | Planned skill paths, no writes | Before installing; show the plan to the user. |
| `ctxforge agents validate --agent NAME` | Whether the installed skill matches the bundle | To confirm the skill the agent loads is the current one. |
| `ctxforge skill list` / `inspect ctxforge-analyze` | The bundled skill and its files | To list what the bundle contains. |
| `ctxforge skill export --output FILE.zip` | Deterministic ZIP of the skill and its checksum | When the user wants the skill outside a project. |
| `ctxforge init --agent NAME` | Installs the skill in the project | Only when the user asks to install. |
| `ctxforge analyze --agent NAME --yes` | Launches the agent with the skill prompt | Only by the user, with consent. Do not launch an agent from inside an agent session. |

## Safe order of use

1. `ctxforge version` — record the tool version.
2. `ctxforge extract` — capture facts to `.ai-context/evidence/ctxforge-extract.json` when the user approves writing there. The output file must not already exist.
3. Read the facts. For each detected platform, choose the matching workflow. For example `laravel` → `laravel-and-php-apps`; `ios` → `mobile-apps`; a `game` kind → `game-projects`; `tauri`/`desktop-app` → `desktop-apps`; `nodejs-backend`/`bun-project`/`aws-lambda`/`serverless` → `nodejs-bun-and-serverless`; `react`/`svelte`/`vue`/`front-end` → `web-front-ends`; `external_tools_evidence` not empty → `design-trackers-and-knowledge-tools`.
4. Investigate behavior by reading code and configuration. The extract cannot see behavior.
5. `ctxforge extract --tag <expected>` to confirm or refute a hypothesis. A missing tag is evidence of absence, not proof of a change.
6. `ctxforge validate --inventory FILE` at the end to report tree stability.

## What the output means

`classification: observed` means the tool saw these files. It does not mean the claim is verified behavior. Every `Platform` entry has:

- `id` — short name, for example `laravel`, `ios`, `tauri`, `godot`.
- `kind` — `web-application`, `mobile-app`, `desktop-app`, `game`, `system`, `deployment`, `library-or-service`.
- `confidence` — `high` (marker file that exists only for that product), `medium` (a manifest that needs another signal), `low` (a generic manifest or file name).
- `evidence` — the files that caused the detection, with paths from the project root.
- `notes` — what the file does **not** prove.

`topics` gives file-name signals only. It tells you where to look, nothing more. `documents` and `config_files` are candidate reading lists. `external_tools_evidence` lists design, tracker and wiki reference files such as a design file or a tracker configuration; the tool does not read their content. `totals.truncated` means the scan stopped at `--max-files`; state that the result is partial.

## Rules for citing tool output

- cite the file path and the tool version, not only the tool name.
- never copy a fact into a document without checking the referenced file. The extract is a signpost.
- a tag or topic hit is not a capability, a rule or a contract. Investigate before you write.
- when the extract contradicts the user, keep both statements and mark the conflict.
- exit code 1 with a text `No evidence for tag` is a normal result. It is not a tool failure.
- exit code 2 means you used the command wrongly. Fix the command; do not write an unknown instead.

## Limits you must state

- The extract does not read source syntax, so it cannot find routes, rules, permissions or data meaning.
- A framework, tool or service declared in a manifest is intent. The extract does not prove it is imported, configured, deployed or correct. Read the import sites and the configuration before you write a capability.
- Design files, tickets and wiki pages are documented claims. Their content is outside the extract and outside the repository; ask before any external access.
- `require`/`dependencies` groups give declared names only. Lockfiles, versions and transitive dependencies are not resolved.
- Branch, tag, environment and feature-flag differences are not visible.
- Generated and vendored trees are skipped, so code that only exists there is not counted.
- Windows, Linux and macOS give the same facts. Paths are reported with `/` separators.
