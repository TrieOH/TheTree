#!/usr/bin/env python3
"""Checks the patch notes in docs/patch-notes/<product>.md (see its README).

    patch-notes.py check [--rev REV]              every file's format
    patch-notes.py tag TAG [--rev REV] [--ci]     that a release has its note

Files are read from git, not the working tree: from REV, or from the index
without one, so the hooks judge exactly what is being committed or pushed.

What a release needs, by its version:

    below 1.0    minor: a note    patch: asks
    1.0 and up   major: a note    minor: asks    patch: nothing
    -hotfix.N    nothing is checked

A tag whose product has no file in docs/patch-notes (an SDK, a Pages site)
needs nothing. "Asks" is a y/N question on the terminal;
PATCH_NOTE=skip answers it beforehand, and --ci, which can't ask, only warns.
"""

import argparse
import datetime
import json
import os
import re
import subprocess
import sys

NOTES = "docs/patch-notes"
IMAGES = "assets/patch-notes"
IMAGE_TYPES = {"png", "jpg", "jpeg", "gif", "webp", "avif"}
IMAGE_MAX_BYTES = 500_000
TYPES = {"new", "improved", "fixed", "breaking"}
READERS = {"users", "developers"}
FIELDS = ("Date", "Tag", "Type", "For")

# Release days are days in Brazil, wherever this runs (CI is on UTC).
BRAZIL = datetime.timezone(datetime.timedelta(hours=-3))

# A command's release counts as its product's: cli/go/wspr/v1.0.0 is WSPR's.
TAG = re.compile(r"(?:cli/go/)?(?P<product>[a-z0-9]+)(?P<ui>-ui)?/v(?P<version>\d+\.\d+\.\d+)(?P<hotfix>-hotfix\.\d+)?")
FIELD = re.compile(r"- \*\*(?P<name>[^*:]+):\*\*(?P<value>.*)")
IMAGE = re.compile(r"!\[(?P<alt>[^\]]*)\]\((?P<path>[^)\s]+)(?:\s+\"[^\"]*\")?\)")


def git(*args):
    """git's output as bytes, or None when it fails (no such file, say)."""
    done = subprocess.run(["git", *args], capture_output=True)
    return done.stdout if done.returncode == 0 else None


def read(rev, path):
    raw = git("show", f"{rev}:{path}")
    return None if raw is None else raw.decode("utf-8")


def size(rev, path):
    raw = git("cat-file", "-s", f"{rev}:{path}")
    return None if raw is None else int(raw)


def products(rev):
    listing = git("ls-tree", "--name-only", rev, f"{NOTES}/") if rev else git("ls-files", "--", f"{NOTES}/")
    if listing is None:
        sys.exit(f"patch-notes: git can't list {NOTES} at {rev or 'the index'}")
    names = (re.fullmatch(rf"{NOTES}/([a-z0-9]+)\.md", line) for line in listing.decode().splitlines())
    return [name[1] for name in names if name]


def parse(text):
    """The file's notes, top down: {line, title, fields, body}, body as (line, text) without code."""
    notes, fence = [], None
    for number, line in enumerate(text.splitlines(), 1):
        mark = re.match(r" {0,3}(`{3,}|~{3,})", line)
        if fence:
            if mark and mark[1].startswith(fence) and not line.strip().strip(fence[0]):
                fence = None
            continue
        if mark:
            fence = mark[1]
            if notes:
                notes[-1]["body"].append((number, "(code)"))
            continue
        if re.match(r"##(\s|$)", line):
            notes.append({"line": number, "title": line[2:].strip(), "fields": [], "body": []})
        elif notes:
            note = notes[-1]
            field = FIELD.fullmatch(line.rstrip())
            if field and not note["body"]:
                note["fields"].append((number, field["name"].strip(), field["value"].strip()))
            elif line.strip():
                note["body"].append((number, re.sub(r"`[^`]*`", "(code)", line)))
    return notes


def check_product(rev, product):
    """(notes, problems) of one product's file; a problem is "file:line: text"."""
    path = f"{NOTES}/{product}.md"
    text = read(rev, path)
    notes, problems = parse(text or ""), []

    def bad(line, message):
        problems.append(f"{path}:{line}: {message}")

    above = None
    for note in notes:
        at = note["line"]
        if not note["title"]:
            bad(at, "the note has no title")

        values = {}
        for line, name, value in note["fields"]:
            if name not in FIELDS:
                bad(line, f'unknown field "{name}"; a note has {", ".join(FIELDS)}')
            elif name in values:
                bad(line, f"{name} is there twice")
            values[name] = value
        for name in FIELDS:
            if not values.get(name):
                bad(at, f"the note needs a {name}")
        note["tag"], note["date"] = values.get("Tag"), None

        if values.get("Date"):
            try:
                note["date"] = datetime.datetime.strptime(values["Date"], "%Y-%m-%d").date()
                if values["Date"] != note["date"].isoformat():
                    raise ValueError
            except ValueError:
                note["date"] = None
                bad(at, f'Date is YYYY-MM-DD, not "{values["Date"]}"')
        if note["date"]:
            if above and note["date"] > above:
                bad(at, f"newest goes on top: this note ({note['date']}) is newer than the one above it ({above})")
            above = note["date"]

        if values.get("Tag"):
            tag = TAG.fullmatch(values["Tag"])
            if not tag or tag["product"] != product:
                bad(at, f'Tag is one release, {product}/v1.2.3, {product}-ui/v1.2.3 or cli/go/{product}/v1.2.3, not "{values["Tag"]}"')
        if values.get("Type") and values["Type"] not in TYPES:
            bad(at, f'Type is one of {", ".join(sorted(TYPES))}, not "{values["Type"]}"')
        if values.get("For"):
            readers = [reader.strip() for reader in values["For"].split(",")]
            if not set(readers) <= READERS or len(readers) != len(set(readers)):
                bad(at, f'For is users, developers or both ("users, developers"), not "{values["For"]}"')

        if not note["body"]:
            bad(at, "the note has no text")
        for line, content in note["body"]:
            check_images(rev, product, content, lambda message, line=line: bad(line, message))
    return notes, problems


def check_images(rev, product, content, bad):
    folder = f"{IMAGES}/{product}/"
    if "<img" in content.lower() or "![" in IMAGE.sub("", content):
        bad(f"write images as ![what it shows](../../{folder}name.webp)")
    for image in IMAGE.finditer(content):
        path = image["path"]
        if not image["alt"].strip():
            bad(f"{path} needs a description between the [ ]")
        if not path.startswith(f"../../{folder}") or ".." in path[6:]:
            bad(f"{path} has to be in ../../{folder}")
            continue
        path = path[6:]
        if path.rsplit(".", 1)[-1] not in IMAGE_TYPES:
            bad(f"{path} has to be one of {', '.join(sorted(IMAGE_TYPES))}")
        size_ = size(rev, path)
        if size_ is None:
            bad(f"{path} doesn't exist (is it added to git?)")
        elif size_ > IMAGE_MAX_BYTES:
            bad(f"{path} is {size_ // 1000} KB; the limit is {IMAGE_MAX_BYTES // 1000} KB")


def need(version):
    """What a release of this version needs: "note", "ask" or "nothing"."""
    major, minor, patch = map(int, version.split("."))
    level = 2 if minor == patch == 0 else 1 if patch == 0 else 0
    if major == 0:
        level += 1
    return ("nothing", "ask", "note")[min(level, 2)]


def push_day(ci):
    """Today, or in CI the day the tag was pushed: a rerun keeps the first run's event."""
    if ci:
        with open(os.environ["GITHUB_EVENT_PATH"], encoding="utf-8") as file:
            pushed = json.load(file)["repository"]["pushed_at"]
        if isinstance(pushed, int):
            return datetime.datetime.fromtimestamp(pushed, BRAZIL).date()
        return datetime.datetime.fromisoformat(pushed.replace("Z", "+00:00")).astimezone(BRAZIL).date()
    return datetime.datetime.now(BRAZIL).date()


def confirm(question):
    """The answer typed on the terminal (a hook's stdin is git's), or None without one."""
    try:
        with open("/dev/tty", "r+b", buffering=0) as tty:
            tty.write(f"{question} [y/N] ".encode())
            return tty.readline().decode(errors="replace").strip().lower() in ("y", "yes")
    except OSError:
        return None


def fail(problems, ci):
    for problem in problems:
        print(f"::error::{problem}" if ci else f"  ✗ {problem}")
    return 1


def check(rev):
    problems = [problem for product in products(rev) for problem in check_product(rev, product)[1]]
    if problems:
        return fail(problems, False)
    print("✓ patch notes are valid")
    return 0


def check_tag(name, rev, ci):
    tag = TAG.fullmatch(name)
    if not tag or tag["hotfix"] or tag["product"] not in products(rev):
        return 0

    path = f"{NOTES}/{tag['product']}.md"
    notes, problems = check_product(rev, tag["product"])
    mine = [note for note in notes if note["tag"] == name]
    day = push_day(ci) if mine else None
    for note in mine:
        if note["date"] and note["date"] != day:
            problems.append(f"{path}:{note['line']}: {name} is released on {day}, but its note says {note['date']}")
    if problems:
        return fail(problems, ci)
    if mine:
        print(f"✓ {name} has its patch note")
        return 0

    needs = need(tag["version"])
    if needs == "nothing":
        return 0
    missing = f"no patch note for {name} in {path}"
    if needs == "note":
        return fail([f"{missing}, and this release needs one"], ci)
    if ci:
        print(f"::warning::{missing}")
        return 0
    if os.environ.get("PATCH_NOTE") == "skip":
        print(f"  ⚠ {missing} (PATCH_NOTE=skip)")
        return 0
    answer = confirm(f"There is {missing}. Push it anyway?")
    if answer is None:
        return fail([f"{missing}. To push it anyway: PATCH_NOTE=skip git push ..."], ci)
    return 0 if answer else fail(["push cancelled"], ci)


def main():
    parser = argparse.ArgumentParser(description="Checks the patch notes in docs/patch-notes.")
    commands = parser.add_subparsers(dest="command", required=True)
    command = commands.add_parser("check")
    command.add_argument("--rev", default="")
    command = commands.add_parser("tag")
    command.add_argument("tag")
    command.add_argument("--rev", default="HEAD")
    command.add_argument("--ci", action="store_true")
    args = parser.parse_args()
    return check(args.rev) if args.command == "check" else check_tag(args.tag, args.rev, args.ci)


if __name__ == "__main__":
    sys.exit(main())
