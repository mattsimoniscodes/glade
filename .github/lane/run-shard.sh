#!/usr/bin/env bash
# One lane job (plan.json entry LANE_IDX). Setup: private TMPDIR outside $HOME, node + LWC deps, chromium for browser jobs. Then exec.py runs the plan lanes.
set -uo pipefail
O=$PWD/lane-out; mkdir -p "$O"; N=$LANE_NAME
export CGO_ENABLED=1 LC_ALL=C.UTF-8
export TMPDIR=$(mktemp -d /tmp/lane.XXXXXX); chmod 700 "$TMPDIR"; export GOTMPDIR=$TMPDIR   # outside $HOME: the dev shell resolved $RUNNER_TEMP paths relative to GLADE_HOME
ulimit -n 4096 2>/dev/null || true
infra() { echo "INFRA $*" | tee "$O/$N.infra" >&2; exit 2; }
if [ "$LANE_NODE" = 1 ]; then
  export GLADE_HOME=$PWD XDG_DATA_HOME=$PWD/.xdg-data GLADE_LWC_PLAYWRIGHT_MODULE=$PWD/lwcruntime/node_modules/playwright RTEST_LWC_DEPS=1
  npm ci --prefix third_party/lwc --no-audit --no-fund >"$O/$N.npm.log" 2>&1 || infra npm-ci-lwc
  npm ci --prefix lwcruntime --no-audit --no-fund >>"$O/$N.npm.log" 2>&1 || infra npm-ci-lwcruntime
fi
if [ "$LANE_BROWSER" = 1 ]; then
  (cd lwcruntime && { npx --no-install playwright install --with-deps chromium || npx --no-install playwright install chromium; }) >>"$O/$N.npm.log" 2>&1 || infra playwright
  export GLADE_LWC_BROWSER=1
fi
{ go version; echo "nproc=$(nproc)"; node -v 2>&1; echo "sha=$GITHUB_SHA"; } > "$O/$N.env"
python3 .github/lane/exec.py lane-plan/plan.json "$LANE_IDX" "$O" "$N"
exit 0
