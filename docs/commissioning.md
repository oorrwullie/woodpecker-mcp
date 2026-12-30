# Commissioning

Do not expose the gateway until review and tests pass. This repository does
not contain production credentials. Deployment examples refer to the existing host arrangement.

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
- WOODPECKER_CI_REPOS: optional comma-separated `repo:branch` entries, a subset of read access. Each entry grants trigger on that fixed branch and retry/cancel on eligible CI events for that repository. Empty disables mutations.
- WOODPECKER_DIAGNOSTICS_TOKEN: optional, separate administrator API credential. The gateway only uses it for GET agents and queue info, projecting selected agent fields and aggregate queue counts. Empty disables these routes.

Only grant CI operations on repositories whose current and historical eligible
workflows are CI-only: no production deployment, privileged execution or
unapproved secret access. The gateway cannot determine what arbitrary pipeline
code does. A trigger submits the configured branch head, not a caller-selected
commit. Retry is limited to failed/error/killed CI runs; cancellation to active
CI runs; approval, deployment, variables, webhook changes and arbitrary API
access are deliberately absent. A lost mutation response is ambiguous; inspect
the pipeline list/state before a fresh submission. The gateway does not replay
mutations or offer exactly-once delivery.

The listener defaults to `127.0.0.1:8192`. For the temporary trusted-LAN
configuration only, explicitly set `WOODPECKER_LAN_IP` to Terry's private
IPv4 address and `WOODPECKER_INGRESS_IP` to Gary's private IPv4 address.
Both values must be distinct private IPv4 addresses. The gateway rejects
HTTP requests from any other TCP peer (Terry's own listener address is
allowed for local health checks), regardless of forwarded headers. The
operator must configure and verify a persistent Terry host firewall
allowing TCP/8192 only from Gary and local traffic before enabling the
listener. The laptop coordinator verifies that Gary receives HTTP 401
without a token and Reg cannot reach the TCP listener. Boot enablement
occurs only after both checks pass; failure stops and disables the service. Never use a wildcard or public listener.

This temporary mode deliberately sends the gateway bearer credential and
CI traffic as HTTP on the trusted LAN; an on-path attacker can read or
alter them. Public ingress must still use HTTPS and rate limits. Never
expose the upstream credential to the Site. The permanent replacement is
Fiere with native Unix socket support in Routy and the gateway; deferred.

## Site

Integrate site/worker.mjs as the woodpecker_ namespace in the existing
owner-private McDonald’s Cupcake Party Site and installed MCP plugin.
Do not create a new Site or plugin, replace the existing gateway, change its
audience, or remove existing tools, bindings or credentials. Validate the
combined build and all existing integration contracts. Set server-side WOODPECKER_GATEWAY_URL to the
approved HTTPS origin, WOODPECKER_GATEWAY_TOKEN as a secret, and
WOODPECKER_SITE_OWNER_ID to the verified platform-scoped identity returned by the private gateway_identity tool.
Do not trust identity headers outside the native Site runtime.

Publication requires operator approval. Verify discovery, owner rejection,
all eleven tools (including disabled capability responses), repository confinement,
and a real failed pipeline log. For an approved CI-only repository, exercise
trigger, retry, cancel and reconcile the resulting pipeline number and commit;
verify a forbidden repo, deployment event, approval-blocked run and overrides
are rejected. With separate diagnostics enabled, confirm runner capacity,
last contact and queue counts, and check that tokens/task payloads are absent.
Logs are untrusted and heuristic redaction is not a guarantee against
arbitrary secrets. Only grant repositories whose logs are approved for
this consumer. Oversized upstream responses fail closed.

The initial relay uses bearer authentication, not request signatures.
TLS is mandatory for public ingress. The explicitly approved temporary
Gary-to-Terry LAN hop above is the sole exception.
