#!/usr/bin/env bash
# Local, non-root installation. Does not modify .bashrc.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
binary=0
force=0
for arg in "$@"; do
    case "$arg" in
        --binary) binary=1 ;;
        --force) force=1 ;;
        --help|-h)
            printf '%s\n' 'Usage: ./install.sh [--binary] [--force]' 'Default: build the source with Go 1.22+ using Go modules (or bundled dependencies when present).' '--binary installs the bundled Linux x86-64 executable instead.'
            exit 0 ;;
        *) printf 'Unknown option: %s\n' "$arg" >&2; exit 1 ;;
    esac
done
[[ "$(uname -s)" == Linux ]] || { echo "AliasForge v0.1 supports Linux only." >&2; exit 1; }
dest="$HOME/.local/bin/aliasforge"
if [[ -L "$dest" ]]; then
    echo "Refusing to overwrite symlink: $dest" >&2
    exit 1
fi
if [[ -e "$dest" && "$force" == 0 ]]; then
    echo "Already exists: $dest (use --force for an intentional replacement)" >&2
    exit 1
fi
mkdir -p -- "$HOME/.local/bin"
if [[ "$binary" == 1 ]]; then
    [[ "$(uname -m)" == x86_64 ]] || { echo "Bundled binary requires x86-64; install from source instead." >&2; exit 1; }
    [[ -f bin/aliasforge-linux-amd64 ]] || { echo "No bundled executable found. Build from source or download a matching CI/release binary into bin/." >&2; exit 1; }
    install -m 0755 -- bin/aliasforge-linux-amd64 "$dest"
else
    command -v go >/dev/null || { echo "Go 1.22+ is required, or use ./install.sh --binary on x86-64." >&2; exit 1; }
    tmp="$(mktemp -d)"
    trap 'rm -rf -- "$tmp"' EXIT
    module_mode=readonly
    if [[ -f vendor/modules.txt ]]; then module_mode=vendor; fi
    GOTOOLCHAIN=local CGO_ENABLED=0 go build -mod="$module_mode" -buildvcs=false -trimpath -o "$tmp/aliasforge" .
    install -m 0755 -- "$tmp/aliasforge" "$dest"
fi
printf 'Installed %s\n' "$dest"
printf '%s\n' 'Enable integration: ~/.local/bin/aliasforge init' 'Run the builder:    ~/.local/bin/aliasforge'
if [[ ":$PATH:" != *":$HOME/.local/bin:"* ]]; then
    printf '%s\n' 'For this terminal, run: export PATH="$HOME/.local/bin:$PATH"'
fi
