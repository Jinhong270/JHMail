import base64
import contextlib
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import time
import urllib.error
import urllib.request

base = Path.cwd()
config = base / "config.json"
binary = "/usr/local/lib/jhmail/stalwart"
endpoint = "http://127.0.0.1:18181"
auth = ""
mib = 1024 * 1024


@contextlib.contextmanager
def recovery(bootstrap=False):
    for attempt in range(2):
        with isolated_core(bootstrap):
            if not bootstrap:
                try:
                    get("SystemSettings")
                except urllib.error.HTTPError as error:
                    if error.code == 401 and attempt == 0:
                        continue
                    raise
            yield
            return


@contextlib.contextmanager
def isolated_core(bootstrap):
    global auth
    password = "S" + secrets.token_hex(36)
    auth = "Basic " + base64.b64encode(("setup:" + password).encode()).decode()
    env = {
        "PATH": "/usr/sbin:/usr/bin:/bin",
        "HOME": str(base),
        "STALWART_HOSTNAME": hostname,
        "STALWART_RECOVERY_ADMIN": "setup:" + password,
        "STALWART_RECOVERY_MODE_BIND": "127.0.0.1",
        "STALWART_RECOVERY_MODE_PORT": "18181",
        "STALWART_RECOVERY_MODE": "false" if bootstrap else "true",
        "TOKIO_WORKER_THREADS": "2",
        "RAYON_NUM_THREADS": "1",
        "MALLOC_ARENA_MAX": "2",
    }
    if bootstrap == config.exists():
        raise SystemExit("Unexpected mail core state")
    proc = subprocess.Popen([binary, "--config", config], env=env, stdin=subprocess.DEVNULL,
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        for _ in range(600):
            if proc.poll() is not None:
                raise SystemExit("Isolated mail core did not start")
            try:
                with urllib.request.urlopen(endpoint + "/healthz/live", timeout=1) as response:
                    if response.status == 200:
                        break
            except OSError:
                time.sleep(.25)
        else:
            raise SystemExit("Mail core startup timed out")
        yield
    finally:
        auth = ""
        if proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=75)


def call(method, args=None):
    payload = {"using": ["urn:ietf:params:jmap:core", "urn:stalwart:jmap"],
               "methodCalls": [["x:" + method, args or {}, "a"]]}
    req = urllib.request.Request(endpoint + "/jmap/", json.dumps(payload).encode(),
                                 {"Content-Type": "application/json", "Authorization": auth})
    with urllib.request.urlopen(req, timeout=90) as response:
        name, result, tag = json.load(response)["methodResponses"][0]
    if name != "x:" + method or tag != "a":
        raise SystemExit(method + " failed: " + result.get("type", "unknown"))
    for key in ["notCreated", "notUpdated", "notDestroyed"]:
        for error in result.get(key, {}).values():
            raise SystemExit(f"{method} failed ({error['type']}) for {error.get('properties', [])}")
    return result


def get(kind):
    return call(kind + "/get", {"ids": ["singleton"]})["list"][0]


def set_fields(kind, fields, item="singleton"):
    return call(kind + "/set", {"update": {item: fields}})


def create(kind, fields):
    return call(kind + "/set", {"create": {"init": fields}})["created"]["init"]["id"]


def expression(value):
    return {"match": {}, "else": value}


def choose(condition, yes, no):
    return {"match": {"0": {"if": condition, "then": yes}}, "else": no}


def bootstrap():
    if (base / "core.db").exists():
        raise SystemExit("Database already exists")
    for sub in ["logs", "blobs"]:
        (base / sub).mkdir(mode=0o700, exist_ok=True)
    with recovery(True):
        set_fields("Bootstrap", {
            "defaultHostname": hostname, "defaultDomain": domain, "requestTlsCertificate": False,
            "generateDkimKeys": False, "dnsServer": {"@type": "Manual"},
            "dataStore": {"@type": "Sqlite", "path": str(base / "core.db"), "poolWorkers": 2, "poolMaxConnections": 3},
            "blobStore": {"@type": "FileSystem", "path": str(base / "blobs"), "depth": 2},
            "tracer": {"@type": "Log", "level": "warn", "path": str(base / "logs"),
                       "enable": True, "prefix": "core.log", "ansi": False, "rotate": "daily"},
        })


def configure():
    settings = get("SystemSettings")
    domain_id = settings["defaultDomainId"]
    for application in call("Application/get")["list"]:
        set_fields("Application", {"enable": False}, application["id"])
    set_fields("Asn", {"@type": "Disabled"})
    set_fields("DnsResolver", {"@type": "Custom", "servers": {
        "0": {"address": "127.0.0.1", "port": 15353, "protocol": "udp"},
        "1": {"address": "127.0.0.1", "port": 15353, "protocol": "tcp"}}})
    set_fields("Authentication", {"passwordHashAlgorithm": "argon2id", "minPasswordLength": 12,
                                   "maxPasswordLength": 128, "maxAppPasswords": 8})
    set_fields("Security", {"authBanRate": {"count": 12, "period": 900000}, "authBanPeriod": 3600000,
                             "abuseBanRate": {"count": 30, "period": 3600000}, "abuseBanPeriod": 3600000})
    cache = {k: min(v, mib) for k, v in get("Cache").items() if type(v) is int and not k.endswith("Ttl")}
    cache.update({"messages": 4*mib, "messagesLarge": 4*mib, "spamLookup": 2*mib, "dnsTxt": 2*mib})
    set_fields("Cache", cache)
    cert = base.parent / "tls"
    cert_id = create("Certificate", {
        "certificate": {"@type": "File", "filePath": str(cert / "fullchain.pem")},
        "privateKey": {"@type": "File", "filePath": str(cert / "privkey.pem")},
    })
    set_fields("SystemSettings", {"defaultHostname": hostname, "defaultCertificateId": cert_id,
                                   "includeSecrets": False, "maxConnections": 64, "maxBufferedMemory": 48*mib,
                                   "services": {"imap": {"hostname": imap, "cleartext": False},
                                                "smtp": {"hostname": hostname, "cleartext": False}}})
    set_fields("Email", {"maxAttachmentSize": 12*mib, "maxMessageSize": 18*mib, "maxHeaderSize": 128*1024,
                          "maxHeaderCount": 500, "maxMailboxes": 128})
    set_fields("Jmap", {"maxRequestSize": 3*mib, "maxUploadSize": 12*mib, "maxConcurrentUploads": 2,
                        "maxUploadCount": 50, "uploadQuota": 48*mib, "uploadTtl": 3600000})
    set_fields("Imap", {"allowPlainTextAuth": False, "maxConcurrentConnections": 8,
                        "maxAuthFailures": 3, "maxRequestSize": 19*mib, "maxMessagesPerCommand": 50000})
    set_fields("Domain", {"dkimManagement": {"@type": "Manual"}, "allowRelaying": False}, domain_id)
    secret = subprocess.check_output(["openssl", "genpkey", "-algorithm", "RSA", "-pkeyopt", "rsa_keygen_bits:2048"],
                                     text=True, stderr=subprocess.DEVNULL)
    selector = "jh" + time.strftime("%Y%m%d", time.gmtime())
    create("DkimSignature", {"@type": "Dkim1RsaSha256", "selector": selector, "domainId": domain_id,
                             "privateKey": {"@type": "Text", "secret": secret}})
    admin = admin_id()
    set_fields("Account", {"quotas": {"maxDiskQuota": 512*mib}, "description": "JHMail",
                           "aliases": {"0": {"name": "postmaster", "domainId": domain_id},
                                       "1": {"name": "abuse", "domainId": domain_id}}}, admin)
    create("OAuthClient", {"clientId": "jhmail", "description": "JHMail",
                           "redirectUris": {"https://" + web + "/oauth/finish": True},
                           "scopes": {"full": True}, "grantTypes": {"authorizationCode": True, "refreshToken": True}})
    configure_mail()
    network()
    if get("SystemSettings")["includeSecrets"] or get("Authentication")["passwordHashAlgorithm"] != "argon2id":
        raise SystemExit("Unsafe security settings")
    print("Mail store initialized. Publish the following DKIM record.")
    show_dns()


def configure_mail():
    set_fields("SpamSettings", {"enable": True, "scoreSpam": 5.0, "scoreReject": 18.0, "scoreDiscard": 0,
                                "maxRedirectUrls": 0, "qrCodeFetchRemote": False, "qrCodeMaxImages": 2,
                                "maxMessageText": mib, "maxAttachmentText": 65536})
    set_fields("SpamDnsblSettings", {"ipLimit": 8, "domainLimit": 8, "emailLimit": 4, "urlLimit": 10})
    set_fields("MtaStageData", {"maxMessageSize": expression(str(18*mib)), "maxMessages": expression("10"),
                                 "enableSpamFilter": expression("is_empty(authenticated_as)")})
    set_fields("SenderAuth", {"dmarcVerify": choose("local_port == 25", "strict", "disable"),
                              "dkimVerify": expression("relaxed"), "dkimStrict": True,
                              "spfEhloVerify": choose("local_port == 25", "relaxed", "disable"),
                              "spfFromVerify": choose("local_port == 25", "relaxed", "disable")})
    set_fields("MtaStageRcpt", {"allowRelaying": expression("!is_empty(authenticated_as)"),
                                "maxRecipients": choose("is_empty(authenticated_as)", "50", "20")})
    set_fields("MtaStageAuth", {"require": expression("local_port != 25"),
                                "saslMechanisms": choose("local_port != 25 && is_tls", "[plain, login]", "false"),
                                "mustMatchSender": expression("true")})
    set_fields("MtaOutboundStrategy", {"tls": expression("'default'")})
    for title, keys, count, period, match in [
        ("Incoming connections", ["remoteIp"], 8, 1000, "true"),
        ("Recipient protection", ["senderDomain", "rcpt"], 40, 3600000, "is_empty(authenticated_as)"),
        ("Submission burst", ["authenticatedAs"], 8, 60000, "!is_empty(authenticated_as)"),
        ("Submission hourly limit", ["authenticatedAs"], 48, 3600000, "!is_empty(authenticated_as)"),
        ("Submission recipient limit", ["authenticatedAs"], 100, 3600000, "!is_empty(authenticated_as) && !is_empty(rcpt)"),
    ]:
        create("MtaInboundThrottle", {"description": title, "enable": True, "key": {k: True for k in keys},
                                      "match": expression(match), "rate": {"count": count, "period": period}})
    for title, keys, count, size in [("Global queue limit", {}, 500, 256), ("Sender queue limit", {"sender": True}, 60, 64)]:
        create("MtaQueueQuota", {"description": title, "enable": True, "key": keys,
                                 "messages": count, "size": size*mib})


def network():
    listeners = {}
    for name, port, protocol, implicit, cap in [
        ("smtp", 25, "smtp", False, 32), ("submission", 587, "smtp", False, 16),
        ("submissions", 465, "smtp", True, 16), ("imaps", 993, "imap", True, 48),
        ("imap", 143, "imap", False, 16), ("http", 18080, "http", False, 32),
    ]:
        bind = ("127.0.0.1:" if protocol == "http" else "0.0.0.0:") + str(port)
        listeners[name] = {"name": name, "bind": {bind: True}, "protocol": protocol,
                           "useTls": protocol != "http", "implicitTls": implicit, "maxConnections": cap,
                           "socketReusePort": False, "tlsTimeout": 15000}
    call("NetworkListener/set", {"create": listeners})


def admin_id():
    for user in call("Account/get", {"properties": ["id", "emailAddress", "roles"]})["list"]:
        if user.get("emailAddress") == "admin@" + domain and user["roles"]["@type"] == "Admin":
            return user["id"]
    raise SystemExit("Primary administrator not found")


def show_dns():
    for item in call("Domain/get", {"properties": ["name", "dnsZoneFile"]})["list"]:
        if item["name"] == domain:
            in_key = False
            for line in item["dnsZoneFile"].splitlines():
                if "._domainkey." in line or in_key:
                    print(line)
                    in_key = not line.rstrip().endswith(")") and (in_key or "(" in line)


def change_password():
    value = sys.stdin.readline(1024).rstrip("\n")
    if len(value) < 12 or len(value.encode()) > 128 or value.startswith(("$", "{")) or not value.isprintable():
        raise SystemExit("Use 12 to 128 printable characters and avoid a leading $ or {")
    with recovery():
        set_fields("Account", {"credentials": {"0": {"@type": "Password", "secret": value}}}, admin_id())
    print("Sign in as admin@" + domain + " at https://" + web + "/admin and enroll an authenticator.")


if __name__ == "__main__":
    os.umask(0o077)
    if os.geteuid() == 0:
        raise SystemExit("Run as the mail core service account")
    command, domain, hostname, web, imap = sys.argv[1:]
    urllib.request.install_opener(urllib.request.build_opener(urllib.request.ProxyHandler({})))
    if command == "init":
        bootstrap()
        with recovery():
            configure()
    elif command == "reset":
        change_password()
    elif command == "dns":
        with recovery():
            show_dns()
    else:
        raise SystemExit("Invalid command")
