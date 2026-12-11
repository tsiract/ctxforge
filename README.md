# Context Forge

Context Forge is an offline-first Go tool intended to help reconstruct engineering context from unfamiliar repositories. This repository currently contains an **early foundation**, not the full reconstruction platform.

## Current capabilities

`ctxforge analyze` produces a deterministic JSON inventory of regular files with SHA-256 hashes, symlink entries, extension-based language labels, selected dependency-manifest filenames, and the Git HEAD commit when available. Each inventory is classified `observed`; labels are filename observations, not proof of language semantics or installed dependencies. Git metadata does not establish the working tree is clean. The tool does not execute repository scripts, follow encountered symlinks, send data over the network, or print file contents. It excludes `.git` directories and the root `.ai-context` directory.

`ctxforge symbols` parses Go files with Go's standard syntax parser and reports package-level functions, methods, types, constants, variables and import declarations, with source hashes, lines and stable per-file declaration IDs. Invalid syntax and files over 4 MiB are reported as issues; no partial declarations are emitted for those files. Build constraints are not evaluated; tests and generated files are included. Identifiers and import paths are source-derived and may themselves contain sensitive information. URL-like imports with credentials are omitted, but this is not comprehensive secret detection: review and protect the output before sharing it.

`ctxforge validate --inventory FILE DIRECTORY` rescans and compares file entries to an earlier inventory, reporting added, deleted, or modified paths. It exits 1 on changes. Renames appear as deletion plus addition. This is snapshot freshness checking, **not** Git-aware or graph-aware incremental analysis: it does not compare Git metadata, empty directories, symlink targets, or other artifacts.

This is not a security scanner or a semantic analyzer. Applications, endpoints, dependency resolution, evidence graphs, reconstruction, incremental updates, agent skills, and all other proposed commands are **not yet implemented**. Unavailable Git metadata is reported as such. File paths and hashes may themselves be sensitive; protect any exported inventory. Do not analyze a repository being concurrently modified by an untrusted party: filesystem checks and reads are not race-hardened.

## Build and use

Development requires Go 1.23 or newer. The resulting executable does not require Go.

```sh
make check
make build
./build/ctxforge version
./build/ctxforge analyze /path/to/repository > inventory.json
mkdir -p /path/to/repository/.ai-context
./build/ctxforge analyze --output /path/to/repository/.ai-context/inventory.json /path/to/repository
./build/ctxforge symbols /path/to/repository
./build/ctxforge validate --inventory /path/to/repository/.ai-context/inventory.json /path/to/repository
```

The explicit output parent must already exist and must not itself be a symlink. Output creation is exclusive: existing files are never overwritten. Use a new filename for another run. Shell redirection is managed by the shell and can overwrite files; prefer `--output` for protection. For a non-Git directory, or where Git is unavailable, Git status is `unavailable`. `analyze` scans the working tree, including untracked and ignored files; it does not apply `.gitignore`. Scanning large trees can take time and read substantial data. Permission/read errors abort the inventory rather than yielding partial results.

`make dev` runs `kill`, checks, and build. No persistent processes are started currently; `kill` is consequently a no-op. `make release` cross-compiles six binaries locally; it does not publish, sign, or package releases. `make clean` removes only `build/`.

## Exit codes

0 is success, 1 is an analysis or I/O failure or a stale inventory, and 2 is invalid usage or an unsupported command. `ctxforge help` lists implemented commands. See [TASKS.md](TASKS.md) and [.checkpoint.md](.checkpoint.md) for scope and resumption state.
