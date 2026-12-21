# Security Policy

## Security Boundaries

`ai-social-mcp` is designed around local-first execution and strict safety boundaries:

- **Built-in writes** require an explicit platform or profile opt-in, per-action `confirm=true` and a unique idempotency key. Browser interactions can change account state and require explicit authorization for any write.
- **Sandboxed built-in browser (`social_browser`)**: No arbitrary JS `eval`; built-in platforms enforce official domain allowlists; extra platforms block `file://`, embedded credentials, and loopback/private-network SSRF (re-checked after redirects); uploads require `confirm=true` and are restricted to regular non-symlink files inside `<data_dir>/media`.
- **External CDP** via `social_inspect(session="cdp")` or the compatibility tool `social_account(action="cdp")` is disabled unless `AI_SOCIAL_CDP=1` is explicitly set, and only listens on `127.0.0.1` with a bounded lease.
- **Local storage** keeps browser profiles, the SQLite ledger and local media under the configured data directory. Tool results, including requested screenshots, are returned to your MCP client. Authorized uploads send selected files to the target site.

## Reporting a Vulnerability

If you discover a security issue (such as SSRF bypass, path traversal in media uploads, domain allowlist bypass, or unintended credential exposure):

1. **Do not** open a public GitHub Issue with exploit details.
2. Report it privately via GitHub **Security Advisories** (`Security` → `Report a vulnerability`) in this repository.
3. Include a minimal reproduction, affected version, and sanitized logs without real cookies, tokens, or account identifiers.
