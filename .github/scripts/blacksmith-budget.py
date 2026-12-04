#!/usr/bin/env python3
"""Picks the runner for a release: Blacksmith while this month's free minutes
last, GitHub's own runners after.

Blacksmith has no spending cap. Its free tier is 3,000 minutes a month on the
2 vCPU runner ($12); a 4 vCPU minute counts as two, and every job is rounded
up to a whole minute. This adds up every Blacksmith job this repo ran since
the 1st (UTC) the same way, from GitHub's own job records (November 2026 came
to 937 4 vCPU minutes here, the same as the invoice), and switches to
GitHub-hosted runners, free for a public repo, once the total reaches STOP_AT.
STOP_AT sits under the free minutes so the runs already in flight still fit.

If the count can't be made (GitHub's API is down, the token can't read
Actions), it picks GitHub's runners: a slower release beats a bill.

Writes `runner` and `minutes` to $GITHUB_OUTPUT. Needs GH_TOKEN (actions:
read), GITHUB_REPOSITORY, BLACKSMITH_RUNNER, FALLBACK_RUNNER and STOP_AT.
"""

import json
import math
import os
import re
import sys
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone

API = "https://api.github.com"
env = os.environ


def api(path):
    req = urllib.request.Request(
        f"{API}{path}",
        headers={
            "Authorization": f"Bearer {env['GH_TOKEN']}",
            "Accept": "application/vnd.github+json",
            "User-Agent": "thetree-blacksmith-budget",
        },
    )
    with urllib.request.urlopen(req, timeout=20) as response:
        return json.load(response)


def pages(path, key):
    page = 1
    while True:
        items = api(f"{path}{'&' if '?' in path else '?'}per_page=100&page={page}")[key]
        yield from items
        if len(items) < 100:
            return
        page += 1


def parse(stamp):
    return datetime.fromisoformat(stamp.replace("Z", "+00:00"))


def run_minutes(run_id, now):
    """2 vCPU minutes of every Blacksmith job in a run, all attempts."""
    total = 0
    for job in pages(f"/repos/{env['GITHUB_REPOSITORY']}/actions/runs/{run_id}/jobs?filter=all", "jobs"):
        vcpu = next((int(m.group(1)) for label in job["labels"] if (m := re.match(r"blacksmith-(\d+)vcpu", label))), None)
        if vcpu is None or not job.get("started_at"):
            continue
        # a job still running counts what it has used so far
        end = parse(job["completed_at"]) if job.get("completed_at") else now
        seconds = max(0, (end - parse(job["started_at"])).total_seconds())
        total += math.ceil(seconds / 60) * vcpu // 2
    return total


def used_minutes(now):
    month = now.strftime("%Y-%m-01")
    runs = [run["id"] for run in pages(f"/repos/{env['GITHUB_REPOSITORY']}/actions/runs?created=>={month}", "workflow_runs")]
    with ThreadPoolExecutor(max_workers=16) as pool:
        return sum(pool.map(lambda run_id: run_minutes(run_id, now), runs))


def main():
    now = datetime.now(timezone.utc)
    stop_at = int(env["STOP_AT"])
    try:
        minutes = used_minutes(now)
    except Exception as error:  # noqa: BLE001 - any failure falls back to GitHub's runners
        print(f"::warning::could not count this month's Blacksmith minutes ({error}); using GitHub's runners")
        minutes, runner = -1, env["FALLBACK_RUNNER"]
    else:
        runner = env["BLACKSMITH_RUNNER"] if minutes < stop_at else env["FALLBACK_RUNNER"]
        print(f"[budget] {minutes} of {stop_at} Blacksmith minutes (2 vCPU) used since {now:%Y-%m-01}; running on {runner}")
        if minutes >= stop_at:
            print(f"::warning::Blacksmith's free minutes are used up for {now:%B}; this release runs on GitHub's runners")
    with open(env["GITHUB_OUTPUT"], "a") as out:
        out.write(f"runner={runner}\nminutes={minutes}\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
