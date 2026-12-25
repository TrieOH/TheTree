#!/usr/bin/env python3
"""Tests for patch-notes.py, each in a throwaway git repo:

    python3 tools/patch-notes-test.py
"""

import datetime
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).with_name("patch-notes.py")
BRAZIL = datetime.timezone(datetime.timedelta(hours=-3))
TODAY = datetime.datetime.now(BRAZIL).date()
YESTERDAY = TODAY - datetime.timedelta(days=1)


def note(tag="identityx/v0.63.0", date=TODAY, kind="new", readers="users", body="Text.", title="Title"):
    return f"## {title}\n\n- **Date:** {date}\n- **Tag:** {tag}\n- **Type:** {kind}\n- **For:** {readers}\n\n{body}\n\n"


class PatchNotes(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.repo = pathlib.Path(folder.name)
        # a hook's GIT_DIR and GIT_INDEX_FILE would point these at the real repo
        self.env = {key: value for key, value in os.environ.items() if not key.startswith("GIT_")}
        self.env.pop("PATCH_NOTE", None)
        self.git("init", "-q")
        self.write("docs/patch-notes/README.md", "## Not a product\n")

    def git(self, *args):
        subprocess.run(["git", *args], cwd=self.repo, env=self.env, check=True, capture_output=True)

    def write(self, path, content):
        file = self.repo / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_bytes(content if isinstance(content, bytes) else content.encode())
        self.git("add", path)

    def notes(self, *notes):
        self.write("docs/patch-notes/identityx.md", "# IdentityX\n\n" + "".join(notes))

    def run_script(self, *args, **env):
        # a new session has no terminal, so nothing here can stop to ask
        done = subprocess.run(
            [sys.executable, "-I", str(SCRIPT), *args],
            cwd=self.repo, env={**self.env, **env}, capture_output=True, text=True, start_new_session=True,
        )
        self.assertEqual(done.stderr, "")
        return done.returncode, done.stdout

    def tag(self, name, *args, **env):
        self.git("-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "x", "--allow-empty", "--no-verify")
        return self.run_script("tag", name, *args, **env)

    def assert_bad(self, text, *notes):
        self.notes(*notes)
        code, out = self.run_script("check")
        self.assertEqual(code, 1, out)
        self.assertIn(text, out)

    def assert_good(self, *notes):
        self.notes(*notes)
        code, out = self.run_script("check")
        self.assertEqual(code, 0, out)

    def test_valid(self):
        self.assert_good()
        self.assert_good(note(), note(), note("identityx-ui/v0.16.0", YESTERDAY, "breaking", "users, developers"))

    def test_fields(self):
        self.assert_bad("Type is one of", note(kind="fixd"))
        self.assert_bad("For is users", note(readers="everyone"))
        self.assert_bad("Date is YYYY-MM-DD", note(date="22/12/2026"))
        self.assert_bad("Date is YYYY-MM-DD", note(date="2026-1-2"))
        self.assert_bad("Tag is one release", note("identityx/v0.63.0, identityx-ui/v0.16.0"))
        self.assert_bad("Tag is one release", note("payssage/v0.25.0"))
        self.assert_bad("needs a Date", "## Title\n\nText.\n")
        self.assert_bad("unknown field", note().replace("**For:**", "**To:**"))
        self.assert_bad("no title", note(title=""))
        self.assert_bad("no text", note(body=""))

    def test_newest_on_top(self):
        self.assert_bad("newest goes on top", note(date=YESTERDAY), note(date=TODAY))

    def test_code_is_not_a_note_or_an_image(self):
        self.assert_good(note(body="```md\n## Heading\n![](x.png)\n```\n\nUse `![](x.png)`."))

    def test_images(self):
        path = "assets/patch-notes/identityx/a.webp"
        good = note(body=f"![A page](../../{path})")
        self.assert_bad("doesn't exist", good)
        self.write(path, b"x")
        self.assert_good(good)
        self.assert_bad("needs a description", note(body=f"![](../../{path})"))
        self.assert_bad("has to be in", note(body="![A page](https://example.com/a.webp)"))
        self.assert_bad("write images as", note(body='<img src="a.webp">'))
        self.write(path, b"x" * 500_001)
        self.assert_bad("the limit is 500 KB", good)

    def test_checks_the_index_not_the_working_tree(self):
        self.notes(note(kind="fixd"))
        (self.repo / "docs/patch-notes/identityx.md").write_text("# IdentityX\n")
        self.assertEqual(self.run_script("check")[0], 1)

    def test_release_without_a_note(self):
        self.notes()
        for name, blocks, asks in [
            ("identityx/v0.63.0", True, False),
            ("identityx-ui/v0.16.0", True, False),
            ("identityx/v0.63.1", False, True),
            ("identityx/v1.0.0", True, False),
            ("identityx/v2.0.0", True, False),
            ("identityx/v1.1.0", False, True),
            ("identityx/v1.1.1", False, False),
            ("identityx/v0.63.0-hotfix.1", False, False),
            ("cli/go/identityx/v1.0.0", True, False),
            ("cli/go/identityx/v1.1.0", False, True),
            ("cli/go/ts/v1.0.0", False, False),
            ("portal-ui/v0.20.0", False, False),
            ("pages/trieoh/v0.2.0", False, False),
            ("sdk/go/IdentityX/v0.3.0", False, False),
        ]:
            with self.subTest(name):
                self.assertEqual(self.tag(name)[0], int(blocks or asks))
                self.assertEqual(self.tag(name, PATCH_NOTE="skip")[0], int(blocks))
                code, out = self.tag(name, "--ci")
                self.assertEqual(code, int(blocks))
                self.assertEqual("::warning::" in out, asks)

    def test_release_with_its_note(self):
        self.notes(note())
        self.assertEqual(self.tag("identityx/v0.63.0")[0], 0)
        self.assertEqual(self.tag("identityx-ui/v0.63.0")[0], 1)

    def test_note_is_dated_the_release_day(self):
        self.notes(note(date=YESTERDAY))
        code, out = self.tag("identityx/v0.63.0")
        self.assertEqual(code, 1)
        self.assertIn("is released on", out)

    def test_ci_uses_the_day_of_the_push_in_brazil(self):
        self.notes(note(date="2026-12-22"))
        event = self.repo / "event.json"
        for pushed, code in [
            (int(datetime.datetime(2026, 12, 23, 1, tzinfo=datetime.timezone.utc).timestamp()), 0),
            ("2026-12-23T01:00:00Z", 0),
            ("2026-12-23T04:00:00Z", 1),
        ]:
            event.write_text(json.dumps({"repository": {"pushed_at": pushed}}))
            with self.subTest(pushed):
                self.assertEqual(self.tag("identityx/v0.63.0", "--ci", GITHUB_EVENT_PATH=str(event))[0], code)


if __name__ == "__main__":
    unittest.main()
