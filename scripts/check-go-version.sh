#!/usr/bin/env bash
# Verifies that the Go requirement stated in README.md matches the go
# directive in go.mod (BLD-8/10.10).
set -eu

go_mod="$(grep -E '^go [0-9]+\.[0-9]+' go.mod | awk '{print $2}' | cut -d. -f1-2)"
readme="$(grep -oE 'Go [0-9]+\.[0-9]+ or newer' README.md | head -1 | awk '{print tolower($2)}')"

if [ -z "$go_mod" ]; then
    echo "could not read the go directive from go.mod" >&2
    exit 1
fi
if [ "$readme" != "$go_mod" ]; then
    echo "README.md states '$readme' but go.mod requires '$go_mod' — update README.md" >&2
    exit 1
fi
echo "README Go version matches go.mod ($go_mod)"
