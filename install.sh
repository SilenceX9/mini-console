#!/bin/sh
# mini-console installer for Apple Silicon Macs. No sudo. Run it again to upgrade; your data stays.
#   curl -fsSL https://github.com/OWNER/mini-console/releases/latest/download/install.sh | sh
set -eu
main() {
  repo="${MINI_CONSOLE_REPO:-OWNER/mini-console}"
  base="${MINI_CONSOLE_URL:-https://github.com/$repo/releases/latest/download}"
  file=mini-console-darwin-arm64.tar.gz
  die() { echo "mini-console: $1" >&2; exit 1; }

  [ "$(uname -s)" = Darwin ] || die "this runs on macOS only"
  # uname says x86_64 inside a Rosetta shell
  [ "$(sysctl -n hw.optional.arm64 2>/dev/null || echo 0)" = 1 ] || die "this needs an Apple Silicon Mac"
  [ "$(id -u)" != 0 ] || die "run it as your own user, without sudo"
  [ "$(sw_vers -productVersion | cut -d. -f1)" -ge 13 ] || die "this needs macOS 13 or newer"

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  echo "Downloading mini-console..."
  curl -fsSL --retry 3 "$base/$file" -o "$tmp/$file" || die "download failed: $base/$file"
  curl -fsSL --retry 3 "$base/$file.sha256" -o "$tmp/sum" || die "download failed: $base/$file.sha256"
  want=$(cut -d' ' -f1 "$tmp/sum")
  got=$(shasum -a 256 "$tmp/$file" | cut -d' ' -f1)
  [ -n "$want" ] && [ "$want" = "$got" ] || die "checksum mismatch, nothing was installed"
  tar -xzf "$tmp/$file" -C "$tmp" mini-console
  "$tmp/mini-console" install
}
main "$@"
