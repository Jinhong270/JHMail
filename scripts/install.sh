#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID -eq 0 ]] || { echo 'Run as root' >&2; exit 1; }
lib=/usr/local/lib/jhmail
data=/var/lib/jhmail
bin=/usr/local/bin/jhmail
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64) arch=arm64 ;;
  armv7l) arch=armv7 ;;
  *) echo 'Unsupported complete system architecture' >&2; exit 1 ;;
esac

program="build/linux-$arch/jhmail"

files(){
  install -d -m 0755 "$lib" /usr/local/share/jhmail /usr/local/sbin /usr/local/bin
  install -m 0755 "$program" "$bin.new"
  mv -f "$bin.new" "$bin"
  install -m 0644 LICENSE NOTICE THIRD_PARTY_NOTICES /usr/local/share/jhmail/
  install -m 0644 deploy/guard.nft deploy/configure.py "$lib/"
  install -m 0644 deploy/unbound.conf /etc/unbound/jhmail.conf
  install -m 0755 deploy/volume deploy/renew "$lib/"
  install -m 0755 deploy/jhmail-admin deploy/jhmail-backup deploy/jhmail-restore /usr/local/sbin/
  install -m 0644 deploy/*.service deploy/*.timer /etc/systemd/system/
  systemctl daemon-reload
}

prepare(){
  : "${JHMAIL_DOMAIN:?Supply JHMAIL_DOMAIN}"
  local domain="$JHMAIL_DOMAIN"
  [[ "$domain" =~ ^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$ ]] && (( ${#domain}<240 )) || { echo 'Invalid domain' >&2; exit 1; }
  for path in /etc/jhmail /var/lib/jhmail /var/lib/jhmail.luks /dev/mapper/jhmail "$bin" "$lib" /etc/unbound/jhmail.conf; do
    if [[ -e "$path" || -L "$path" ]]; then echo "Existing path: $path" >&2; exit 1; fi
  done
  for cmd in curl python3 openssl cryptsetup fallocate nft certbot unbound unbound-checkconf age runuser flock sha256sum mkfs.ext4 findmnt mountpoint; do
    command -v "$cmd" >/dev/null || { echo "Missing $cmd" >&2; exit 1; }
  done
  python3 -I -c 'import sqlite3,sys; sys.exit(sys.version_info < (3, 10))'
  test -s "$program" || { echo "Missing $program" >&2; exit 1; }
  for path in deploy/*.service deploy/*.timer; do
    if systemctl cat "${path##*/}" >/dev/null 2>&1; then echo "Existing systemd unit: $path" >&2; exit 1; fi
  done
  for path in /usr/local/sbin/jhmail-{admin,backup,restore} /usr/local/share/jhmail /var/lib/unbound/jhmail; do
    if [[ -e "$path" || -L "$path" ]]; then echo "Existing path: $path" >&2; exit 1; fi
  done
  test -f /usr/share/dns/root.key && test -f /usr/share/dns/root.hints || exit 1
  if nft list table inet jhmail >/dev/null 2>&1; then echo 'Existing firewall table' >&2; exit 1; fi
  for name in jhmail jhmail-web jhmail-dns; do
    if getent passwd "$name" >/dev/null || getent group "$name" >/dev/null; then echo "Existing account: $name" >&2; exit 1; fi
  done
  useradd --system --no-create-home --user-group --home-dir /nonexistent --shell /usr/sbin/nologin jhmail
  groupadd --system jhmail-web
  groupadd --system jhmail-dns
  files
  bash scripts/fetch-core.sh
  install -d -m 0700 /etc/jhmail
  printf 'JHMAIL_DOMAIN=%s\nJHMAIL_WEB=mail.%s\nSTALWART_HOSTNAME=smtp.%s\nJHMAIL_IMAP=imap.%s\n' "$domain" "$domain" "$domain" "$domain" >/etc/jhmail/site.env
  "$lib/volume" init "${JHMAIL_VOLUME_MIB:-3072}"
  systemctl enable --now jhmail-volume
  mountpoint -q "$data"
  chmod 0711 "$data"
  install -d -m 0700 -o jhmail -g jhmail "$data/core"
  install -d -m 0700 -o jhmail -g jhmail-web "$data/web"
  install -d -m 0750 -o root -g jhmail "$data/tls"
  install -d -m 0700 "$data/acme"
  install -d -m 0755 "$data/challenges" "$data/challenges/.well-known" "$data/challenges/.well-known/acme-challenge"
  install -d -m 0700 -o jhmail -g jhmail-dns /var/lib/unbound/jhmail
  install -m 0600 -o jhmail -g jhmail-dns /usr/share/dns/root.key /var/lib/unbound/jhmail/root.key
  unbound-checkconf /etc/unbound/jhmail.conf
  nft -c -f "$lib/guard.nft"
  systemctl enable --now jhmail-guard jhmail-dns
  for unit in jhmail-guard jhmail-volume jhmail-dns; do systemctl is-active "$unit"; done
}

ready(){
  source /etc/jhmail/site.env
  for unit in jhmail-volume jhmail-guard jhmail-dns jhmail-core jhmail-web; do systemctl is-active "$unit"; done
  curl --noproxy '*' --retry 40 --retry-connrefused --retry-delay 2 --max-time 5 --retry-max-time 100 -fs -o /dev/null http://127.0.0.1:18080/healthz/ready
  curl --noproxy '*' --retry 8 --retry-connrefused --retry-delay 1 --max-time 5 --resolve "$JHMAIL_WEB:443:127.0.0.1" -fsS -o /dev/null "https://$JHMAIL_WEB/"
  systemctl is-active jhmail-core
  systemctl is-active jhmail-web
}

activate(){
  source /etc/jhmail/site.env
  mountpoint -q "$data"
  if [[ -e "$data/core/config.json" || -e "$data/core/core.db" ]]; then echo 'Already initialized' >&2; exit 1; fi
  if [[ ! -s "$data/tls/privkey.pem" ]]; then
    systemctl start jhmail-challenge
    trap 'systemctl stop jhmail-challenge' EXIT
    "$lib/renew"
    systemctl stop jhmail-challenge
    trap - EXIT
  fi
  (cd "$data/core"; runuser -u jhmail -- python3 -I "$lib/configure.py" init "$JHMAIL_DOMAIN" "$STALWART_HOSTNAME" "$JHMAIL_WEB" "$JHMAIL_IMAP")
  systemctl enable --now jhmail-core jhmail-web jhmail-renew.timer
  ready
  echo 'Ready. Set the administrator password with jhmail-admin reset.'
}

case "${1:-install}" in
  prepare) prepare ;;
  activate) activate ;;
  install) prepare; activate ;;
  check) ready ;;
  upgrade)
    exec 9>/run/lock/jhmail-maintenance.lock
    flock -n 9
    mountpoint -q "$data"
    test "$(findmnt -nro SOURCE "$data")" = /dev/mapper/jhmail
    test -s "$data/core/core.db"
    test -s "$data/core/config.json"
    test -x "$lib/stalwart"
    test -s "$program" || { echo "Missing $program" >&2; exit 1; }
    for path in "$data/core" "$data/web" /var/lib/unbound/jhmail; do
      [[ $(stat -c %U "$path") == jhmail ]] || { echo 'Service account mismatch. Follow the migration steps in docs/OPERATIONS.md.' >&2; exit 1; }
    done
    nft -c -f deploy/guard.nft
    unbound-checkconf deploy/unbound.conf
    files
    nft -c -f "$lib/guard.nft"
    unbound-checkconf /etc/unbound/jhmail.conf
    systemctl reload jhmail-guard
    systemctl restart jhmail-dns jhmail-core jhmail-web
    ready
    ;;
  *) echo 'Usage: install.sh install|prepare|activate|upgrade|check' >&2; exit 1 ;;
esac
