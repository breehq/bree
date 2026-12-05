#!/usr/bin/env bash
# bin/dev smoke [--no-agent]: the task path, end to end, from the CLI against a
# running dev core. In the `smoke` organization it builds the `demo`
# environment of a connected repository (SMOKE_REPO, default
# breehq/demo), then asks Bree for a task in that repository and checks
# the workspace's seeded database.
#
# Needs a CLI profile signed in as an owner of `smoke` with the write scope and
# a linked GitHub account (BREE_CONFIG_DIR picks its config), the repository
# connected and added (bree git connect github; bree git repos add), and a
# model credential in .dev/secrets/claude-oauth-token.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../bin/lib/common.sh"

agent=true
for a in "$@"; do
  case "$a" in
    --no-agent) agent=false ;;
    *) die "usage: bin/dev smoke [--no-agent]" ;;
  esac
done

REPO="${SMOKE_REPO:-breehq/demo}"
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
b() { "$BREE" --org "$slug" --json "$@"; }

step "organization $slug"
b secrets set anthropic < "$SECRET" >/dev/null
b orgs show --wait >/dev/null || die "the organization's runtime didn't become ready: bree --org $slug orgs show"
b git repos list | jq -e --arg r "$REPO" '.repositories[] | select(.path == $r)' >/dev/null \
  || die "$REPO isn't one of $slug's repositories: bree --org $slug git repos add $REPO"

step "build $REPO's demo environment"
log="$(mktemp)"
trap 'rm -f "$log"' EXIT
if ! b git repos build "$REPO" --environment demo > "$log"; then
  jq -r 'select(.event == "build.failed") | .message' "$log" >&2
  die "the build failed"
fi
jq -r 'select(.event == "build.step") | "  \(.step) \(.status) \(.seconds // "")"' "$log" | grep -v running || true
jq -r 'select(.event == "build.reused") | "  warm reused from a ready build with the same image and runtime"' "$log"
tag="$(jq -r 'select(.event == "build.ready") | .warm_tag' "$log")"
[ -n "$tag" ] || die "the build ended without a warm tag"
say "  ready: $tag"

$agent || { step "done (without the agent check)"; exit 0; }

step "ask Bree for a task in $REPO"
msg="Start a new task in the repository $REPO, in its demo environment. In it, run exactly:"' curl -s http://127.0.0.1:8080/cgi-bin/widgets and report the page'"'"'s heading word for word. Don'"'"'t start a server: the workspace runs one.'
conv="$(b conversations new --title "smoke $(date -u +%FT%TZ)" --message "$msg" | jq -r 'select(.conversation) | .conversation.id' | head -1)"
[ -n "$conv" ] || die "no conversation was created"

deadline=$(( $(date +%s) + 600 ))
task=""
while [ "$(date +%s)" -lt "$deadline" ]; do
  t="$(b conversations show "$conv" | jq -c '.conversation.tasks[0] // empty')"
  if [ -n "$t" ]; then
    task="$(jq -r .id <<<"$t")"
    s="$(b tasks show "$task" | jq -c .task)"
    if [ "$(jq -r .status <<<"$s")" = idle ] && [ "$(jq -r .runs <<<"$s")" -ge 1 ]; then
      out="$(jq -r .latest_output <<<"$s")"
      grep -q "50000 widgets" <<<"$out" || die "the task's page didn't show 50000 widgets. It said: $out"
      step "the task's workspace served a page from its database: 50000 widgets (task $task)"
      break 2
    fi
  fi
  sleep 3
done
[ -n "${out:-}" ] || die "no finished task after 10 minutes (conversation $conv${task:+, task $task})"

step "steer the task directly, then start one without a conversation"
b tasks say "$task" "Now run exactly: psql -h 127.0.0.1 -U postgres -d demo -tAc \"select count(*) * 2 from widgets\" and report the number it prints." >/dev/null \
  || die "steering task $task failed"
s="$(b tasks show "$task" | jq -c .task)"
grep -q 100000 <<<"$(jq -r .latest_output <<<"$s")" || die "the steered task didn't report 100000. It said: $(jq -r .latest_output <<<"$s")"

direct="$(b tasks start "$REPO" --environment demo --new --title "smoke direct" "$(sed 's/^Start a new task in the repository [^.]*\. In it, run/Run/' <<<"$msg")" | jq -r 'select(.event == "started") | .task.id')"
[ -n "$direct" ] || die "no task was started directly"
s="$(b tasks show "$direct" | jq -c .task)"
grep -q "50000 widgets" <<<"$(jq -r .latest_output <<<"$s")" || die "the direct task's page didn't show 50000 widgets. It said: $(jq -r .latest_output <<<"$s")"
step "done: a task steered directly and one started directly (tasks $task, $direct)"
