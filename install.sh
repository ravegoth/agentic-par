#!/bin/sh
# Install the latest par release (Linux, macOS).
#   curl -fsSL https://raw.githubusercontent.com/ravegoth/agentic-par/main/install.sh | sh
# Env: PAR_VERSION=v1.2.0 to pin, PAR_INSTALL_DIR=~/.local/bin by default.
set -eu
REPO=ravegoth/agentic-par
DIR=${PAR_INSTALL_DIR:-$HOME/.local/bin}
case "$(uname -s)" in Linux) os=linux ;; Darwin) os=darwin ;; *) echo "par: unsupported OS $(uname -s); on Windows use install.ps1" >&2; exit 1 ;; esac
case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; arm64|aarch64) arch=arm64 ;; *) echo "par: unsupported CPU $(uname -m)" >&2; exit 1 ;; esac
ver=${PAR_VERSION:-$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" | sed 's#.*/##')}
name="par_${ver}_${os}_${arch}"
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
base="https://github.com/$REPO/releases/download/$ver"
curl -fsSL -o "$tmp/$name.tar.gz" "$base/$name.tar.gz"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt"
want=$(grep " $name.tar.gz\$" "$tmp/checksums.txt" | cut -d' ' -f1)
if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/$name.tar.gz" | cut -d' ' -f1); else got=$(shasum -a 256 "$tmp/$name.tar.gz" | cut -d' ' -f1); fi
[ -n "$want" ] && [ "$want" = "$got" ] || { echo "par: checksum mismatch, aborting" >&2; exit 1; }
tar -xzf "$tmp/$name.tar.gz" -C "$tmp"
mkdir -p "$DIR"
install -m 755 "$tmp/$name/par" "$DIR/par"
echo "installed $("$DIR/par" version) to $DIR/par"
case ":$PATH:" in *":$DIR:"*) ;; *) echo "note: add $DIR to your PATH" ;; esac
