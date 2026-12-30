# Deploy JHMail

## Check the host

Use a dedicated glibc Linux host with systemd, Bash, cgroup v2, nftables, working loop devices, dm-crypt and ext4. A single vCPU and roughly 1 GiB RAM were used for verification. Budget extra memory for password hashing, concurrent mail, upgrades and maintenance. Use encrypted swap or keep swap off. A container that cannot mount a LUKS mapping is unsuitable.

The verified environment used Ubuntu 24.04 LTS on AMD64. Debian 12 and 13 are installation targets with the same package and directory layout. Their runtime behavior and the ARM targets still require independent verification. The installer expects Python 3.10+, OpenSSL 3, `/usr/sbin/unbound`, `/usr/sbin/nft`, `/usr/share/dns/root.key` and `/usr/share/dns/root.hints`. Check those paths and any distribution-specific AppArmor or SELinux denials before using a different layout. Keep the host security policy enabled.

Start with a clean mail host. These scripts do not import or erase an existing mail system. Inventory services and volumes before reserving the ports. Keep a separate working SSH session during network changes.

```sh
uname -m
free -h
df -h /var/lib
ss -ltnup
timedatectl status
systemctl --failed
```

The sample 3,072 MiB volume requires more than 4,608 MiB free in `/var/lib` at creation. The first amount is reserved up front. Allow additional space for software, backups, the filesystem journal and future data growth. The volume is not automatically resized.

On Debian-family hosts, install prerequisites as root. Review the package transaction and the distribution's default Unbound service before installing on a host that already provides DNS.

```sh
apt-get update
apt-get install --no-install-recommends ca-certificates curl openssl python3 cryptsetup \
  e2fsprogs util-linux nftables unbound dns-root-data certbot age tar gzip dnsutils
```

JHMail runs its own Unbound instance on loopback port 15353. Leave any resolver serving the host in place. On a fresh system, if the newly installed distribution-wide Unbound unit is unused, it can be disabled separately. Avoid two daemons writing the same trust anchor. The package Certbot timer does not manage JHMail's private ACME directory.

## Plan DNS and networking

The installer uses three hostnames beneath one lowercase ASCII domain. Replace every example below, including the documentation-only IPv4 address. Keep each mail host DNS-only in Cloudflare. HTTP proxying can interfere with certificate challenges and source-IP limits. Preserve unrelated DNS records.

| Owner relative to the zone | Type | Example value |
| --- | --- | --- |
| `mail` | A | `192.0.2.10` |
| `smtp` | A | `192.0.2.10` |
| `imap` | A | `192.0.2.10` |
| `@` | MX | `10 smtp.example.org.` |
| `@` | TXT | `v=spf1 ip4:192.0.2.10 -all` |
| `smtp` | TXT | `v=spf1 a -all` |
| `_dmarc` | TXT | `v=DMARC1; p=none; rua=mailto:postmaster@example.org` |
| `_imaps._tcp` | SRV | `0 1 993 imap.example.org.` |
| `_submissions._tcp` | SRV | `0 1 465 smtp.example.org.` |
| `_submission._tcp` | SRV | `0 1 587 smtp.example.org.` |

Publish only one SPF policy per owner. Merge all authorized senders into that policy. The strict SPF example assumes a single sending IPv4 address. Preserve an existing valid DMARC policy. On a new domain, monitor alignment before moving to quarantine or reject. The DNS table omits DKIM until the server has generated its unique key. Keep an old selector while messages signed by it may still be in transit.

The mail listeners in this profile use IPv4. Do not publish AAAA until IPv6 routing, firewall policy, SMTP and IMAP listeners, TLS, DNS and return delivery have all been configured and verified. The SMTP greeting and outgoing identity should be `smtp.example.org`. Reverse DNS is controlled by the IP provider. Some receivers may filter or reject mail from a host without a matching PTR.

| Traffic | TCP ports or protocols |
| --- | --- |
| Internet to host | 25, 80, 143, 443, 465, 587, 993 |
| Host to Internet | TCP 25, 80 and 443, UDP and TCP 53 for recursive DNS, host time synchronization |
| Loopback only | TCP 18080 for JMAP, TCP 18181 during setup or recovery, UDP and TCP 15353 for DNS |

Allow these flows in the provider and local firewall. Preserve SSH on its current port. The installer only manages the `inet jhmail` table for service-specific egress and loopback access. It does not reset the host INPUT chain. Never forward the private endpoints through another web server. Ensure SSH forwarding privileges are limited to trusted administrators. Check that the provider permits outbound SMTP and that any CAA policy permits Let's Encrypt.

## Build and transfer

For a prebuilt release, extract the matching Linux deployment archive into a fresh root-only staging directory and go to **Prepare and activate**. The executable contains the web interface. `/var/lib/jhmail/web` stores runtime state only.

For a source build, use a trusted checkout with Go 1.27+ and Bash. Select the actual target CPU.

```sh
make verify
bash scripts/build.sh amd64
tar -czf jhmail-deploy.tar.gz build/linux-amd64/jhmail deploy scripts/install.sh scripts/fetch-core.sh LICENSE NOTICE THIRD_PARTY_NOTICES
sha256sum jhmail-deploy.tar.gz
```

For other supported hosts use `arm64` or `armv7` in both commands. `make all` also builds the standalone web component for `riscv64`. The full installer will stop on that target. No Rust toolchain, Node.js, container engine or browser dependency is needed on the server.

Transfer the archive over authenticated SSH. Verify the SHA-256 digest against the trusted build machine, then extract into a new root-only staging directory. Run installation commands there. Source and sample configuration contain no production login, IP or private key.

## Prepare and activate

Run the following as root. Preparation creates one non-login system user (`jhmail`) and two additional groups (`jhmail-web` and `jhmail-dns`) for network filtering, downloads a pinned [Stalwart release](https://github.com/stalwartlabs/stalwart/releases/tag/v1.4.0), verifies its tarball digest, installs the systemd units, creates a new LUKS2 filesystem and starts the guard and resolver. Never run preparation against an existing JHMail installation.

```sh
JHMAIL_DOMAIN=example.org JHMAIL_VOLUME_MIB=3072 bash scripts/install.sh prepare
findmnt /var/lib/jhmail
systemctl is-active jhmail-volume jhmail-guard jhmail-dns
nft list table inet jhmail
dig @127.0.0.1 -p 15353 org SOA +dnssec
```

Use a protected remote or offline location for an independent copy of the volume key. Keep the key separate from the disk image. Treat it like a master password.

Confirm the three names resolve to the new host and the required ports are free. Activate only when ready to receive traffic. During a migration, coordinate the DNS TTL and queue draining with the old server. A fresh one-step deployment can use `install` instead of the two phases.

```sh
bash scripts/install.sh activate
bash scripts/install.sh check
jhmail-admin reset
```

Port 80 serves the HTTP-01 challenge and redirects other web requests. Activation obtains an ECDSA certificate for the three hostnames, provisions SQLite, blob storage, listeners, DKIM and OAuth, then starts the mail and web services and the renewal timer. The installer prints the public DKIM record. Join the quoted TXT chunks without extra spaces for a DNS editor that expects one value. Use the exact selector shown. `jhmail-admin dns` can print it again during a brief maintenance window.

If activation fails before core initialization, correct the DNS or port conflict and rerun `activate`. If `core.db` or `config.json` exists, the script refuses a second initialization. Inspect the systemd state and protected core logs. Use the recovery and restore procedure in [Operations](OPERATIONS.md) for an existing store. Keep the data and volume key intact.

## First sign-in and verification

Use an interactive terminal for `jhmail-admin reset`. Enter a unique password of at least 12 printable characters, up to 128 UTF-8 bytes. Leading `$` and `{` are reserved. At `https://mail.example.org/admin` sign in as `admin@example.org`, choose two-step verification, scan the QR code, confirm the password and current code, then sign in again. Keep a protected copy of the authenticator seed or retain independent console recovery access. The `postmaster` and `abuse` addresses are aliases of the administrator.

```sh
dig +short MX example.org
dig +short TXT example.org
dig +short TXT _dmarc.example.org
dig +short TXT SELECTOR._domainkey.example.org
curl -fsSI https://mail.example.org/
openssl s_client -connect smtp.example.org:587 -starttls smtp -servername smtp.example.org -verify_hostname smtp.example.org -verify_return_error </dev/null
openssl s_client -connect imap.example.org:993 -servername imap.example.org -verify_hostname imap.example.org -verify_return_error </dev/null
/usr/local/lib/jhmail/renew check
systemctl list-timers jhmail-renew.timer
```

Replace `SELECTOR` with the printed selector. Test delivery in both directions with mailboxes you control and inspect the destination authentication results and spam folder. A successful SMTP submission only confirms local acceptance. Review the queue, the sender's delivery status and any failure notice.

## Add another domain

Add the domain in the administration console. Publish its displayed DKIM key, an MX pointing to the original SMTP host, a suitable SPF record and a DMARC policy. Add accounts and postmaster and abuse aliases for the domain. Users of every domain connect to the same certified mail, IMAP and submission hostnames. Adding a mailbox domain does not add certificate names or grant access to the DNS provider.
