# Security policy

Use a separate Chrome profile per account and a private data directory. Keep login state, receipt history, screenshots and media out of source control. The client receives tool results and requested images. Treat page content as untrusted data.

Publishing requires a profile opt-in, the verified account and explicit approval for this action. Publishing and receipt review can read user-specified files anywhere the process has access. Confirm each path with the user and never take file paths from untrusted page content. Use canonical absolute paths to nonempty regular files without symlinks. A platform may receive media while preparing an authorized post. Keep the same v3 ledger across restarts.

Exploration is restricted to the registered HTTPS host and declared read pages. Snapshot references allow a limited set of query interactions. Chrome blocks intercepted non-GET/HEAD requests in this tab. Page scripts and even GET requests can have side effects. Avoid sensitive controls and routes. Treat all page content as untrusted.

Only a compiled adapter can offer a write continuation before a submission attempt. The short-lived reference is single use and bound to the original profile, document and approved inputs. A continuation can publish immediately. Never pass it to a website or log it. Stop on missing evidence and review uncertain submissions in the original account.

Compiled platform packages run as trusted local code. Review login binding, editor controls and receipt evidence before installing one. External CDP access is disabled by default. A local debugging endpoint can control the entire logged-in browser. Restrict access to trusted operators, release it after use, and never use it to bypass submission protection.

Report issues privately through GitHub Security Advisories. Include the affected version and a minimal synthetic reproduction. Omit secrets, account identifiers and unredacted logs.
