# JHMail

A self-hosted Linux mail server with a responsive inbox and a separate administration console. JHMail is designed for a small number of domains and users on a single host.

The `jhmail` binary embeds Webmail and the administration console, including all HTML, CSS, SVG and JavaScript. It authenticates through OAuth with PKCE and calls a private JMAP endpoint. [Stalwart v1.4.0](https://github.com/stalwartlabs/stalwart/releases/tag/v1.4.0) handles SMTP, IMAP, MIME parsing, indexing, spam checks, DKIM signing and store-and-forward delivery. Unbound resolves DNS locally. systemd runs all three daemons under one non-login Linux account, `jhmail`. Their primary groups distinguish their network permissions.

## What you can do

- Compose, save drafts, reply, forward, search, star and batch-move messages. Download attachments or the original message from the recipient details.
- Review submission status in Outbox. Recover messages from Spam and Trash. Create folders, filtering rules and allowed or blocked sender lists.
- Choose English or Simplified Chinese and a light, dark or system theme. The browser language is used at first visit, with English as the fallback.
- Manage accounts, administrator roles, quotas, aliases, additional domains, spam thresholds, delivery retries and security events at `/admin`. A second factor is required for administrative operations.
- Use TOTP for interactive sign-in and issue revocable, limited app passwords to mail clients.

## Install

Read the [deployment guide](docs/DEPLOYMENT.md) before running the installer. It covers DNS, compatible hosts, packages, storage, network isolation and certificate issuance. Use a fresh host with a public IPv4 address, working inbound and outbound TCP 25, and enough room for a preallocated encrypted volume. The installer refuses an existing JHMail data directory.

Download the matching [Linux deployment archive](https://github.com/Jinhong270/JHMail/releases/latest) and extract it on the target. The archive includes the binary and installer. The standalone executable also contains the entire web interface. It needs a configured mail core, TLS certificates and a private state directory.

To build from source, use Go 1.27 or newer on a trusted Linux build machine. The first build downloads the locked modules.

```sh
make verify
make build
```

Use `make all` to build all four targets or `make package` to write binaries and archives to `dist/v1.0.0/`. For a custom build, transfer the deployment files listed in the guide. With DNS and host dependencies in place, run the following as root on the target, replacing `example.org` with a domain you control.

```sh
JHMAIL_DOMAIN=example.org JHMAIL_VOLUME_MIB=3072 bash scripts/install.sh install
jhmail-admin reset
```

Publish the DKIM TXT record printed by the installer. Sign in at `https://mail.example.org/admin` as `admin@example.org`, enroll your authenticator and sign in again. The installer provisions one mailbox administrator. Additional mailboxes are optional and do not create Linux accounts. No shared default password is provided.

| Client service | Host | Port | Encryption |
| --- | --- | ---: | --- |
| Webmail | mail.example.org | 443 | HTTPS |
| IMAP | imap.example.org | 993 | Implicit TLS |
| IMAP | imap.example.org | 143 | STARTTLS required for sign-in |
| Submission | smtp.example.org | 465 | Implicit TLS |
| Submission | smtp.example.org | 587 | STARTTLS required for sign-in |
| Server delivery | smtp.example.org | 25 | SMTP with STARTTLS |

Use the full email address as the username. For a mail client, generate a password under **Settings → Security → App passwords**. Select authenticated submission. POP3 and public JMAP are disabled.

## Platform status

| Linux target | Web binary | Mail core installer | Runtime verification |
| --- | --- | --- | --- |
| AMD64 | Built | Pinned upstream binary | Ubuntu 24.04 LTS on x86-64 |
| ARM64 | Cross-compiled | Pinned upstream binary | Pending on hardware |
| ARMv7 hard-float | Cross-compiled | Pinned upstream binary | Pending on hardware |
| RISC-V 64 | Cross-compiled | No pinned upstream build | Web build only |

The deployment targets glibc, systemd and LUKS2. See the guide for distribution requirements. The 128 MiB target covers idle service memory. Plan headroom for password hashing, message processing, certificate renewal and the operating system.

## Operations and evidence

- [Deployment and DNS](docs/DEPLOYMENT.md)
- [Backup, restore, updates and removal](docs/OPERATIONS.md)
- [Security controls and verification](SECURITY.md)
- [Performance measurements and limitations](docs/PERFORMANCE.md)

The web service limits message composition to 20 recipients and 12 MiB of attachments in total. The transport limit is 18 MiB including MIME overhead. Text previews are bounded. Download the original or use IMAP for large messages. Spam scoring and attachment warnings cannot detect every threat. Recipient mail systems make their own inbox placement decisions.

## License

Copyright 2026 [Jinhong270](https://github.com/Jinhong270).

JHMail is licensed under [Apache-2.0](LICENSE). See [NOTICE](NOTICE) and [third-party notices](THIRD_PARTY_NOTICES). The installer downloads Stalwart separately. Its community source and enterprise components retain their [upstream licenses](https://github.com/stalwartlabs/stalwart/tree/v1.4.0/LICENSES).
