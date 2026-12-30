# Operation Engage: laptop commissioning

Use an approved, verified revision of PR 1. No production changes before
the independent validation gate passes. Commands below assume the checkout
is available on each relevant host at the same reviewed revision.

## Automated path (recommended)

From the laptop, use Python 3.8+ and existing trusted SSH aliases (defaults
are `gary`, `terry`, `reg`; override with options before the subcommand).
The script checks host identity and known host keys, stages the exact
reviewed source on Reg, builds verified native releases, transfers the gateway binary, and checks the source-restricted trusted-LAN
listener for Woodpecker. The separate Holodeck relay retains its restricted
SSH enrollment and tunnel checks. Git acquisition occurs on trusted machines outside Holosuites.
Receipts contain paths, commit and digests only. No private key or API token
is transferred to the laptop via the coordinator.

Have clean local checkouts of approved Woodpecker and Holodeck commits,
working SSH key authentication, the native verified Go toolchain and Go
module cache on Reg, and keep a separate administrative SSH terminal open
on Terry/Reg during each Holodeck SSH reload. Verify the expected LAN addresses.
Check memory/disk headroom before the Holodeck runtime preparation.

```sh
python3 deploy/commission-laptop.py preflight

# Set these from the independently reviewed PR heads and Reg toolchain.
WP_REPO=/absolute/woodpecker-mcp
HOLO_REPO=/absolute/holodeck
WP_SHA=APPROVED_WOODPECKER_COMMIT
HOLO_SHA=APPROVED_HOLODECK_COMMIT
REG_GO=/absolute/reg/go/bin/go

# 1. Build and verify on Reg, then install the bounded CI gateway.
python3 deploy/commission-laptop.py build woodpecker \
  --repo "$WP_REPO" --commit "$WP_SHA" --go "$REG_GO" --receipt wp-release.json
python3 deploy/commission-laptop.py install woodpecker --apply \
  --repo "$WP_REPO" --receipt wp-release.json --repos 1,3 --ci 1:main,3:main
```

Confirm repository IDs 1 and 3 are Smiddy and Holodeck, respectively.
Before starting the LAN listener, inspect Terry's existing firewall and
configure a persistent TCP/8192 rule allowing Gary only (and local
traffic); do not replace existing rules. The coordinator will ask for
confirmation and then verify that Gary receives HTTP 401 and Reg cannot
connect. The service is enabled at boot only after both checks pass. The direct LAN hop is unencrypted; public HTTPS and bearer
authentication remain mandatory. Grant `--ci 1:main,3:main` only after
approving those CI-only repositories and branches. Omit `--ci` for read-only. The installer prompts for the upstream
credential with echo disabled; the diagnostics token is optional. The
receipt is exclusive create; a failed host installer is NOT automatically
retried. Inspect the specific service and preserve existing SSH sessions.

Configure Routy to forward to `http://192.168.68.59:8192` after firewall
acceptance. No Woodpecker SSH tunnel is needed. Finish Woodpecker ingress and actual MCP acceptance before Holodeck
commissioning. Build Holodeck while waiting on CI if Reg has headroom:

```sh
python3 deploy/commission-laptop.py build holodeck \
  --repo "$HOLO_REPO" --commit "$HOLO_SHA" --go "$REG_GO" --receipt holo-release.json
```

The receipt records the verified release directory on Reg. Follow Holodeck's
release-acceptance, Jujutsu workspace and project development runbooks
to prepare the verified base images, dedicated rootless service, synthetic
acceptance fixture, separately authorized principal and Jujutsu project
policy. Do not use the production Docker daemon or administrative identity.
The existing preparation scripts perform fixture/policy generation and
the coordinated acceptance script runs the full synthetic suite:

```sh
python3 deploy/commission-laptop.py accept-holodeck --apply \
  --repo "$HOLO_REPO" --receipt holo-release.json \
  --fixture /private/fixture --fixture-sha256 REVIEWED_FIXTURE_DIGEST \
  --run-id acceptance-001 --docker-socket /run/user/UID/docker.sock \
  --server-ca /private/server-ca.crt --client-cert /private/acceptance.crt \
  --client-key /private/acceptance.key --report /private/acceptance-001

# Separate Site relay principal; do NOT use the acceptance/admin key.
python3 deploy/commission-laptop.py install holodeck --apply \
  --repo "$HOLO_REPO" --receipt holo-release.json \
  --client-cert /private/site-client.crt --client-key /private/site-client.key \
  --server-ca /private/server-ca.crt
```

The relay stage requires an already-running, authorized loopback supervisor
on Reg. It stages service-local Routy trust without restarting Routy.
Remaining human gates after each install:

- Add only the approved DNS and Routy route, back up existing config first,
  review changes, authorize restart and validate existing routes.
- Run `python3 deploy/commission-laptop.py verify woodpecker --hostname APPROVED_HOST`
  and later the analogous `verify holodeck` command to prove public TLS
  and unauthenticated rejection. Never disable certificate validation.
- In a fresh chat discover the existing Cupcake Party plugin's
  `gateway_identity` and use the verified Site-scoped identity. Enter
  each service's own secret directly into the existing Site environment,
  never chat or shell history. Publish the existing Site with the updated
  secret revision, without changing its audience or other integrations.
- Perform real authenticated CI inspection and Holodeck scoped synthetic
  session and representative Jujutsu project acceptance. A successful
  public TLS check alone is not launch.

The scripts are locally contract-tested; actual host conditions, policy
grants, release inputs, DNS, and service acceptance must still be verified.
No automatic production deployment or unrelated service changes are assumed.

## Manual fallback

## 1. Reg: validate and stage

In the gateway checkout, verify the intended commit and clean tree.
Run:

    sh deploy/build-gateway.sh /tmp/woodpecker-mcp-release

The output directory must not exist. Record commit, tree and SHA256SUMS.
Transfer the binary to Terry using an existing trusted administrative SSH
connection. The adapter is integrated into the existing Cupcake Party Site, not a
new Site. Verify hashes at
destination. Never transfer production credentials through Reg.

## 2. Terry: gateway

Obtain a dedicated Woodpecker API credential with the minimum available
repository permissions. Confirm the Smiddy and Holodeck repository IDs.
Inspect and restrict Terry's persistent firewall before installation. Allow
TCP/8192 on Terry's private interface from Gary only, plus local traffic;
reject other sources. Do not replace existing firewall rules, alter SSH,
or forward the port externally. Review the actual host firewall rather
than assuming a particular firewall manager.

From the reviewed checkout, install with the approved scope:

    sudo sh deploy/install-gateway.sh /absolute/path/to/woodpecker-mcp EXPECTED_SHA256 1,3 1:main,3:main http://192.168.68.59:8000 192.168.68.59 192.168.68.66

The final two arguments explicitly select temporary LAN mode. Omit them
for loopback-only. The installer prompts for confirmation of the firewall
and the dedicated API token with echo disabled. It verifies local
unauthenticated rejection and authenticated health. Confirm on Gary that
`curl --noproxy '*' --max-time 5 -s -o /dev/null -w '%{http_code}' http://192.168.68.59:8192/health`
returns 401; the same check on Reg must fail to connect (000). If either
check fails, disable and stop the gateway and inspect firewall and listener state.
Only after both checks pass, run `sudo systemctl enable woodpecker-mcp.service` on Terry.

## 3. Ingress and Site

Review and back up Routy configuration. Choose an unused DNS hostname.
Add HTTPS ingress to `http://192.168.68.59:8192`, verify certificate and
unauthenticated rejection, and verify existing routes. Do not modify
existing CI or Holodeck routes. Set the three server-side environment
values on the existing private Cupcake Party Site described in
commissioning.md. Read the gateway token directly from Terry's root-only
environment file into the Site secret field; do not paste it into chat.
Publish the existing Site with the updated secret revision and retain its
existing plugin and tools. The direct LAN hop is unencrypted until Fiere
Unix socket support is commissioned.

## 7. Acceptance

Invoke capabilities first, then health, version, pipelines for repo 1,
a current pipeline and its actual failed step's logs. Follow commissioning.md
for CI mutation and diagnostic acceptance. Compare pipeline commit with GitHub. Verify an
unauthorized repository and non-owner are rejected. Record evidence.
For Woodpecker rollback, remove only the new Routy route and stop/disable
`woodpecker-mcp.service`; remove only the dedicated firewall rule after
confirming no listener remains. `temporary-tunnel.md` describes the former
SSH transport, not the current Woodpecker path. No Smiddy production deployment.
