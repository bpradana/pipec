#!/bin/sh
set -eu

prefix=${PREFIX:-"$HOME/.local"}
cd "$(dirname "$0")"
if [ -f ./go.mod ]; then
  mkdir -p bin
  go build -trimpath -o bin/pipec .
  binary=bin/pipec
else
  binary=./pipec
fi
mkdir -p "$prefix/bin"
install -m 755 "$binary" "$prefix/bin/pipec"
if command -v pc >/dev/null 2>&1 || [ -e "$prefix/bin/pc" ] || [ -L "$prefix/bin/pc" ]; then
  echo "Skipping shortcut because pc already exists" >&2
else
  ln -s pipec "$prefix/bin/pc"
fi
mkdir -p "$prefix/share/man/man1" "$prefix/share/bash-completion/completions" "$prefix/share/zsh/site-functions" "$prefix/share/fish/vendor_completions.d"
"$prefix/bin/pipec" man > "$prefix/share/man/man1/pipec.1"
"$prefix/bin/pipec" completion bash > "$prefix/share/bash-completion/completions/pipec"
"$prefix/bin/pipec" completion zsh > "$prefix/share/zsh/site-functions/_pipec"
"$prefix/bin/pipec" completion fish > "$prefix/share/fish/vendor_completions.d/pipec.fish"
echo "Installed $prefix/bin/pipec"
