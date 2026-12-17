# Sourced by bin/* scripts.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
MANIFEST="$ROOT/config/repos.yml"
LOCAL_MANIFEST="$ROOT/config/repos.local.yml"

say()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m[warn]\033[0m %s\n' "$*" >&2; }
die()  { printf '\033[1;31m[fail]\033[0m %s\n' "$*" >&2; exit 1; }

# Prints one line per repo: name<TAB>repo<TAB>path<TAB>ref<TAB>optional
# Empty ref is "-" so `read` doesn't collapse the field.
manifest_rows() {
  [ -f "$MANIFEST" ] || die "manifest not found: $MANIFEST"
  read_manifest "$MANIFEST"
  if [ -f "$LOCAL_MANIFEST" ]; then read_manifest "$LOCAL_MANIFEST"; fi
}

read_manifest() {
  if command -v yq >/dev/null 2>&1; then
    yq -r '.repos[] | [.name, .repo, .path, (.ref // "-"), (.optional // false)] | @tsv' "$1"
    return
  fi
  awk '
    function flush() {
      if (have) printf "%s\t%s\t%s\t%s\t%s\n", name, repo, path, (ref == "" ? "-" : ref), (optional == "" ? "false" : optional)
      have = 0; name = repo = path = ref = optional = ""
    }
    /^[[:space:]]*(#|$)/ { next }
    {
      line = $0
      sub(/^[[:space:]]+/, "", line)
      if (line ~ /^- /) { flush(); have = 1; sub(/^- /, "", line) }
      if (match(line, /^[a-zA-Z_]+:/)) {
        key = substr(line, 1, RLENGTH - 1)
        val = substr(line, RLENGTH + 1)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", val)
        gsub(/^"|"$/, "", val)
        if (key == "name") name = val
        else if (key == "repo") repo = val
        else if (key == "path") path = val
        else if (key == "ref") ref = val
        else if (key == "optional") optional = val
      }
    }
    END { flush() }
  ' "$1"
}

is_dirty() {
  ! (git -C "$1" diff --quiet && git -C "$1" diff --cached --quiet) 2>/dev/null
}

default_branch() {
  local ref
  ref="$(git -C "$1" symbolic-ref --quiet --short refs/remotes/origin/HEAD 2>/dev/null)" || ref=origin/main
  echo "${ref#origin/}"
}

# The checkout directory of a manifest repo, by name.
repo_dir() {
  local name repo path ref optional
  while IFS=$'\t' read -r name repo path ref optional; do
    [ "$name" = "$1" ] && { echo "$ROOT/$path"; return; }
  done < <(manifest_rows)
  die "no repo named $1 in config/repos.yml or config/repos.local.yml"
}
