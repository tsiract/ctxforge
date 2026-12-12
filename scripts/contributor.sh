#!/usr/bin/env sh
# `make contributor` — ask which AI tool you use, install the ctxforge-analyze
# skill for it, and keep that tool's directory out of version control.
#
# It is intentionally dependency-light (POSIX sh + the ctxforge CLI) so it works
# on a fresh checkout with only Go installed.
set -eu

cd "$(dirname "$0")/.."
CTXFORGE="go run ./cmd/ctxforge"

if ! command -v go >/dev/null 2>&1; then
  echo "Go is required to run 'make contributor'." >&2
  exit 1
fi

echo "Context Forge — contributor setup"
echo "Install the ctxforge-analyze skill for the AI tool you use."
echo

list="$(mktemp)"
detect="$(mktemp)"
trap 'rm -f "$list" "$detect"' EXIT

"$CTXFORGE" agents list >"$list"
"$CTXFORGE" agents detect >"$detect" 2>/dev/null || :

ids="$(awk -F'"' '/"id":/ {print $4}' "$list")"
dirs="$(awk -F'"' '/"project_skill_directory":/ {print $4}' "$list")"
detected="$(awk -F'"' '/"id":/ {id=$4} /"installed_evidence": true/ {print id}' "$detect")"

echo "Documented tools:"
for id in $ids; do
  mark=""
  case " $detected " in *" $id "*) mark=" (detected on this machine)";; esac
  printf '  - %s%s\n' "$id" "$mark"
done
echo

printf 'Which AI tool do you use? Enter its id: '
read -r tool

case " $ids " in
  *" $tool "*) ;;
  *) echo "Unknown tool: $tool" >&2; exit 1 ;;
esac

echo
echo "Installing the ctxforge-analyze skill for '$tool'…"
"$CTXFORGE" agents install --agent "$tool"
echo

# Find the selected tool's project directory (Nth id pairs with the Nth dir).
dir=""
i=0
for id in $ids; do
  i=$((i + 1))
  if [ "$id" = "$tool" ]; then
    dir="$(printf '%s\n' $dirs | sed -n "${i}p")"
    break
  fi
done

if [ -n "$dir" ]; then
  # Copilot shares .github with CI, so only its skills are ignored; every other
  # tool directory is ignored wholesale.
  if [ "$dir" = ".github" ]; then
    ignore="/.github/skills/"
  else
    ignore="/$dir/"
  fi
  if ! grep -qxF "$ignore" .gitignore 2>/dev/null; then
    {
      echo ""
      echo "# Added by 'make contributor' for '$tool'."
      echo "$ignore"
    } >>.gitignore
    echo "Added '$ignore' to .gitignore"
  else
    echo "'$ignore' is already gitignored"
  fi
fi

echo
echo "Done. Review the installed files under '$dir/skills/ctxforge-analyze'."
