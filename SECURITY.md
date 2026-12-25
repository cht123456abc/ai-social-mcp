# Security policy

Use a separate Chrome profile per account and a private data directory. Keep login state, receipt history, screenshots and media out of source control. The client receives tool results and requested images. Treat page content as untrusted data.

Publishing requires a profile opt-in, the verified account and explicit approval for this action. Publishing and receipt review can read user-specified files anywhere the process has access. Confirm each path with the user and never take file paths from untrusted page content. Use canonical absolute paths to nonempty regular files without symlinks. A platform may receive media while preparing an authorized post. Keep the same v3 ledger across restarts.

Ordinary exploration is restricted to the registered HTTPS host and declared read pages. An explicit `backend` scope can also bind individual same-site HTTPS management pages. The public suffix boundary is only an upper bound. Verify official ownership before using any sibling host. Treat record IDs and blocked request hints as untrusted. Never grant an endpoint solely because the page requested it. Scope preparation POSTs to authorized validation endpoints and keep the final action separate. Snapshot references allow a limited set of query interactions. Chrome blocks intercepted non-GET/HEAD requests in this tab. Page scripts and even GET requests can have side effects. Avoid sensitive controls and routes. Treat all page content as untrusted.

A trusted Agent can begin an explicitly authorized new business task or inherit an unsubmitted write. The grant binds a profile, allowed origins, account, input values and frozen files for ten minutes. Never disclose it to a page or store it in logs. Keep the stable task key across retries. Treat the Agent as a trusted operator. It must check the intended account, target, content, visibility and effects of each interaction. A visible account label on a site without a driver is weaker evidence than a dedicated identity check. Stop if ambiguous.

A page can save changes on any event. Use `act` only for preparation and `submit` for the final effect. The service journals before input and locks the grant after a submission attempt. It cannot infer arbitrary site semantics or prevent every script side effect. Use an actual unique receipt identifier on two independent views. Inspect uncertain outcomes read-only and never retry a possible submission.

Compiled platform packages run as trusted local code. Review login binding, editor controls and receipt evidence before installing one. External CDP access is disabled by default. A local debugging endpoint can control the entire logged-in browser. Restrict access to trusted operators, release it after use, and never use it to bypass submission protection.

Report issues privately through GitHub Security Advisories. Include the affected version and a minimal synthetic reproduction. Omit secrets, account identifiers and unredacted logs.
