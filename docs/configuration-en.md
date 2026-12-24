# v3 configuration

[中文](configuration.md) · [Setup](../README_EN.md)

Use the `v3/` subdirectory under `AI_SOCIAL_DATA_DIR` for profiles and `tasks.sqlite`. Defaults are `.local/data/v3/` for repository binaries under `bin/` and `~/.ai-social-mcp/v3/` for standalone builds. Use `AI_SOCIAL_CHROME` to select Chrome and `AI_SOCIAL_TZ` for timestamps without offsets (default UTC+8).

Call `social_connect` once. New sites require a lowercase slug and a public HTTPS homepage without a path or query. Close all windows opened by the call after login. Cancel to abandon. Connection success ends the task. Verify identity when a subsequent task needs it.

A secondary profile uses `platform:alias` and a separate directory with the alias appended. All profiles for a site share the same registered origin. Writes are off by default. List exact profiles in `AI_SOCIAL_CONNECTED_WRITES`, separated by commas, e.g. `xiaohongshu,douyin:work`. Restart after editing.

Use `social_inspect` with `live=true` to check identity, or `session="qr"` for supported QR sign-in. On logout, release the profile with `session="release"` and call `social_connect` with the same slot and `relogin=true` without a URL. Developer handoff via `session="cdp"` requires explicit `AI_SOCIAL_CDP=1`. Do not use CDP to bypass writes.

## Publication

An explicit request to publish authorizes that post. Drafting, inspection and troubleshooting do not. Ask only for unresolved details. Once the scope is clear, pass `platform`, `action="post.publish"`, the precise `account`, `confirm=true` and `args` to `social_run`. Query the platform schema with `social_inspect`. Users may delegate media selection or drafting within the approved scope. Pass canonical absolute paths to the selected, nonempty regular files. Paths must not contain symlinks. Existing files under `v3/media/` still work. The server removes temporary upload snapshots after use. Keep the original files available for review. Xiaohongshu accepts either `images` or `video` with optional topics and declarations. Specify `visibility` explicitly for both MP4 platforms. For an explicit WeChat Channels publish request with no specified audience, set `公开可见` (public). Stop if the user requires a private or scheduled post. Douyin also accepts `仅自己可见`.

Stop after `verified`. If the submission is uncertain, disconnected or contradictory, use `social_task` with the original `task_id`. For WeChat Channels and Douyin, optional `verify` takes the original title, content, video path, visibility and the actual displayed publication time in `published`. The editor success message must identify the same new work as the management list. Missing evidence leaves the outcome unknown.

Private Douyin videos also support an in-session check when the card has no ID. After a confirmed click and editor success or redirect, the original account must have one new matching card with the full text, publication time, video duration, privacy markers and a completed status. A `card_` receipt is local evidence. It cannot verify an older task by title.

If the ID was lost, check the original account’s post list. Queries without `verify` use SQLite only.

For Xiaohongshu, add `"verify":{}` to check a linked receipt against the creator console in the original profile. Private posts need matching ID, title, visibility and account evidence. If the success page omits the ID for a non-public note, the original account must show exactly one new note with that title, matching visibility and a publication minute within the submission window. An editor confirmation (`accepted`) or a processing row (`processing`) is insufficient. Only `submission=verified` confirms success. Use the exact `read_pages` URL returned by `social_inspect` for read-only viewing. Old tasks without linked evidence remain unresolved.

## Smart handoff

For missing queries or `next=explore`, open a registered page and use `act` with the current control's `ref` and an `op` from `ops`. Supported controls allow scrolling, opening tabs or disclosures, typing search terms, pressing ArrowUp, ArrowDown or Escape and selecting an option by label. Pass values in `text`. Use the new snapshot after each action. Only report completed work with `business` and `key` on close.

For writes, only `not_sent` with `next=act` allows handoff. Immediately call `social_browser` with the original `platform`, `action=act`, and the returned `data.op` and `data.ref`. This can submit the original post. No replacement inputs are accepted. The single-use reference expires after two minutes, editor reuse, release or restart. Douyin and Channels support accessible title and submit controls. Xiaohongshu supports upload via a tab role. Exploration cannot upload or submit.

On `deliver_then_repair`, deliver the result first. Use `data.repair_path` and the initial failure for regression tests. Test completed writes offline only. Keep delivery and maintenance timings separate.
