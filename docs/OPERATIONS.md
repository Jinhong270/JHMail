# JHMail operations

Run host maintenance as root over a protected terminal. Keep a separate route to the console and a tested off-host backup. Replace the example domain with the primary domain used during installation.

## Routine checks

```sh
systemctl status jhmail-volume jhmail-guard jhmail-dns jhmail-core jhmail-web
systemctl list-timers jhmail-renew.timer
curl --noproxy '*' -fsS http://127.0.0.1:18080/healthz/ready
curl -fsSI https://mail.example.org/
findmnt -nro SOURCE,OPTIONS /var/lib/jhmail
df -h /var/lib/jhmail /var/lib
nft list table inet jhmail
openssl x509 -in /var/lib/jhmail/tls/fullchain.pem -noout -dates -ext subjectAltName
```

Check **Administration → Delivery queue** for deferred recipients and their next retry time. Fix connectivity, DNS, policy or remote mailbox issues before requesting an immediate retry. Permanent delivery failures can generate a return notice. The user's Outbox displays recent Webmail submissions. SMTP clients may maintain their own Sent folder. Monitor the sum of user quotas, the queue and free space on both filesystems. Stop creating users well before the volume fills.

Web security events are in `/var/lib/jhmail/web/audit.jsonl` and its single rotated copy. The mail server logs warnings in `/var/lib/jhmail/core/logs`. Service restarts and certificate jobs also appear in the system journal. Review failed sign-ins, changes of source IP, administrative changes and send throttling. Avoid copying logs into an issue or public repository.

If replacing the host firewall ruleset, preserve `inet jhmail`. Reapply and inspect `systemctl reload jhmail-guard` immediately after a firewall reload. Do not run the mail services without their loopback restrictions.

## Accounts and recovery

A primary administrator can create another administrator, set user aliases and quotas, change filtering thresholds and view health information. The primary account cannot be deleted or demoted through the console. Use a separate personal account. For ordinary accounts, an administrator password reset replaces the credentials, including authenticator and app passwords. Confirm identity first. A user can change their own password and manage devices in **Settings → Security**.

Run `jhmail-admin reset` from an interactive SSH terminal for primary account recovery. It asks twice before stopping the services. It invalidates the existing primary credentials, including TOTP and device passwords. A short local-only recovery process updates the account, then the services start again. Re-enroll TOTP and issue new app passwords. The temporary recovery password exists only in the process environment. Never enable shell tracing for this command. `jhmail-admin dns` also pauses service briefly. Prefer the Domains panel for routine DKIM lookups.

## Certificates

`jhmail-renew.timer` runs at 03:15 and 15:15 host time with up to 40 minutes of jitter. Certbot uses HTTP-01 on port 80 with its own account, archive, work and log directories inside the volume. The deployment script checks the certificate names, expiry and key pair. When material changes it restarts the active core and web services. Web sessions are in memory and users will have to sign in again.

```sh
/usr/local/lib/jhmail/renew check
systemctl start jhmail-renew.service
systemctl show jhmail-renew.service -p Result
```

The first command uses the [Certbot staging dry run](https://eff-certbot.readthedocs.io/en/stable/using.html). The normal job preserves the current certificate until renewal is due. Diagnose failures in `/var/lib/jhmail/acme/log` and verify every hostname and the HTTP challenge route. A port-80 redirect alone does not prove the challenge works.

## Backup

The backup helper takes a consistent cold backup. Expect an interruption for the duration of compression and encryption. A lock prevents overlap with certificate work, a reset or an upgrade. Schedule maintenance for a quiet period. No automatic backup destination or private recovery key is installed.

Generate a dedicated [age](https://github.com/FiloSottile/age) identity on a secure offline machine. Preserve the identity in at least two protected locations. Supply only its public recipient to the mail host for backup creation.

```sh
umask 077
age-keygen -o jhmail-backup-identity
age-keygen -y jhmail-backup-identity
```

On the server, use an existing root-controlled destination outside the encrypted volume and `/etc/jhmail`. Replace `AGE_RECIPIENT` with the public `age1…` value. The output filename must be new.

```sh
install -d -m 0700 /srv/jhmail-backup
jhmail-backup AGE_RECIPIENT "/srv/jhmail-backup/mail-$(date -u +%Y%m%dT%H%M%SZ).tar.gz.age"
```

The encrypted archive includes the SQLite store, mail blobs, credentials in their stored forms, private DKIM material, Webmail audit state, TLS and ACME directories, and the non-secret site settings. The archive excludes the live LUKS unlock key, application binaries and in-memory sessions. The data flows from tar through age without an intermediate plaintext archive. Store the printed digest independently, copy the encrypted file off-host, retain multiple generations and verify restoration regularly. The digest needs a trusted channel. Anyone holding the public recipient could encrypt a different archive.

Keep an independent, protected copy of `/etc/jhmail/volume.key` for recovery of the original disk image. Losing that key and every logical backup loses access to the data. A logical age restore creates a new encrypted volume with its own unlock key.

## Verify and restore

Use a trusted recovery system with the same site settings. The verification command requires room inside the encrypted volume for the expanded data. If space is limited, use a larger clean recovery host. Temporarily provision a root-owned age identity with mode 0600 in a protected RAM-backed directory. Confirm the archive digest using the independent record.

```sh
jhmail-restore --check /run/secure/identity /srv/jhmail-backup/mail.tar.gz.age
```

Verification decrypts into a private temporary directory on the volume, checks archive paths, site settings, database integrity and TLS key matching, then removes the verification copy. The age identity can decrypt every archive addressed to it. Remove the temporary identity and unmount its secure media after use.

For a full recovery, keep the original host intact until the replacement passes acceptance.

1. Isolate a fresh host from public mail traffic. Use the same software versions and domain, install prerequisites and run `bash scripts/install.sh prepare` with `JHMAIL_DOMAIN` and sufficient `JHMAIL_VOLUME_MIB`. Leave the new data directories empty. Skip `activate`.
2. Verify the archive as above. Check the protected recipient identity, available storage and certificate names.
3. Run `jhmail-restore --apply /run/secure/identity /srv/jhmail-backup/mail.tar.gz.age`. The helper requires inactive mail, web and challenge services and empty core, web, TLS and ACME directories. It maps mail and web data to the `jhmail` account and restores the group permissions for TLS. In case of an interrupted installation, retain the archive and use a fresh target again.
4. Check `openssl x509 -checkend 86400 -in /var/lib/jhmail/tls/fullchain.pem -noout`. If reissuance is due, direct the HTTP validation names to this host, start `jhmail-challenge`, run `/usr/local/lib/jhmail/renew` and stop `jhmail-challenge`. Keep the public mail ports isolated until verification finishes.
5. Start `systemctl enable --now jhmail-core jhmail-web jhmail-renew.timer` and run `bash scripts/install.sh check`. Verify mailboxes, login, DNS keys, SMTP and IMAP TLS, queue state and external delivery. Avoid running two copies of the restored outbound queue.
6. Switch traffic, monitor the queue and remove temporary recovery identities and staging files. Old messages and credentials from the backup may have been superseded. Review password and key changes since the snapshot.

## Upgrade and rollback

If the installed units use the old `jhmail-core`, `jhmail-web` and `jhmail-dns` users, migrate with the backup and restore procedure above. Prepare the new host with the single-account package and the same Stalwart version. The upgrade command checks directory ownership before replacing files. Keep the old host offline and intact for rollback.

- Read the release notes, record the deployed Git revision and mail core version, take and verify a current backup, then build the new version in a clean checkout. Use the deployment guide's transfer procedure.
- Run `bash scripts/install.sh upgrade` on the existing host. It installs JHMail files, validates nftables and Unbound, reloads the guard, restarts the daemons and checks readiness. It leaves site data, TLS keys and existing mail configuration intact. Changes to installation defaults require an explicit migration for existing stores.
- The web upgrade does not replace the Stalwart binary. To change the core, review [upstream upgrade instructions](https://github.com/stalwartlabs/stalwart/tree/v1.4.0/UPGRADING) and advisories, update all relevant release digests in `scripts/fetch-core.sh` and test a restored copy first. In a maintenance window stop web and core, run `bash scripts/fetch-core.sh` from the trusted release, then start services and verify readiness. An incompatible database migration may prevent binary rollback.
- For an application-only rollback, use the prior trusted package with `upgrade`. For a database rollback restore a verified pre-upgrade archive on a replacement host and reconcile mail received since the backup. Never initialize a new store over an old one.

## Remove the service

Migrate MX and clients, drain the queue and verify an off-host backup first. Retain the key and encrypted image until the retention decision is final. The following shutdown preserves data.

```sh
systemctl disable --now jhmail-renew.timer
systemctl stop jhmail-renew.service jhmail-challenge.service
systemctl disable --now jhmail-web jhmail-core jhmail-dns
systemctl disable --now jhmail-guard jhmail-volume
findmnt /var/lib/jhmail
cryptsetup status jhmail
```

Confirm the filesystem is unmounted and the mapping inactive. Inspect ownership and remove only the installed JHMail files. The manifest is `/usr/local/bin/jhmail`, `/usr/local/sbin/jhmail-{admin,backup,restore}`, `/usr/local/lib/jhmail`, `/usr/local/share/jhmail`, `/etc/unbound/jhmail.conf`, `/var/lib/unbound/jhmail` and the matching units listed under `deploy/` in `/etc/systemd/system`. Run `systemctl daemon-reload`. Remove the `jhmail` user and any remaining `jhmail`, `jhmail-web` and `jhmail-dns` groups once no files require them. Keep shared system packages used by other services.

Retain `/etc/jhmail` and `/var/lib/jhmail.luks` together with access to their separate protected recovery material. For irreversible retirement, verify the exact paths, backup retention and authority before destroying the image, keys and backup copies. Remove only DNS entries dedicated to the retired service. Preserve SSH and unrelated firewall tables.
