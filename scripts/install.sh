#!/usr/bin/env bash
# Build omalearn into ~/.local/bin and add it to the Omarchy app launcher.
# Usage: bash scripts/install.sh [--no-launcher]
# OMALEARN_BIN_DIR overrides the install directory (default ~/.local/bin).
set -euo pipefail
cd "$(dirname "$0")/.."

# Go: the first candidate that actually runs. `command -v go` can be mise's
# shim, which only errors when no global mise version is set.
GO=()
try_go() { if "$@" version >/dev/null 2>&1; then GO=("$@"); fi; }
if c=$(command -v go); then try_go "$c"; fi
if ((${#GO[@]} == 0)) && command -v mise >/dev/null; then
  if d=$(mise where go 2>/dev/null) && [[ -n $d ]]; then try_go "$d/bin/go"; fi
  ((${#GO[@]})) || try_go mise exec go -- go
fi
((${#GO[@]})) || { echo "No working Go found (tried go on PATH, \$(mise where go)/bin/go, mise exec go -- go). Install it with: omarchy-install-dev-env go" >&2; exit 1; }
echo "Go: ${GO[*]}"
command -v bwrap >/dev/null || echo "warning: bubblewrap missing (sudo pacman -S bubblewrap); practice steps need it"

BIN_DIR=${OMALEARN_BIN_DIR:-$HOME/.local/bin}
[[ $BIN_DIR != / ]] && BIN_DIR=${BIN_DIR%/}
mkdir -p "$BIN_DIR"
"${GO[@]}" build -trimpath -ldflags "-s -w" -o "$BIN_DIR/omalearn" .
"$BIN_DIR/omalearn" --version

if [[ ${1:-} != --no-launcher ]]; then
  if command -v omarchy-tui-install >/dev/null; then
    omarchy-tui-install omalearn "$BIN_DIR/omalearn" tile "$PWD/assets/omalearn.svg"
    echo "launcher entry added: Super+Space → omalearn"
  else
    echo "warning: omarchy-tui-install not found; skipping app-launcher entry (pass --no-launcher to suppress)"
  fi
fi

case ":${PATH:-}:" in
  *":${BIN_DIR}:"*) ;;
  *)
    echo "note: $BIN_DIR is not on your PATH; add it (export PATH=\"$BIN_DIR:\$PATH\") or run $BIN_DIR/omalearn"
    ;;
esac
