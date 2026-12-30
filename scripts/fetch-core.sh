#!/usr/bin/env bash
set -euo pipefail
umask 077
version=1.4.0
case "$(uname -m)" in
  x86_64) target=x86_64-unknown-linux-gnu; digest=e58c4731a9825bb2e0d0a63108c055cc809d8130558592602ff8068750027f52 ;;
  aarch64) target=aarch64-unknown-linux-gnu; digest=d8d558b280e809d80ceffa411dd0fa5317c6b26da389fdd42c9f82202b1b7ceb ;;
  armv7l) target=armv7-unknown-linux-gnueabihf; digest=0105c5ff920b9044df3b7ea9ca5faa46806780b08e2445dae5186106354e85e3 ;;
  *) echo 'No verified upstream mail core for this architecture' >&2; exit 1 ;;
esac
tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT
curl -fsSL --proto '=https' --proto-redir '=https' --retry 2 --max-time 600 -o "$tmp/core.tar.gz" "https://github.com/stalwartlabs/stalwart/releases/download/v$version/stalwart-$target.tar.gz"
(cd "$tmp"; printf '%s  core.tar.gz\n' "$digest" | sha256sum --check -; tar xzf core.tar.gz stalwart)
install -m 0755 "$tmp/stalwart" /usr/local/lib/jhmail/stalwart.new
/usr/local/lib/jhmail/stalwart.new --version | grep -F "$version"
mv -f /usr/local/lib/jhmail/stalwart.new /usr/local/lib/jhmail/stalwart
