#!/usr/bin/env bash
# Spike 0006: time workspaces that start with PostgreSQL running and seeded.
# Needs bin/dev core (the router bridge on 127.0.0.1:18446) and both templates built.
set -euo pipefail
cd "$(dirname "$0")/../../.."
ate() { bin/dev ate "$@" -a bree-spike 2> >(grep -v '^Warning' >&2); }
req() { curl -s -m 120 -H "ate-target-actor: bree-spike/$1" "http://127.0.0.1:18446$2"; }
now() { date +%s%3N; }
secs() { local ms=$(( $(now) - $1 )); printf "%d.%02d" $((ms/1000)) $(((ms%1000)/10)); }
timed() { local a="$1" p="$2" t0; t0=$(now); local out; out=$(req "$a" "$p"); printf '%ss %s\n' "$(secs "$t0")" "$out"; }

[ "${1:-}" = B ] || {
echo "== A: from the golden snapshot (seeded at template build)"
for i in 1 2; do
  a="golden-$RANDOM"; t0=$(now)
  ate create actor "$a" --template pg-golden >/dev/null
  out=$(req "$a" /query); printf 'create+first query %ss %s\n' "$(secs "$t0")" "$out"
  ate delete actor "$a" >/dev/null  # each sandbox fills a 2-CPU dev worker
done

}
echo "== B: warm tag (seeded in a running sandbox, then tagged)"
w="warm-$RANDOM"
ate create actor "$w" --template pg-plain >/dev/null
echo "first wake: $(timed "$w" /healthz)"
echo "seed 200k rows: $(timed "$w" '/seed?rows=200000')"
t0=$(now); ate suspend actor "$w" --mode=sync >/dev/null; printf 'suspend (sync) %ss\n' "$(secs "$t0")"
tag="seeded-$RANDOM"; t0=$(now); ate create tag "$tag" --actor "$w" >/dev/null; printf 'create tag %ss\n' "$(secs "$t0")"
for i in 1 2 3; do
  f="fork-$RANDOM"; t0=$(now)
  ate create actor "$f" --template pg-plain --tag "$tag" >/dev/null
  out=$(req "$f" /query); printf 'fork %d: create+first query %ss %s\n' "$i" "$(secs "$t0")" "$out"
  [ "$i" = 1 ] && { echo "  reset db: $(timed "$f" /reset)"; echo "  after reset: $(timed "$f" /query)"; ate suspend actor "$f" --mode=async >/dev/null; sleep 3; echo "  wake again: $(timed "$f" /query)"; }
  ate delete actor "$f" >/dev/null
done
