# Temporary ingress commissioning

Historical alternative for Woodpecker; the approved temporary trusted-LAN deployment uses no persistent SSH tunnel. See laptop-session.md.

Operator approval is required before installation. This temporary transport
will be retired after Routy Sidekick is commissioned and independently verified.

## Preflight

On Gary (192.168.68.66) and Terry (192.168.68.59), confirm host identity,
SSH availability, port 8192 availability and existing SSH configuration.
Keep an existing administrative SSH session open on Terry during changes.
Use only the independently validated gateway revision. Do not copy private
keys or tokens into chat, repository files or shell history.

## Gary: identity

Create a dedicated system account woodpecker-mcp-tunnel with nologin shell.
Create /etc/woodpecker-mcp-tunnel owned by root, group of that account, mode
0750. Generate an Ed25519 key with no passphrase in that directory; private
key owned by the account mode 0600. Transfer only its public key to Terry.
Obtain Terry's Ed25519 host public key through an already trusted admin
session, verify fingerprint and install a known_hosts entry for
192.168.68.59 in the directory, root owned and readable by the service.

## Terry: restricted account

Create the same dedicated system account with a private home and nologin.
Install Gary's public key in its authorized_keys with options:
`from="192.168.68.66",restrict,port-forwarding,permitopen="127.0.0.1:8192"`.
Set home and .ssh permissions appropriately; authorized_keys mode 0600.
Install deploy/sshd-woodpecker-mcp-tunnel.conf in sshd_config.d only after
confirming the Include directive and existing Match ordering.
Run sshd -t and inspect sshd -T -C user=woodpecker-mcp-tunnel,host=gary,addr=192.168.68.66.
Reload (not restart) SSH only after validating effective restrictions.
Verify the existing administrative session and a new admin connection.

## Terry: gateway

Follow commissioning.md using the verified binary and dedicated upstream
credential. Use WOODPECKER_URL=http://192.168.68.59:8000 and initial
WOODPECKER_REPOS=1. Generate a separate gateway token locally.
Confirm gateway binds only to 127.0.0.1:8192. Unauthenticated requests must
return 401; authenticated health, version, pipeline and log requests must
succeed. Do not print credentials. Verify an out-of-scope repo is rejected.

## Gary: transport and ingress

Install deploy/woodpecker-mcp-tunnel.service, daemon-reload, enable and start.
Confirm active state and loopback-only listener; test unauthenticated health
returns 401 through the tunnel. Confirm restart reconnects.
Choose a dedicated DNS hostname and configure Routy HTTPS ingress to
http://127.0.0.1:8192 only after reviewing existing config and taking backup.
Verify HTTPS certificate and authentication before Site publication.
Never expose port 8192 directly. Existing CI UI and agent routes are unchanged.

## Acceptance

Publish the verified combined gateway on the existing owner-private
Cupcake Party Site, retaining all other tools and server secrets.
Verify the eleven Woodpecker tools within the shared plugin, enabled capabilities, exact pipeline commit and a real failed step log.
Verify non-owner and unauthorized repository rejection.
Record gateway commit/tree, host service states and actual tool results,
without credentials. No production Smiddy deployment is authorized here.

## Rollback

Revoke only Woodpecker gateway access; do not disable/unpublish the shared
Site. Remove only the Woodpecker Routy route and DNS record,
disable and stop woodpecker-mcp-tunnel on Gary and woodpecker-mcp on Terry.
Remove only the dedicated SSH authorized key and Match fragment, validate
sshd -t and reload. Revoke dedicated Woodpecker credential and gateway token.
Remove dedicated key material and accounts after confirming no dependents.
Do not alter the existing Reg agent tunnel, Holodeck tunnel or CI UI route.
