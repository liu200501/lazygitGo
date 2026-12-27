"""Takes over herdr's rules for what coding agents show on their screens.

    python scripts/herdr-rules.py <checkout of https://github.com/herdrdev/herdr>

writes internal/agents/herdr/rules.json, which package agents reads. Put the
commit it was taken from into THIRD_PARTY_NOTICES.md as well, and herdr's
LICENSE if that has changed.
"""
import json
import pathlib
import subprocess
import sys
import tomllib

source = pathlib.Path(sys.argv[1])
target = pathlib.Path(__file__).parent.parent / "internal/agents/herdr/rules.json"
commit = subprocess.run(["git", "-C", source, "rev-parse", "HEAD"], check=True, capture_output=True, text=True).stdout.strip()
agents = []
for file in sorted((source / "src/detect/manifests").glob("*.toml")):
    manifest = tomllib.loads(file.read_text(encoding="utf-8"))
    agents.append({"id": manifest["id"], "version": manifest["version"], "rules": manifest["rules"]})
text = json.dumps({"source": "https://github.com/herdrdev/herdr", "commit": commit, "license": "Apache-2.0",
                   "changes": "Converted from the TOML files in src/detect/manifests; only the ID, version and rules of each agent are kept.",
                   "agents": agents},
                  ensure_ascii=False, indent=1)
target.write_text(text + "\n", encoding="utf-8", newline="\n")
