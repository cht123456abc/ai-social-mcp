"""Stage the release documentation from the same files used by source agents."""
from pathlib import Path
import re
import shutil
import sys

root = Path(__file__).resolve().parents[1]
stage = Path(sys.argv[1]).resolve()
stage.mkdir(parents=True, exist_ok=True)
for name in (
    "LICENSE", "README.md", "README_EN.md", "assets/logo.png", "VISION.md",
    "SECURITY.md", "docs/configuration.md",
    ".agents/skills/ai-social-connect/SKILL.md",
    ".agents/skills/ai-social-ops/SKILL.md",
):
    target = stage / name
    target.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(root / name, target)

entry = (root / "AGENTS.md").read_text(encoding="utf-8")
shared, marker, _ = entry.partition("\n## 源码维护\n")
if not marker or not shared.strip():
    raise SystemExit("Expected shared and source-only sections in AGENTS.md")
(stage / "AGENTS.md").write_text(shared.rstrip() + "\n", encoding="utf-8")

# Check local Markdown links and the README logo, including hidden skill paths.
for doc in stage.rglob("*.md"):
    text = doc.read_text(encoding="utf-8")
    for url in re.findall(r'\]\(([^)]+)\)|<img src="([^"]+)"', text):
        link = url[0] or url[1]
        if link.startswith("https://"):
            continue
        path, _, anchor = link.partition("#")
        target = (doc.parent / path).resolve() if path else doc
        if not target.is_relative_to(stage) or not target.is_file():
            raise SystemExit(f"{doc.name}: missing local file {link}")
        if anchor and not re.search(r"^#+ " + re.escape(anchor) + "$",
                                    target.read_text(encoding="utf-8"), re.M):
            raise SystemExit(f"{doc.name}: missing heading {link}")
        if not doc.name.startswith("README") and target.name.startswith("README"):
            raise SystemExit(f"{doc.name}: agent guidance must not depend on {link}")

# A standalone distribution must explain both discovery routes and recovery.
guide = (stage / "docs/configuration.md").read_text(encoding="utf-8")
for term in ("social_inspect", "capabilities", "browser_actions", "data.verify",
             "authorize.resume_task", "not_sent", "unknown", "verified"):
    if term not in guide:
        raise SystemExit(f"Missing standalone guidance for {term}")
