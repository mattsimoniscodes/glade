#!/usr/bin/env bash
# Burst batch runner (GitHub-hosted). jobs.tsv lines: id <TAB> RTEST_ENV <TAB> go test args (bash %q words). All entries run concurrently.
# Writes burst-out/<id>.out (go test output), <id>.rc, <id>.wall; burst-out/setup.txt (setup seconds).
set -uo pipefail
O=$PWD/burst-out; mkdir -p "$O"; t0=$(date +%s)
export CGO_ENABLED=1 LC_ALL=C.UTF-8 GOTOOLCHAIN=local
export TMPDIR=$(mktemp -d /tmp/burst.XXXXXX); chmod 700 "$TMPDIR"; export GOTMPDIR=$TMPDIR
ulimit -n 4096 2>/dev/null || true
br=${BURST_BRANCH:-${GITHUB_REF_NAME:-}}; node=0; browser=0
case $br in *-b*) node=1; browser=1;; *-n*) node=1;; esac
infra() { echo "[burst] setup failed: $*" >&2; while IFS=$'\t' read -r id _; do [ -n "$id" ] || continue; { echo "[burst] runner setup failed: $*"; tail -20 "$O/npm.log" 2>/dev/null; } > "$O/$id.out"; echo 2 > "$O/$id.rc"; done < .github/burst/jobs.tsv; exit 0; }
if [ $node = 1 ]; then
  export GLADE_HOME=$PWD XDG_DATA_HOME=$PWD/.xdg-data GLADE_LWC_PLAYWRIGHT_MODULE=$PWD/lwcruntime/node_modules/playwright
  npm ci --prefix third_party/lwc --no-audit --no-fund >"$O/npm.log" 2>&1 || infra npm-ci-lwc
  npm ci --prefix lwcruntime --no-audit --no-fund >>"$O/npm.log" 2>&1 || infra npm-ci-lwcruntime
fi
if [ $browser = 1 ]; then
  (cd lwcruntime && { npx --no-install playwright install --with-deps chromium || npx --no-install playwright install chromium; }) >>"$O/npm.log" 2>&1 || infra playwright
  export GLADE_LWC_BROWSER=1
fi
n=$(grep -c . .github/burst/jobs.tsv); gml=$(( 12 / (n > 0 ? n : 1) )); [ $gml -lt 2 ] && gml=2; [ $gml -gt 8 ] && gml=8
echo "setup=$(( $(date +%s) - t0 )) jobs=$n nproc=$(nproc) go=$(go version | cut -d' ' -f3)" > "$O/setup.txt"
pids=()
while IFS=$'\t' read -r id renv args; do
  [ -n "$id" ] || continue
  [ "$renv" = - ] && renv=""
  ( s=$(date +%s); eval "set -- $args"
    env GOMEMLIMIT=${gml}GiB $renv go test "$@" > "$O/$id.out" 2>&1; rc=$?
    echo $rc > "$O/$id.rc"; echo $(( $(date +%s) - s )) > "$O/$id.wall" ) & pids+=($!)
done < .github/burst/jobs.tsv
for p in "${pids[@]}"; do wait $p; done
exit 0
