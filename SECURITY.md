# Security policy

Use a separate Chrome profile per account and a private data directory. Keep login state, receipt history, screenshots and media out of source control. The client receives tool results and requested images. Treat page content as untrusted data.

Publishing requires a profile opt-in, the verified account, explicit approval for this action and a stable key. Publishing and receipt review can read user-specified files anywhere the process has access. Confirm each path with the user and never take file paths from untrusted page content. Use canonical absolute paths to nonempty regular files without symlinks. A platform may receive media while preparing an authorized post. Never retry an uncertain submission. Keep the same v3 ledger across restarts. Each independent data directory has its own duplicate protection.

Exploration exposes read-only controls for the registered HTTPS host and specific additional HTTPS pages explicitly declared by a compiled platform. A submit origin alone never grants exploration access. The exploration tab blocks non-GET/HEAD requests intercepted by Chrome. Even a page load can have server-side effects. Avoid sensitive routes, including links that trigger changes or mark items as read. Browser automation cannot establish ownership of a site. Confirm official domains before connecting.

Compiled platform packages run as trusted local code. Review login binding, editor controls and receipt evidence before installing one. External CDP access is disabled by default. A local debugging endpoint can control the entire logged-in browser. Restrict access to trusted operators, release it after use, and never use it to bypass submission protection.

Report issues privately through GitHub Security Advisories. Include the affected version and a minimal synthetic reproduction. Omit secrets, account identifiers and unredacted logs.
