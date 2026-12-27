# Operation Engage: laptop commissioning

Use an approved, verified revision of PR 1. No production changes before
the independent validation gate passes. Commands below assume the checkout
is available on each relevant host at the same reviewed revision.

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
