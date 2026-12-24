#!/bin/sh
# `make install`: prepare this machine for Context Forge development.
#
# It detects what is already present and installs only what is missing, so the
# development workflow (`make dev`, `make check`, `make build`, `make gate`) can
# run afterwards:
#
#   * git, make, curl        - the build workflow itself
#   * Go                     - builds ctxforge and the pinned `make tools` tools
#   * Node.js + npm (nvm)    - builds the Svelte UI
#   * tesseract              - the default image→text OCR engine
#   * Docker + Compose       - optional; only needed for a local Qdrant
#
# It is idempotent and non-interactive where possible: a tool already on PATH is
# left untouched, and nothing is removed or upgraded that this script did not
# install. Docker is optional — if it cannot be installed the script carries on,
# because the default retrieval path uses SQLite. The local LLM and the paid
# vision OCR are configured in the app, not installed here.
#
# It never runs the project's code; it only prepares the toolchain.
set -eu

# Always run from the repository root, wherever make was invoked.
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

say() { printf '%s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
have() { command -v "$1" >/dev/null 2>&1; }

OS=$(uname -s)   # Darwin or Linux
ARCH=$(uname -m) # x86_64, aarch64, arm64

# Use sudo only when we are not already root.
if [ "$(id -u)" -eq 0 ]; then
	SUDO=""
elif have sudo; then
	SUDO="sudo"
else
	SUDO=""
fi

# ---------------------------------------------------------------------------
# Detect the package manager (and, on macOS, Homebrew).
# ---------------------------------------------------------------------------

PM=""
if have brew; then
	PM=brew
elif have apt-get; then
	PM=apt
elif have dnf; then
	PM=dnf
elif have yum; then
	PM=yum
elif have pacman; then
	PM=pacman
elif have apk; then
	PM=apk
fi

ensure_brew() {
	[ "$OS" = Darwin ] || return 0
	if have brew; then
		return 0
	fi
	say "Homebrew not found; installing it (macOS may ask for your password)..."
	/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
	# Make brew available to this shell.
	for p in /opt/homebrew/bin/brew /usr/local/bin/brew; do
		if [ -x "$p" ]; then
			eval "$("$p" shellenv)"
			break
		fi
	done
}

# pm_install <label> <pkg>...
pm_install() {
	label=$1
	shift
	say "Installing ${label} with ${PM}..."
	case "$PM" in
	brew) brew install "$@" ;;
	apt)
		$SUDO apt-get update -y
		$SUDO apt-get install -y "$@"
		;;
	dnf) $SUDO dnf install -y "$@" ;;
	yum) $SUDO yum install -y "$@" ;;
	pacman) $SUDO pacman -Sy --noconfirm "$@" ;;
	apk) $SUDO apk add --no-cache "$@" ;;
	*)
		warn "no known package manager; install ${label} yourself."
		return 1
		;;
	esac
}

# ---------------------------------------------------------------------------
# git, make, curl — the workflow itself.
# ---------------------------------------------------------------------------

ensure_git() {
	if have git; then
		say "git: $(git --version)"
		return 0
	fi
	if [ "$OS" = Darwin ] && have xcode-select; then
		say "Installing the Xcode command line tools (provides git and make)..."
		xcode-select --install || true
	fi
	pm_install git git || warn "could not install git automatically"
}

ensure_make() {
	if have make; then
		say "make: $(make --version 2>/dev/null | head -n1)"
		return 0
	fi
	if [ "$OS" = Darwin ] && have xcode-select; then
		xcode-select --install || true
	fi
	pm_install make make || warn "could not install make automatically"
}

ensure_curl() {
	if have curl; then
		return 0
	fi
	pm_install curl curl || warn "could not install curl automatically"
}

# ---------------------------------------------------------------------------
# Go — builds the binary and the pinned gate tools.
# ---------------------------------------------------------------------------

install_go_tarball() {
	ver=$(curl -fsSL 'https://go.dev/VERSION?m=text' 2>/dev/null | head -n1)
	if [ -z "$ver" ]; then
		warn "could not determine the latest Go release"
		return 1
	fi
	case "$ARCH" in
	x86_64 | amd64) garch=amd64 ;;
	aarch64 | arm64) garch=arm64 ;;
	*)
		warn "unsupported architecture ${ARCH} for the Go tarball"
		return 1
		;;
	esac
	url="https://go.dev/dl/${ver}.linux-${garch}.tar.gz"
	say "Downloading ${url}"
	tmp=$(mktemp -d)
	if ! curl -fsSL "$url" -o "$tmp/go.tgz"; then
		warn "download failed: ${url}"
		rm -rf "$tmp"
		return 1
	fi
	$SUDO rm -rf /usr/local/go
	$SUDO tar -C /usr/local -xzf "$tmp/go.tgz"
	rm -rf "$tmp"
	PATH="/usr/local/go/bin:$PATH"
	export PATH
	# Persist for future shells, once.
	if ! grep -q '/usr/local/go/bin' "$HOME/.profile" 2>/dev/null; then
		printf 'export PATH="/usr/local/go/bin:$PATH"\n' >>"$HOME/.profile"
	fi
	say "Installed ${ver} to /usr/local/go"
}

ensure_go() {
	if have go; then
		say "go: $(go version)"
		return 0
	fi
	say "Go not found."
	if [ "$PM" = brew ]; then
		pm_install go go || warn "could not install Go automatically"
		return 0
	fi
	# On Linux the official tarball is more reliable than a distro package,
	# whose Go can be older than the 1.21 GOTOOLCHAIN needs to fetch go.mod's
	# pinned toolchain.
	install_go_tarball || warn "could not install Go automatically; see https://go.dev/dl/"
}

# ---------------------------------------------------------------------------
# Node.js + npm, via nvm.
# ---------------------------------------------------------------------------

NVM_DIR="${NVM_DIR:-$HOME/.nvm}"
NVM_VERSION="${NVM_VERSION:-v0.40.1}"

ensure_node() {
	if have node && have npm; then
		say "node: $(node -v), npm: $(npm -v)"
		return 0
	fi
	say "Node.js/npm not found; installing nvm and the Node LTS release."
	if [ ! -s "$NVM_DIR/nvm.sh" ]; then
		# The nvm installer appends its loader to the shell profile itself.
		curl -fsSL "https://raw.githubusercontent.com/nvm-sh/nvm/${NVM_VERSION}/install.sh" | sh
	fi
	if [ ! -s "$NVM_DIR/nvm.sh" ]; then
		warn "nvm did not install; install Node.js yourself"
		return 1
	fi
	# shellcheck disable=SC1091
	. "$NVM_DIR/nvm.sh"
	nvm install --lts
	nvm alias default 'lts/*'
	say "node: $(node -v), npm: $(npm -v)"
}

# ---------------------------------------------------------------------------
# tesseract — the default local image→text OCR engine.
# ---------------------------------------------------------------------------

# Image uploads are turned into searchable text by the local OCR engine, which
# is tesseract. It needs no model and no network, so `make install` installs it
# (with English language data) rather than leaving image support silently
# broken. The local-LLM vision model and the paid vision OCR are optional and
# configured in the app, not installed here.
ensure_tesseract() {
	if have tesseract; then
		say "tesseract: $(tesseract --version 2>/dev/null | head -n1)"
		return 0
	fi
	case "$PM" in
	brew) pm_install tesseract tesseract || warn "could not install tesseract automatically" ;;
	apt) pm_install tesseract tesseract-ocr tesseract-ocr-eng || warn "could not install tesseract automatically" ;;
	dnf) pm_install tesseract tesseract tesseract-langpack-eng || warn "could not install tesseract automatically" ;;
	yum) pm_install tesseract tesseract tesseract-langpack-eng || warn "could not install tesseract automatically" ;;
	pacman) pm_install tesseract tesseract tesseract-data-eng || warn "could not install tesseract automatically" ;;
	apk) pm_install tesseract tesseract-ocr tesseract-ocr-data-eng || warn "could not install tesseract automatically" ;;
	*) warn "no known package manager; install tesseract yourself for image OCR" ;;
	esac
}

# ---------------------------------------------------------------------------
# Docker + Compose — optional, only for a local Qdrant.
# ---------------------------------------------------------------------------

ensure_docker() {
	if have docker; then
		say "docker: $(docker --version)"
		if docker compose version >/dev/null 2>&1; then
			say "docker compose: $(docker compose version --short 2>/dev/null || echo present)"
		else
			warn "the docker compose plugin is missing; install it for 'make qdrant-up'"
		fi
		return 0
	fi
	say "Docker not found. It is optional: without it the default retrieval path uses SQLite."
	case "$OS" in
	Darwin)
		if [ "$PM" = brew ]; then
			brew install --cask docker || warn "could not install Docker Desktop"
			say "Open Docker Desktop once to finish the install."
		else
			warn "install Docker Desktop from https://docs.docker.com/desktop/ yourself"
		fi
		;;
	*)
		say "Installing Docker Engine via the official convenience script..."
		if curl -fsSL https://get.docker.com | $SUDO sh; then
			$SUDO systemctl enable --now docker 2>/dev/null || true
			$SUDO usermod -aG docker "${USER:-$(id -un)}" 2>/dev/null || true
			say "Docker installed. Log out and back in for the docker group to apply."
		else
			warn "could not install Docker; 'make qdrant-up' will be unavailable"
		fi
		;;
	esac
}

# ---------------------------------------------------------------------------
# Run.
# ---------------------------------------------------------------------------

say "Preparing this machine for Context Forge development (${OS}/${ARCH})."
if [ -n "$PM" ]; then
	say "Package manager: ${PM}"
fi
say ""

ensure_brew
ensure_git
ensure_make
ensure_curl
ensure_go
ensure_node
ensure_tesseract
ensure_docker

say ""
# The last mile: the pinned Go tools and the web dependencies, so `make check`
# and `make dev` work right away. Both are safe to skip when a prerequisite is
# unexpectedly missing.
if have go; then
	say "Installing the pinned Go tools (golangci-lint, deadcode, govulncheck, air)..."
	make tools || warn "'make tools' failed; re-run it after fixing the error above."
else
	warn "Go is still missing; skipping 'make tools'."
fi

if have npm; then
	say "Installing web dependencies..."
	# `npm ci` installs exactly the committed lockfile and never rewrites it, so
	# a machine with a newer npm cannot drift the lockfile out of the repo.
	(cd web && npm ci --no-audit --no-fund) || warn "'npm ci' failed; run 'make web' later."
else
	warn "npm is still missing; skipping 'npm ci'."
fi

say ""
say "Done. Next steps:"
say "  make check     # lint + Go tests + frontend tests"
say "  make build     # the ctxforge binary (UI + Go) into build/"
say "  make dev       # backend + live-reload UI (add PROJECT=/path to target one)"
say "  make qdrant-up # optional local Qdrant, only if you enabled it in ctxforge.config.json"
