# Woodpecker MCP

A small, bounded gateway and private MCP relay for operating Woodpecker CI.
Inspect health, version, pipelines and redacted logs; optionally trigger,
retry and cancel CI and inspect runner/queue status. All authority is
configured at the gateway; callers cannot supply upstream URLs, credentials,
environment overrides, or deployment parameters.

See [commissioning](docs/commissioning.md) and the
[laptop session](docs/laptop-session.md) for verification and installation.
