#!/usr/bin/env bash
# install.sh [FILTER]: `bun install --frozen-lockfile` for the whole
# workspace or one filter and its dependencies, recording how many packages
# Bun installed. Run by the action's install step, or in the background
# (install: background) through .github/scripts/bg as task bun-install.
set -euo pipefail
FILTER=${1:-}
LOG="$RUNNER_TEMP/bun-install.log"
cd "$GITHUB_WORKSPACE"
bun install --frozen-lockfile ${FILTER:+--filter "$FILTER"} 2>&1 | tee "$LOG"
# last summary line: "N packages installed [Xs]"
INSTALLED=$(grep -oE '^[0-9]+ packages? installed' "$LOG" | tail -1 | grep -oE '^[0-9]+' || true)
if [ -n "$INSTALLED" ]; then
  "$GITHUB_WORKSPACE/.github/scripts/metric" setup/bun bun_installed "$INSTALLED"
fi
