#!/usr/bin/env python3
"""Operation Engage laptop coordinator. Trusted hosts only; no sandbox Git or secrets."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shlex
import subprocess
import tempfile

HOSTS = {"gary": "192.168.68.66", "terry": "192.168.68.59", "reg": "192.168.68.85"}
SAFE_HOST = re.compile(r"(?:[A-Za-z0-9_.-]+@)?[A-Za-z0-9][A-Za-z0-9_.-]*\Z")
SAFE_PATH = re.compile(r"/[A-Za-z0-9_./-]+\Z")
SHA = re.compile(r"[0-9a-f]{64}\Z")
COMMIT = re.compile(r"[0-9a-f]{40}\Z")


def run(*args, capture=False, **kwargs):
    return subprocess.run(args, check=True, text=True, stdout=subprocess.PIPE if capture else None,
                          **kwargs).stdout


def remote(host, *args, tty=False, capture=False):
    if not SAFE_HOST.fullmatch(host):
        raise ValueError("Use a known SSH alias or user@host")
    return run("ssh", "-o", "StrictHostKeyChecking=yes", "-o", "BatchMode=yes",
               "-o", "ControlMaster=no", "-o", "ControlPath=none",
               *(("-tt",) if tty else ()), host, shlex.join(map(str, args)), capture=capture)


def public_copy(src, dest):
    run("scp", "-q", "-o", "StrictHostKeyChecking=yes", "-o", "BatchMode=yes", str(src), str(dest))


def verify_path(value):
    if not SAFE_PATH.fullmatch(value) or ".." in Path(value).parts:
        raise ValueError("Expected an absolute simple path")
    return value


def digest(path):
    with open(path, "rb") as f:
        h = hashlib.sha256()
        for block in iter(lambda: f.read(1 << 20), b""):
            h.update(block)
        return h.hexdigest()


def stage(host):
    return verify_path(remote(host, "mktemp", "-d", "/tmp/engage.XXXXXXXX", capture=True).strip())


def require_checkout(repo, commit):
    if not COMMIT.fullmatch(commit):
        raise ValueError("Require approved full Git commit")
    if run("git", "-C", repo, "rev-parse", "HEAD", capture=True).strip() != commit:
        raise ValueError("Checkout is not the approved commit")
    if run("git", "-C", repo, "status", "--porcelain", capture=True).strip():
        raise ValueError("Checkout must be clean")


def check_host(a, name):
    check = 'test "$(hostname -s | tr A-Z a-z)" = "$1"; ip -4 -o addr show | grep -F " $2/" >/dev/null; command -v sudo >/dev/null; hostname -s; uname -m; df -h /tmp'
    remote(getattr(a, name), "sh", "-ec", check, "preflight", name, HOSTS[name])


def preflight(a):
    for name in HOSTS:
        check_host(a, name)
    remote(a.gary, "systemctl", "is-active", "routy")
    remote(a.reg, "sh", "-ec", "command -v git; command -v python3; command -v node; command -v docker; command -v go || true")
    print("Preflight passed. Existing listeners (inspect before installation):", flush=True)
    for name in HOSTS:
        print(name, flush=True)
        remote(getattr(a, name), "ss", "-ltn", "( sport = :8192 or sport = :9445 or sport = :9443 )")


def build(a):
    require_checkout(a.repo, a.commit)
    if Path(a.receipt).exists():
        raise ValueError("Receipt already exists; preserve it and choose a new build destination")
    go = verify_path(a.go)
    check_host(a, "reg")
    regstage = stage(a.reg)
    print(f"Build staging on Reg: {regstage}", flush=True)
    # Trusted external acquisition. Full source bundle is never copied inside a Holosuite.
    with tempfile.TemporaryDirectory(prefix="engage-build-") as d:
        bundle = Path(d) / "source.bundle"
        run("git", "-C", a.repo, "bundle", "create", str(bundle), "HEAD")
        public_copy(bundle, f"{a.reg}:{regstage}/source.bundle")
    checkout = regstage + "/src"
    remote(a.reg, "git", "clone", "--quiet", "--no-checkout", regstage + "/source.bundle", checkout)
    remote(a.reg, "git", "-C", checkout, "checkout", "--detach", a.commit)
    remote(a.reg, "sh", "-ec", 'test "$(git -C "$1" rev-parse HEAD)" = "$2"; test -z "$(git -C "$1" status --porcelain)"', "verify", checkout, a.commit)
    release = regstage + "/release"
    if a.project == "woodpecker":
        remote(a.reg, "sh", "-ec", 'cd "$1"; PATH="$(dirname "$2"):$PATH" sh deploy/build-gateway.sh "$3"', "build", checkout, go, release)
        binary = release + "/woodpecker-mcp"
    else:
        remote(a.reg, "python3", checkout + "/deploy/release.py", "build", "--repo", checkout, "--go", go, "--arch", "arm64", "--output", release)
        manifest = remote(a.reg, "sha256sum", release + "/manifest.json", capture=True).split()[0]
        if not SHA.fullmatch(manifest):
            raise ValueError("Invalid manifest hash")
        remote(a.reg, "python3", checkout + "/deploy/release.py", "verify", "--package", release, "--commit", a.commit, "--arch", "arm64", "--manifest-sha256", manifest)
        binary = release + "/bin/holodeck-mcp"
    sha = remote(a.reg, "sha256sum", binary, capture=True).split()[0]
    if not SHA.fullmatch(sha):
        raise ValueError("Invalid binary hash")
    receipt = {"project": a.project, "reg": a.reg, "commit": a.commit, "checkout": checkout,
               "release": release, "binary": binary, "sha256": sha}
    if a.project == "holodeck":
        receipt["manifest_sha256"] = manifest
    with open(a.receipt, "x", encoding="utf-8") as f:
        json.dump(receipt, f, indent=2)
        f.write("\n")
    print("Build verified; receipt:", a.receipt, flush=True)


def read_receipt(a):
    with open(a.receipt, encoding="utf-8") as f:
        r = json.load(f)
    if r["project"] != a.project or r["reg"] != a.reg or not SHA.fullmatch(r["sha256"]):
        raise ValueError("Receipt project, host or digest mismatch")
    require_checkout(a.repo, r["commit"])
    for field in ("release", "checkout", "binary"):
        verify_path(r[field])
    check_host(a, "reg")
    remote(a.reg, "sh", "-ec", 'test "$(git -C "$1" rev-parse HEAD)" = "$2"; test -z "$(git -C "$1" status --porcelain)"', "verify", r["checkout"], r["commit"])
    if a.project == "holodeck":
        if not SHA.fullmatch(r["manifest_sha256"]):
            raise ValueError("Invalid manifest digest")
        remote(a.reg, "python3", r["checkout"] + "/deploy/release.py", "verify",
               "--package", r["release"], "--commit", r["commit"], "--arch", "arm64",
               "--manifest-sha256", r["manifest_sha256"])
    actual = remote(a.reg, "sha256sum", r["binary"], capture=True).split()[0]
    if actual != r["sha256"]:
        raise ValueError("Binary changed since verification")
    return r


def sudo(host, *args):
    remote(host, "sudo", *args, tty=True)


def distribute(host, src):
    dst = stage(host)
    run("scp", "-qr", "-o", "StrictHostKeyChecking=yes", "-o", "BatchMode=yes", str(src), f"{host}:{dst}/")
    return dst + "/" + src.name


def export_public(host, src, dest):
    # Destination is in the authenticated user's private staging directory.
    sudo(host, "install", "-m", "0644", src, dest)


def enroll(a, target, target_scripts, gary_scripts, tag, local):
    gary_stage = str(Path(gary_scripts).parent)
    target_stage = str(Path(target_scripts).parent)
    gpublic = gary_stage + "/gary.pub"
    target_public = target_stage + "/host.pub"
    sudo(a.gary, "sh", gary_scripts + "/prepare-gary.sh")
    export_public(a.gary, "/etc/" + tag + "/id_ed25519.pub", gpublic)
    public_copy(f"{a.gary}:{gpublic}", local / "gary.pub")
    public_copy(local / "gary.pub", f"{target}:{target_stage}/gary.pub")
    suffix = "terry" if tag == "woodpecker-mcp-tunnel" else "reg"
    sudo(target, "sh", target_scripts + "/prepare-" + suffix + ".sh", target_stage + "/gary.pub")
    # The existing administrative terminal must stay open; the next connection
    # is explicitly fresh, not a multiplexed channel.
    print(f"Keep an existing SSH admin session open on {target}.", flush=True)
    if input("Reload already-validated SSH policy? [yes/no] ").strip() != "yes":
        raise SystemExit("Stopped before SSH reload. Inspect the staged policy.")
    sudo(target, "systemctl", "reload", "ssh")
    remote(target, "true")
    export_public(target, "/etc/ssh/ssh_host_ed25519_key.pub", target_public)
    public_copy(f"{target}:{target_public}", local / "host.pub")
    fp = run("ssh-keygen", "-lf", str(local / "host.pub"), "-E", "sha256", capture=True).split()[1]
    # Fingerprint also comes from the pinned trusted admin SSH connection.
    expected = remote(target, "ssh-keygen", "-lf", "/etc/ssh/ssh_host_ed25519_key.pub", "-E", "sha256", capture=True).split()[1]
    if fp != expected:
        raise ValueError("Host public key changed during transfer")
    public_copy(local / "host.pub", f"{a.gary}:{gary_stage}/host.pub")
    return gary_stage + "/host.pub", fp


def install(a):
    if not a.apply:
        raise SystemExit("Installation changes hosts. Re-run with --apply after explicit approval.")
    r = read_receipt(a)
    check_host(a, "gary")
    if a.project == "woodpecker":
        check_host(a, "terry")
    if input(f"Install {a.project} from {r['commit']} on the verified hosts? [yes/no] ").strip() != "yes":
        raise SystemExit("No changes made")
    with tempfile.TemporaryDirectory(prefix="engage-public-") as d:
        local = Path(d)
        if a.project == "woodpecker":
            if not re.fullmatch(r"[1-9][0-9]*(,[1-9][0-9]*)*", a.repos):
                raise ValueError("Explicit positive repository allowlist required")
            if a.ci and not re.fullmatch(r"[1-9][0-9]*:[A-Za-z0-9._/-]+(,[1-9][0-9]*:[A-Za-z0-9._/-]+)*", a.ci):
                raise ValueError("Invalid CI allowlist")
            src = Path(a.repo).resolve() / "deploy"
            tscripts = distribute(a.terry, src)
            binary = str(Path(tscripts).parent / "woodpecker-mcp")
            public_copy(f"{a.reg}:{r['binary']}", local / "woodpecker-mcp")
            if digest(local / "woodpecker-mcp") != r["sha256"]:
                raise ValueError("Binary digest mismatch during transfer")
            public_copy(local / "woodpecker-mcp", f"{a.terry}:{binary}")
            target = "http://" + HOSTS["terry"] + ":8192"
            sudo(a.terry, "sh", tscripts + "/install-gateway.sh", binary, r["sha256"],
                 a.repos, a.ci, "http://" + HOSTS["terry"] + ":8000",
                 HOSTS["terry"], HOSTS["gary"])
            try:
                # Gary can reach the listener, but cannot authenticate without the gateway token.
                remote(a.gary, "sh", "-ec", 'test "$(curl --noproxy \'*\' -s -o /dev/null -w "%{http_code}" --max-time 5 "$1/health" || true)" = 401', "verify", target)
                # Reg is deliberately not allowed: a 403 is insufficient to prove host firewall isolation.
                remote(a.reg, "sh", "-ec", 'test "$(curl --noproxy \'*\' -s -o /dev/null -w "%{http_code}" --max-time 5 "$1/health" || true)" = 000', "verify", target)
                sudo(a.terry, "systemctl", "enable", "woodpecker-mcp.service")
            except (OSError, subprocess.CalledProcessError, KeyboardInterrupt):
                sudo(a.terry, "systemctl", "disable", "--now", "woodpecker-mcp.service")
                raise
            print("Woodpecker trusted-LAN transport accepted. Routy HTTPS target: " + target)
        else:
            if not all((a.client_cert, a.client_key, a.server_ca)):
                raise ValueError("Holodeck requires dedicated, already authorized relay principal on Reg")
            cert, key, ca = map(verify_path, (a.client_cert, a.client_key, a.server_ca))
            src = Path(a.repo).resolve() / "deploy/site-ingress"
            gscripts = distribute(a.gary, src)
            rscripts = distribute(a.reg, src)
            sudo(a.reg, "sh", rscripts + "/prepare-relay.sh", r["binary"], r["sha256"], cert, key, ca)
            rs = str(Path(rscripts).parent)
            export_public(a.reg, "/etc/holodeck-site-relay/relay.crt", rs + "/relay.crt")
            expected = remote(a.reg, "sha256sum", rs + "/relay.crt", capture=True).split()[0]
            public_copy(f"{a.reg}:{rs}/relay.crt", local / "relay.crt")
            if digest(local / "relay.crt") != expected:
                raise ValueError("Relay certificate changed during transfer")
            gcert = str(Path(gscripts).parent / "relay.crt")
            public_copy(local / "relay.crt", f"{a.gary}:{gcert}")
            hostkey, fp = enroll(a, a.reg, rscripts, gscripts, "holodeck-site-tunnel", local)
            sudo(a.gary, "sh", gscripts + "/activate-gary.sh", hostkey, fp, gcert)
            sudo(a.gary, "systemctl", "restart", "holodeck-site-tunnel")
            remote(a.gary, "sh", "-ec", 'for i in 1 2 3 4 5; do test "$(curl --cacert "$1" -s -o /dev/null -w "%{http_code}" --max-time 3 -H "Content-Type: application/json" -d "{}" https://127.0.0.1:9445/v1/tools/call || true)" = 403 && exit 0; sleep 2; done; exit 1', "verify", gcert)
            sudo(a.gary, "sh", gscripts + "/prepare-routy-trust.sh", gcert, expected)
            print("Holodeck local transport accepted. Routy HTTPS target: https://127.0.0.1:9445")
    print("No DNS, Routy restart, Site secrets or unrelated services changed. See commissioning runbooks.")


def acceptance(a):
    if not a.apply:
        raise SystemExit("Synthetic host acceptance executes work. Use --apply after review.")
    r = read_receipt(a)
    for value in (a.fixture, a.docker_socket, a.server_ca, a.client_cert, a.client_key, a.report):
        verify_path(value)
    if not SHA.fullmatch(a.fixture_sha256) or not re.fullmatch(r"[A-Za-z0-9_-]{1,80}", a.run_id):
        raise ValueError("Invalid fixture digest or stable run identity")
    if input("Run the dedicated synthetic acceptance suite on Reg? [yes/no] ").strip() != "yes":
        raise SystemExit("No workloads submitted")
    remote(a.reg, "python3", "-B", r["checkout"] + "/deploy/accept_suite.py",
           "--dedicated-host", "--package", r["release"], "--commit", r["commit"],
           "--arch", "arm64", "--manifest-sha256", r["manifest_sha256"],
           "--fixture", a.fixture, "--fixture-manifest-sha256", a.fixture_sha256,
           "--run-id", a.run_id, "--docker-socket", a.docker_socket,
           "--ca", a.server_ca, "--cert", a.client_cert, "--key", a.client_key,
           "--report", a.report)
    print("Inspect the actual host acceptance report on Reg:", a.report)


def verify(a):
    if not re.fullmatch(r"[a-z0-9-]+(?:\.[a-z0-9-]+)+", a.hostname):
        raise ValueError("Expected approved public DNS hostname")
    url = "https://" + a.hostname + ("/health" if a.project == "woodpecker" else "/v1/tools/call")
    args = [] if a.project == "woodpecker" else ["-H", "Content-Type: application/json", "--data", "{}"]
    code = run("curl", "--silent", "--show-error", "--max-time", "20", "-o", "/dev/null", "-w", "%{http_code}", *args, url, capture=True).strip()
    expected = "401" if a.project == "woodpecker" else "403"
    if code != expected:
        raise ValueError(f"Expected {expected}, got {code}; inspect ingress without disabling TLS")
    print(f"Verified public TLS and unauthenticated rejection: HTTP {code}. Authenticated MCP acceptance still required.")


def main():
    os.umask(0o077)
    p = argparse.ArgumentParser(description=__doc__)
    for name in HOSTS:
        p.add_argument("--" + name, default=name, help="existing trusted SSH alias")
    sub = p.add_subparsers(dest="action", required=True)
    sub.add_parser("preflight").set_defaults(fn=preflight)
    for action, fn in (("build", build), ("install", install), ("verify", verify)):
        s = sub.add_parser(action)
        s.add_argument("project", choices=("woodpecker", "holodeck"))
        if action != "verify":
            s.add_argument("--repo", required=True)
            s.add_argument("--receipt", required=True)
        if action == "build":
            s.add_argument("--commit", required=True)
            s.add_argument("--go", required=True, help="absolute trusted native Go path on Reg")
        elif action == "install":
            s.add_argument("--apply", action="store_true")
            s.add_argument("--repos", default="")
            s.add_argument("--ci", default="")
            for k in ("client-cert", "client-key", "server-ca"):
                s.add_argument("--" + k, help="absolute Reg path (not copied to laptop)")
        else:
            s.add_argument("--hostname", required=True)
        s.set_defaults(fn=fn)
    s = sub.add_parser("accept-holodeck")
    s.set_defaults(fn=acceptance, project="holodeck")
    s.add_argument("--apply", action="store_true")
    for k in ("repo", "receipt", "fixture", "fixture-sha256", "run-id", "docker-socket",
              "server-ca", "client-cert", "client-key", "report"):
        s.add_argument("--" + k, required=True)
    a = p.parse_args()
    try:
        for name in HOSTS:
            if not SAFE_HOST.fullmatch(getattr(a, name)):
                raise ValueError("Invalid SSH alias")
        a.fn(a)
    except (ValueError, OSError, subprocess.CalledProcessError) as exc:
        p.exit(1, f"Stopped: {exc}. Inspect the last host step; do not blindly replay a failed installer.\n")


if __name__ == "__main__":
    main()
