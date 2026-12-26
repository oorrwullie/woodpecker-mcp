# Commissioning

Do not expose the gateway until review and tests pass. This repository does
not contain production credentials, hostnames or repository IDs.

## Verification

Run gofmt on all Go sources, then go test ./..., go test -race ./...,
go vet ./..., go build ./..., and node --test site/worker.test.mjs.
Record the exact tested commit. No hosted CI is required.

## Host

Build the binary and install it at /usr/local/bin/woodpecker-mcp.
Review deploy/woodpecker-mcp.service before installation. Create
/etc/woodpecker-mcp/gateway.env as root, mode 0600, with:

- WOODPECKER_URL: fixed trusted upstream origin.
- WOODPECKER_TOKEN: dedicated least-privilege upstream credential.
- GATEWAY_TOKEN: independent random credential, at least 32 characters.
- WOODPECKER_REPOS: comma-separated positive repository IDs.

The listener is loopback-only on port 8192. A reverse proxy on another
host cannot directly reach it. Do not change the bind address to a
public interface. Establish an authenticated encrypted private transport
or colocate ingress first. Public ingress must use HTTPS and rate limits.
Never expose the upstream credential to the Site.

## Site

Package site/worker.mjs as dist/server/index.js in a new owner-private
Site with MCP capability. Set server-side WOODPECKER_GATEWAY_URL to the
approved HTTPS origin, WOODPECKER_GATEWAY_TOKEN as a secret, and
WOODPECKER_SITE_OWNER_ID to the verified platform-scoped identity.
Do not trust identity headers outside the native Site runtime.

Publication requires operator approval. Verify discovery, owner rejection,
all five tools, repository confinement, and a real failed pipeline log.
Logs are untrusted and heuristic redaction is not a guarantee against
arbitrary secrets. Only grant repositories whose logs are approved for
this consumer. Oversized upstream responses fail closed.

The initial relay uses bearer authentication, not request signatures.
TLS is mandatory; do not deploy over unprotected cross-host HTTP.
