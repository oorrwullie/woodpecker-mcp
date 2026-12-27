# Operation Engage: laptop commissioning

Use an approved, verified revision of PR 1. No production changes before
the independent validation gate passes. Commands below assume the checkout
is available on each relevant host at the same reviewed revision.

## Automated path (recommended)

From the laptop, use Python 3.8+ and existing trusted SSH aliases (defaults
are `gary`, `terry`, `reg`; override with options before the subcommand).
The script checks host identity and known host keys, stages the exact
reviewed source on Reg, builds verified native releases, transfers only
public enrollment material and the gateway binary, and performs tunnel
restart checks. Git acquisition occurs on trusted machines outside Holosuites.
Receipts contain paths, commit and digests only. No private key or API token
is transferred to the laptop via the coordinator.

Have clean local checkouts of approved Woodpecker and Holodeck commits,
working SSH key authentication, the native verified Go toolchain and Go
module cache on Reg, and keep a separate administrative SSH terminal open
on Terry/Reg during each SSH reload. Verify the expected LAN addresses.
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
  --repo "$WP_REPO" --receipt wp-release.json --repos 1
```

Confirm repository ID 1 is Smiddy before installation; this starts
read-only. Add `--ci 1:main` only after explicitly approving that branch
and eligible CI-only workflows. The installer prompts for the upstream
credential with echo disabled; the diagnostics token is optional. The
receipt is exclusive create; a failed host installer is NOT automatically
retried. Inspect the specific service and preserve existing SSH sessions.

Finish Woodpecker ingress and actual MCP acceptance before Holodeck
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
repository permissions. Confirm repository ID 1 is Smiddy.
From the reviewed checkout:

    sudo sh deploy/install-gateway.sh /absolute/path/to/woodpecker-mcp EXPECTED_SHA256 1 1:main

The example grants Smiddy read and CI-only operation authority; omit the fourth
argument to keep it read-only until its workflows have been checked. The fifth
argument optionally overrides the existing Terry Woodpecker origin. Enter the
dedicated repository token at the hidden prompt, followed by a separate
diagnostics token only if authorized. Confirm health acceptance.
If validation fails, stop and diagnose rather than rerunning installers.

## 3. Gary: generate identity

    sudo sh deploy/prepare-gary.sh

Copy only the emitted public key to a file on Terry through trusted SSH.

## 4. Terry: enroll

    sudo sh deploy/prepare-terry.sh /absolute/path/to/gary.pub

Keep the existing administrative connection open. Verify effective SSH
policy and reload the existing SSH service only after review:

    sudo systemctl reload ssh

Verify a second administrative connection. Transfer Terry's host public
key to Gary via trusted administrative SSH; independently compare the
fingerprint emitted by the enrollment script.

## 5. Gary: activate

    sudo sh deploy/activate-gary.sh /absolute/path/to/terry-host.pub SHA256:FINGERPRINT

Confirm the service is active and port 8192 is loopback only.
Restart the tunnel once and verify unauthenticated health still returns 401.

## 6. Ingress and Site

Review and back up Routy configuration. Choose an unused DNS hostname.
Add HTTPS ingress to http://127.0.0.1:8192 and verify certificate and
unauthenticated rejection. Do not modify existing CI or Holodeck routes.
Set the three server-side environment values on the existing private
Cupcake Party Site described in commissioning.md. Publish the verified
combined gateway only after approval; retain its existing plugin and tools. Read the
gateway token directly from Terry's root-only environment file into the
Site secret field; do not paste it into chat.

## 7. Acceptance

Invoke capabilities first, then health, version, pipelines for repo 1,
a current pipeline and its actual failed step's logs. Follow commissioning.md
for CI mutation and diagnostic acceptance. Compare pipeline commit with GitHub. Verify an
unauthorized repository and non-owner are rejected. Record evidence.
Use temporary-tunnel.md for rollback. No Smiddy production deployment.
