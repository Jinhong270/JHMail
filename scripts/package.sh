#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 022
version=${1:-v1.0.0}
[[ $version =~ ^v[0-9][0-9A-Za-z.+-]*$ ]] || { echo 'Invalid version tag' >&2; exit 1; }
out="dist/$version"
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT

for arch in amd64 arm64 armv7 riscv64; do
  name="JHMail-$version-linux-$arch"
  bin="build/linux-$arch/jhmail"
  install -m 0755 "$bin" "$out/$name"
  if [[ $arch == riscv64 ]]; then name+=-web; fi
  dir="$tmp/$name"
  install -Dm755 "$bin" "$dir/$bin"
  install -m 0644 LICENSE NOTICE THIRD_PARTY_NOTICES "$dir/"
  if [[ $arch != riscv64 ]]; then
    install -m 0644 SECURITY.md "$dir/"
    install -Dm644 -t "$dir/docs" docs/{DEPLOYMENT,OPERATIONS,PERFORMANCE}.md
    install -Dm755 -t "$dir/scripts" scripts/{install,fetch-core}.sh
    install -Dm755 -t "$dir/deploy" deploy/{renew,volume,jhmail-admin,jhmail-backup,jhmail-restore}
    install -m 0644 -t "$dir/deploy" deploy/{configure.py,guard.nft,unbound.conf,jhmail-renew.timer} \
      deploy/jhmail-{challenge,core,dns,guard,renew,volume,web}.service
  fi
  tar -C "$tmp" --sort=name --mtime="@${SOURCE_DATE_EPOCH:-0}" --owner=0 --group=0 --numeric-owner \
    -cf - "$name" | gzip -n > "$out/$name.tar.gz"
done
