# Security model and verification

This report covers the single-host JHMail deployment assessed on 28–29 December 2026 UTC. It records implementation controls, direct functional checks and limits of that evidence. It does not certify an absence of vulnerabilities.

## Trust boundaries

| Component | Access and restrictions |
| --- | --- |
| Browser | Public HTTPS and a host-only session cookie. No OAuth token, mail database connection or third-party front-end service. |
| `jhmail-web` | HTTPS, embedded UI, private audit directory and loopback access to the mail core. The web group cannot initiate Internet connections. |
| `jhmail-core` | SMTP, IMAP, mail store, signing keys and the private JMAP listener. The unit masks the web audit directory and volume key. |
| `jhmail-dns` | Separate Unbound process on loopback with a dedicated DNSSEC trust anchor and cache limits. DNS queries leave the host. |
| Host administrator | Controls service units, encryption, recovery and backups. The host, hypervisor and administrative SSH access must be trusted. |

The deployed web and mail daemons retain only the privilege needed to bind low ports. The units use read-only system files, restricted writable paths, service-specific primary groups, task and memory limits, no-new-privileges and disabled core dumps. LUKS, firewall setup, Certbot and offline maintenance require privileged, short-lived processes. The services share one non-login UID, `jhmail`. systemd masks unrelated directories in each unit and nftables uses the socket UID and primary GID to distinguish traffic. A shared UID weakens process isolation. Treat all three services as a single trust boundary and rotate the TLS key after a compromise.

The `inet jhmail` nftables table confines local access to TCP 18080 and the temporary recovery port 18181. The core can reach its resolver and public mail and web destinations. Unbound can send DNS queries to public servers on port 53. The rules block other new traffic to local, private and link-local destinations from the service account. Webmail does not fetch arbitrary URLs from users. Redirect following for the backend is disabled. A separately managed firewall or local privileged proxy can change these guarantees. Do not publish the loopback ports.

## Authentication and authorization

- HTTPS uses TLS 1.2 or newer, HSTS, frame protection, strict MIME handling and a restrictive content security policy. The API requires an exact Origin and a custom header. Authenticated operations, except session discovery, also require a CSRF token. No client-supplied account ID selects a mailbox.
- The web service uses the authorization-code flow with PKCE, random state and an exact callback. Access and refresh tokens stay in server memory. A random 256-bit session identifier is stored as a digest server-side. The `__Host-jhmail` cookie has Secure, HttpOnly, SameSite=Strict and root path. Sessions expire after 30 minutes idle or eight hours absolute. Each account has at most five active web sessions. Service restart invalidates web sessions.
- The core hashes passwords with Argon2id. Users can enable a TOTP authenticator. The management API checks the administrative role, enrolled second factor and current core permissions. Recent successful web sign-in codes are tracked for 100 seconds to reject replays. This replay cache is process-local. A password or TOTP change invalidates existing web sessions for the account.
- Application passwords are issued after reauthentication with permissions for IMAP, mail submission and receipt. Each is displayed once and individually revocable. Revoke lost devices promptly. Revocation blocks subsequent authentication. To end an already authenticated protocol session, disconnect it or restart the relevant service during maintenance.
- API request limits include 420 requests per IP per minute, 240 per account per minute and sign-in ceilings of 14 per IP and nine per address per five minutes. At most two web sign-ins can run concurrently. Separate core throttles and bans apply to mail clients. Shared NAT addresses can hit these limits. Source-IP changes for the same account are recorded within the running web process.
- Web audit records contain event type, time and, when appropriate, address and source IP. Diagnostic bodies and credentials are excluded. Protect the logs as personal data. Monitor local logs separately if you need long-term or tamper-resistant retention.

## Storage, content and delivery

The data image uses [LUKS2](https://manpages.ubuntu.com/manpages/noble/man8/cryptsetup-luksFormat.8.html), AES-XTS with a 512-bit combined key and an Argon2id keyslot. The generated unlock key is a 64-byte random file in a root-only directory outside the volume. Mail, SQLite files, message blobs, DKIM secrets, private TLS keys, ACME state and web audit data live under the encrypted mount. App and core directories use mode 0700. The mount uses nodev, nosuid, noexec and noatime. The backup tool streams an age-encrypted archive using an independently controlled public recipient.

This setup protects an isolated, locked image. An attacker with the whole boot disk and the automatic unlock key can open it. A privileged administrator or compromised core can access an unlocked store. LUKS does not provide end-to-end message encryption. Host logs, DNS traffic, memory, unencrypted swap, crash snapshots outside the units, client devices and independent provider snapshots require separate controls. For stronger separation, use an externally controlled unlock mechanism and validate recovery before relying on it.

The Go service sends typed JMAP operations instead of SQL. The core owns SQLite. Webmail escapes text, rebuilds HTML from a limited tag set, strips scripts, styling, forms, embedded objects and all images, limits nesting and only emits filtered HTTP(S) links. Suspicious links, failed sender checks and risky files can trigger warnings. Opening an external link still discloses information to that site. Attachment names pass through filename normalization. Downloads are scoped to a message and part in the signed-in mailbox, served as a sandboxed attachment with MIME sniffing disabled. Risky file types receive a `.blocked` suffix. Raw EML downloads retain the original untrusted MIME content.

Authenticated submission on 465 or 587 requires TLS and sender authorization. Port 25 receives server mail and does not offer password authentication. External SMTP uses STARTTLS when available and validates the peer certificate when TLS is used. Some destinations support only plaintext SMTP. Subject to transport policy, delivery may therefore be unencrypted on a remote hop.

The deployed [spam filter](https://stalw.art/docs/spamfilter/) enables SPF, DKIM, DMARC, reputation checks, rules, phishing heuristics and attachment analysis. It uses a local validating resolver. The web service provides sender lists and user rules. Default thresholds send spam to the Junk mailbox at five points and reject high scores at 18. Score-based silent discard is off. The administrator can change the thresholds. DNS blocklist coverage depends on resolver connectivity, provider terms and reputation data. Filename, MIME and scoring rules have false positives and false negatives. No full antivirus engine or attachment sandbox runs by default.

Configured controls include 18 MiB per message, 12 MiB for Webmail attachment data, 20 web recipients per message and bounded uploads. The Webmail recipient budget is 25 per minute and 80 per hour per account. The core also has authenticated submission throttles, recipient limits, a sender queue ceiling of 60 messages or 64 MiB and a global ceiling of 500 messages or 256 MiB. These are backstops. Review abuse events, mailbox usage and deferred delivery regularly.

## Verification record

The full-stack results below predate the embedded UI and single Linux account. They describe the original deployment with separate service users.

| Check | Observed result |
| --- | --- |
| External connections | Correct certificate names on HTTPS, SMTP 25 and 587 with STARTTLS, 465 implicit TLS, IMAP 143 with STARTTLS and 993 implicit TLS. Both TLS 1.2 and 1.3 succeeded on all six ports. |
| Mail clients | Python IMAP and SMTP clients authenticated successfully. libcurl examined the inbox over both IMAP modes. No graphical Outlook or Apple Mail test was performed. |
| Relay controls | Unauthenticated requests for an outside recipient returned 550 on 25 and 503 on 465 and 587. No external message body was sent for these checks. |
| Identity | Admin enrollment and sign-in, required TOTP, replay rejection, password rotation with TOTP, user TOTP removal, old web-session rejection and application-password revocation passed. A normal user received 403 from the admin API. |
| Web and file isolation | Wrong Origin and invalid CSRF were rejected. The browser rendered allowed formatting without embedded scripts, forms or image fetches. Another account could not read the test attachment. An inert file with an executable extension was renamed on download. |
| Storage | Active LUKS2 mapping, correct keyslot, successful passphrase-only check, key permissions, service separation and restricted JMAP access verified. The age backup decrypted into an isolated directory, passed SQLite integrity and TLS key checks and matched the site configuration. |
| Mail behavior | Direct external mail in both directions passed SPF, DKIM and DMARC. Gmail put the outgoing test in Spam. Local delivery, aliases, multilingual MIME, attachments, drafts, search, reply, forwarding, flags, batch read, spam recovery and folder changes were exercised. An over-quota IMAP append returned OVERQUOTA. |
| Abuse controls | Controlled pre-cutover checks exercised a GTUBE spam marker, sender-policy rejection, risky attachment scoring and a submission burst. The deployed dashboard showed 17 enabled DNS blocklists. The local resolver validated signed DNS and returned SERVFAIL for deliberately invalid DNSSEC data. |
| Administration | User creation, quotas, aliases, deletion, policy reload and permissions passed. Additional-domain creation, DKIM provisioning and a retry after a simulated SMTP 451 were verified in an isolated environment. The retry succeeded and cleared that queue. |
| Recovery | Web process kill, core termination, automatic restarts, graceful restart, mailbox persistence, interactive credential recovery, Certbot dry run and scheduled renewal check passed. Full-host reboot, live encrypted-volume cycling and replacement-host restore were not performed. |
| Browser | Chrome desktop, tablet and mobile viewports, Chinese and English, unsupported-language fallback, manual and system theme changes, account controls and six admin views were checked. |

## Dependencies and reporting

The deployment pinned the [upstream v1.4.0 release](https://github.com/stalwartlabs/stalwart/releases/tag/v1.4.0) and checked the three architecture-specific SHA-256 digests against release metadata. The installed AMD64 download was verified before extraction. The [published security advisories](https://github.com/stalwartlabs/stalwart/security/advisories) were reviewed, including [GHSA-v5rf-93jj-pxw5](https://github.com/stalwartlabs/stalwart/security/advisories/GHSA-v5rf-93jj-pxw5) and [GHSA-8qwj-m463-m5wj](https://github.com/stalwartlabs/stalwart/security/advisories/GHSA-8qwj-m463-m5wj), which list 1.4.0 as patched. This review does not cover every transitive dependency or future advisory.

`go mod verify`, `go vet ./...` and `govulncheck ./...` completed successfully with Go 1.27.5. The scanner reported no known reachable vulnerabilities using its 16 December 2026 database snapshot. This is a point-in-time result. Repeat the checks before upgrades, track operating system security updates and review incident logs. No independent penetration test was commissioned.

For a security report, use GitHub's private vulnerability reporting feature if enabled, or contact the maintainer through a private channel. Include the affected version, expected behavior and a minimal reproduction using synthetic data. Keep credentials, message contents, authentication seeds and live host details out of public reports.
