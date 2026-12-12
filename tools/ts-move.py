#!/usr/bin/env python3
"""Move the backend kit and the generators into ts/ (ADR-0025, ts plan 1.5).

Temporary: it lives only while root/feat/ts is the proving branch. Rerun it
after merging main into the branch: it is idempotent, moves whatever main
added under the old paths, and rewrites any import of an old path.

    python3 tools/ts-move.py      # from the repo root

What it does:
  1. git mv the kit packages lib/go/<pkg> -> ts/kit/<pkg>, and the
     generators tools/go/<cmd> -> ts/internal/<cmd>, tools/go/internal/layout ->
     ts/internal/layout. A folder already moved gets only the files main
     added since.
  2. Rewrites Go import paths (and the import paths the generators write
     into generated code) in api/, lib/, tools/, sdk/ and ts/:
     "lib/<pkg>..." -> "github.com/TrieOH/ts/kit/<pkg>...",
     "tools/internal/layout" -> "github.com/TrieOH/ts/internal/layout".
     OpenTelemetry meter names (otel.Meter("lib/...")) are kept: dashboards
     filter on them.
  3. Rewrites `go run tools/<cmd>` in the justfile (fold those into `ts gen` by hand).
Then run goimports and go mod tidy (the script prints the commands).
"""

import pathlib
import re
import subprocess
import sys

KIT = [
    "authz", "backend", "config", "database", "edgeroutes", "email", "errx",
    "fielderr", "httpcache", "httpserver", "jobs", "openapispec", "telemetry",
    "testdb", "validator", "xslices",
]
CMDS = ["problemgen", "gluegen", "strictmount"]
KIT_MOD = "github.com/TrieOH/ts/kit"
TS_MOD = "github.com/TrieOH/ts"

root = pathlib.Path(__file__).resolve().parent.parent


def git(*args):
    subprocess.run(["git", *args], cwd=root, check=True)


def move(src, dst):
    s, d = root / src, root / dst
    if not s.exists():
        return
    if not d.exists():
        d.parent.mkdir(parents=True, exist_ok=True)
        git("mv", src, dst)
        return
    # Already moved: carry over what was added at the old path since.
    for f in sorted(p for p in s.rglob("*") if p.is_file()):
        rel = f.relative_to(s)
        (d / rel).parent.mkdir(parents=True, exist_ok=True)
        git("mv", str(f.relative_to(root)), str((d / rel).relative_to(root)))


for pkg in KIT:
    move(f"lib/go/{pkg}", f"ts/kit/{pkg}")
# Since phase 2 the generators are packages in ts/internal/<cmd> behind
# `ts gen`; anything main adds under tools/go/<cmd> is a main package and
# lands there to be folded in by hand.
for cmd in CMDS:
    move(f"tools/go/{cmd}", f"ts/internal/{cmd}")
move("tools/go/internal/layout", "ts/internal/layout")

kit_re = re.compile(r'"lib/(' + "|".join(KIT) + r')(?=[/"\\.])')
changed = []
for top in ["api", "lib", "tools", "sdk", "ts"]:
    for f in (root / top).rglob("*.go"):
        if "node_modules" in f.parts:
            continue
        src = f.read_text()
        out = []
        for line in src.splitlines(keepends=True):
            if "Meter(" not in line:
                line = kit_re.sub(lambda m: '"' + KIT_MOD + "/" + m.group(1), line)
                line = line.replace('"tools/internal/layout"', '"' + TS_MOD + '/internal/layout"')
            out.append(line)
        new = "".join(out)
        if new != src:
            f.write_text(new)
            changed.append(str(f.relative_to(root)))

for path in ["justfile"]:
    p = root / path
    src = p.read_text()
    new = src
    for cmd in CMDS:
        new = new.replace(f"go run tools/{cmd}", f"go run {TS_MOD}/cmd/{cmd}")
    if new != src:
        p.write_text(new)
        changed.append(path)

print(f"rewrote {len(changed)} files")
print("next: goimports -w on them, then go mod tidy in ts, ts/kit, lib/go, tools/go and api/*")
if changed and "--list" in sys.argv:
    print("\n".join(changed))
