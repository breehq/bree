#!/usr/bin/env bash
# bin/dev smoke [--no-agent]: the task path, end to end, from the CLI against a
# running dev core. In the `smoke` organization it builds the `demo`
# environment of a connected repository (SMOKE_REPO, default
# breehq/demo), then asks Bree for a task in that repository and checks
# the workspace's seeded database.
#
# It runs only against two or more clustered core nodes (bin/dev core-node),
# and spreads its API calls across them through dev/core-proxy. With --check it
# stops once that's established.
#
# Needs a CLI profile signed in as an owner of `smoke` with the write scope and
# a linked GitHub account (BREE_CONFIG_DIR picks its config), the repository
# connected and added (bree git connect github; bree git repos add), and a
# model credential in .dev/secrets/claude-oauth-token.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../bin/lib/common.sh"

agent=true check=false
for a in "$@"; do
  case "$a" in
    --no-agent) agent=false ;;
    --check) check=true ;;
    *) die "usage: bin/dev smoke [--no-agent | --check]" ;;
  esac
done

since="$(date -u +%FT%T)"
proxy_pid="" log=""
cleanup() {
  [ -n "$proxy_pid" ] && kill "$proxy_pid" 2>/dev/null
  [ -n "$log" ] && rm -f "$log"
  $check && return
  say "coordinators claimed during the run, and the node that owned each:"
  jq -rR --arg since "$since" 'fromjson? | select(.msg == "coordinator claimed" and .time >= $since)
    | "  \(.claim) epoch \(.epoch) on \(.node)"' "$ROOT/.dev/run/core.jsonl" 2>/dev/null || true
}
trap cleanup EXIT

# The core nodes are the Service's endpoints, one per bin/dev core-node.
slices="$("$ROOT/bin/dev" kubectl -n bree-dev get endpointslices -l kubernetes.io/service-name=core -o json \
  | jq -r '.items[] | "\(.metadata.name) \(.endpoints[0].addresses[0]) \(.ports[0].port)"')"
nodes=() backends=()
while read -r name addr port; do
  [ -n "$name" ] || continue
  [[ "$name" =~ ^core-node-([1-9])$ ]] || die "core.bree-dev.svc has endpoint $name, which isn't a node run by bin/dev core-node"
  n="${BASH_REMATCH[1]}"
  code="$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "http://$addr:$port/readyz" || true)"
  [ "$code" = 200 ] || die "core$n at $addr:$port isn't ready (/readyz: $code)"
  nodes+=("core$n@127.0.0.1") backends+=("http://127.0.0.1:$port")
done <<<"$slices"
[ "${#nodes[@]}" -ge 2 ] || die "the smoke test needs at least two core nodes; ${#nodes[@]} ready. Run bin/dev core-node 1 and bin/dev core-node 2"
say "core nodes ready: ${nodes[*]}"

# Each node's view of the cluster, asked by a hidden node so it isn't counted.
probe=(elixir --name "smoke-probe-$$@127.0.0.1" --erl "-hidden" -e '
  for n <- System.argv() do
    case :rpc.call(String.to_atom(n), Node, :list, [], 5_000) do
      peers when is_list(peers) -> IO.puts("#{n} #{Enum.join(peers, ",")}")
      _ -> IO.puts("#{n} unreachable")
    end
  end' "${nodes[@]}")
command -v elixir >/dev/null || probe=(nix develop "$(repo_dir core)" -c "${probe[@]}")
view="$(ELIXIR_ERL_OPTIONS="-kernel inet_dist_use_interface {127,0,0,1}" "${probe[@]}")" || die "couldn't ask the nodes who they see"
for n in "${nodes[@]}"; do
  peers="$(awk -v n="$n" '$1 == n {print $2}' <<<"$view")"
  for m in "${nodes[@]}"; do
    [ "$m" = "$n" ] || [[ ",$peers," == *",$m,"* ]] || die "$n doesn't see $m (it sees: ${peers:-nothing})"
  done
done
say "the nodes see each other"

PROXY_ADDR="127.0.0.1:${SMOKE_PROXY_PORT:-4090}"
mkdir -p "$ROOT/.dev/bin"
(cd "$ROOT/dev/core-proxy" && CGO_ENABLED=0 go build -o "$ROOT/.dev/bin/core-proxy" .)
"$ROOT/.dev/bin/core-proxy" -listen "$PROXY_ADDR" -backends "$(IFS=,; echo "${backends[*]}")" 2>/dev/null &
proxy_pid=$!
for _ in $(seq 1 20); do curl -fs -o /dev/null "http://$PROXY_ADDR/readyz" && break; sleep 0.25; done
seen="$(for _ in "${backends[@]}"; do curl -fs -D - -o /dev/null "http://$PROXY_ADDR/readyz" | tr -d '\r' | awk -F': ' 'tolower($1) == "x-bree-core" {print $2}'; done | sort -u | wc -l)"
[ "$seen" -eq "${#backends[@]}" ] || die "core-proxy reached $seen of ${#backends[@]} nodes"
export BREE_SERVER="http://$PROXY_ADDR"
say "API calls go round robin across ${#nodes[@]} nodes (core-proxy on $PROXY_ADDR)"
$check && exit 0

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
# Fixture values for $REPO's secrets environment (ADR 0025): they unlock nothing.
printf '%s' 'bree demo fixture: seed key' |
  b secrets set seed-key --mount --repository "$REPO" >/dev/null
printf '%s' 'bree demo fixture: egress header' |
  b secrets set demo-egress --egress-host httpbin.org --for builds --header X-Bree-Test --repository "$REPO" >/dev/null
b orgs show --wait >/dev/null || die "the organization's runtime didn't become ready: bree --org $slug orgs show"
b git repos list | jq -e --arg r "$REPO" '.repositories[] | select(.path == $r)' >/dev/null \
  || die "$REPO isn't one of $slug's repositories: bree --org $slug git repos add $REPO"

step "build $REPO's demo environment"
log="$(mktemp)"
if ! b git repos build "$REPO" --environment demo > "$log"; then
  jq -r 'select(.event == "build.failed") | .message' "$log" >&2
  die "the build failed"
fi
jq -r 'select(.event == "build.step") | "  \(.step) \(.status) \(.seconds // "")"' "$log" | grep -v running || true

jq -r 'select(.event == "build.reused") | "  warm reused from a ready build with the same image and runtime"' "$log"
tag="$(jq -r 'select(.event == "build.ready") | .warm_tag' "$log")"
[ -n "$tag" ] || die "the build ended without a warm tag"
say "  ready: $tag"

if [ "$REPO" = breehq/demo ]; then
  step "build $REPO's secrets environment: a mounted secret, and one added at egress"
  if ! b git repos build "$REPO" --environment secrets > "$log"; then
    jq -r 'select(.event == "build.failed") | .message' "$log" >&2
    die "the secrets build failed"
  fi
fi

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
