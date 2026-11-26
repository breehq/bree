#!/usr/bin/env bash
# bin/dev smoke [--fresh] [--no-agent]: the environment-build path, end to end,
# from the CLI against a running dev core. It builds dev/demo-app's `demo`
# environment in an organization (`smoke`, or a new one with --fresh), then
# asks Bree for a task in it and checks the workspace's seeded database.
#
# Needs a CLI profile signed in as an instance admin with the setup and write
# scopes (BREE_CONFIG_DIR picks its config), and a model credential in
# .dev/secrets/claude-oauth-token.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../bin/lib/common.sh"

fresh=false agent=true
for a in "$@"; do
  case "$a" in
    --fresh) fresh=true ;;
    --no-agent) agent=false ;;
    *) die "usage: bin/dev smoke [--fresh] [--no-agent]" ;;
  esac
done

CLI_DIR="$(repo_dir cli)"
BREE="$ROOT/.dev/bin/bree"
SECRET="$ROOT/.dev/secrets/claude-oauth-token"
[ -f "$SECRET" ] || die "no model credential: bin/dev secret claude-oauth-token"

start=$(date +%s)
elapsed() { echo "$(( $(date +%s) - start ))s"; }
step() { say "$* ($(elapsed))"; }

step "build the CLI"
mkdir -p "$(dirname "$BREE")"
(cd "$CLI_DIR" && CGO_ENABLED=0 go build -o "$BREE" ./cmd/bree)
"$BREE" auth status --json >/dev/null || die "the CLI isn't signed in; sign in as an instance admin: bree auth login --setup --write"

slug=smoke
$fresh && slug="smoke-$(date +%m%d%H%M%S)"
b() { "$BREE" --org "$slug" --json "$@"; }

step "organization $slug"
"$BREE" --json orgs create --name "Smoke $slug" --slug "$slug" | jq -r '"  " + .result'
b models set anthropic < "$SECRET" >/dev/null
b orgs show --wait >/dev/null || die "the organization's runtime didn't become ready: bree --org $slug orgs show"

step "environment demo"
b environments create demo >/dev/null
(cd "$ROOT/dev/demo-app" && b environments validate >/dev/null) || die "the demo definition has problems"
log="$(mktemp)"
trap 'rm -f "$log"' EXIT
if ! (cd "$ROOT/dev/demo-app" && b environments build demo) > "$log"; then
  jq -r 'select(.event == "build.failed") | .message' "$log" >&2
  die "the build failed"
fi
jq -r 'select(.event == "build.step") | "  \(.step) \(.status) \(.seconds // "")"' "$log" | grep -v running || true
jq -r 'select(.event == "build.reused") | "  warm reused from a ready build with the same image and runtime"' "$log"
tag="$(jq -r 'select(.event == "build.ready") | .warm_tag' "$log")"
[ -n "$tag" ] || die "the build ended without a warm tag"
say "  ready: $tag"

$agent || { step "done (without the agent check)"; exit 0; }

step "ask Bree for a task in demo"
msg='Start a task in the demo environment. In it, run exactly: psql -h 127.0.0.1 -U postgres -d demo -tAc "select count(*) from widgets" and report the number it prints.'
conv="$(b conversations new --title "smoke $(date -u +%FT%TZ)" --message "$msg" | jq -r 'select(.conversation) | .conversation.id' | head -1)"
[ -n "$conv" ] || die "no conversation was created"

deadline=$(( $(date +%s) + 600 ))
task=""
while [ "$(date +%s)" -lt "$deadline" ]; do
  t="$(b conversations show "$conv" | jq -c '.conversation.tasks[0] // empty')"
  if [ -n "$t" ]; then
    task="$(jq -r .id <<<"$t")"
    s="$(b tasks show "$task" | jq -c .task)"
    if [ "$(jq -r .status <<<"$s")" = idle ] && [ "$(jq -r .turns <<<"$s")" -ge 1 ]; then
      out="$(jq -r .latest_output <<<"$s")"
      grep -q 50000 <<<"$out" || die "the task didn't find 50000 widgets. It said: $out"
      step "done: the task's workspace had 50000 widgets (task $task)"
      exit 0
    fi
  fi
  sleep 3
done
die "no finished task after 10 minutes (conversation $conv${task:+, task $task})"
