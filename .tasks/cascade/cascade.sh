#!/usr/bin/env bash
# cascade.sh: task deps:cascade. Moves the cli's upstream pins (library, the
# controller module pin in internal/controller/pin.go, and the opm catalog (each
# major on its own, never across one) and core in the templates and test trees) to the newest published versions the release
# cascade allows, in the working tree only: no commit, no branch, no push.
#
# Design: workspace RELEASING.md, "The cascade" and "What each repo's task
# moves"; Phase 2 cascade contract §5.2 and §6.4; openspec change
# add-deps-cascade-task, design.md D3 to D9. The shared resolver
# ($CASCADE_RESOLVER) answers every version question.
#
# It runs no code from a moved dependency: the only Go programs it builds are
# opm and hack/controller-pin, from an export of the merge base $M, never from
# the work tree. In merge
# mode the work tree is deps/cascade with main merged in, so it may already
# pin a library an earlier run moved; the merge base is main. The docs-bundle
# check, which runs hack/docskit-dump and so links the moved library, lives in
# the pull request's CI instead (.github/scripts/docs-pins-check.sh, pr.yml
# Lint).
#
# Exit: 0 when the working tree changed, 3 when there was nothing to do, any
# other code on error. Run it as `task -x deps:cascade`. Progress goes to
# stderr; warnings also go to $(git rev-parse --git-dir)/cascade/warnings.
set -euo pipefail

die() { printf 'cascade: %s\n' "$1" >&2; exit "${2:-1}"; }
say() { printf 'cascade: %s\n' "$*" >&2; }

[ -n "${CASCADE_RESOLVER:-}" ] || die "CASCADE_RESOLVER is not set; run task -x deps:cascade"
case "$CASCADE_RESOLVER" in /*) ;; *) die "CASCADE_RESOLVER must be absolute" ;; esac
RES=$CASCADE_RESOLVER

cd "$(git rev-parse --show-toplevel)"

LIB=github.com/open-platform-model/library
MOD_PATH=opmodel.dev/modules/opm_controller # MOD adds the pinned major, in Phase A
PIN=internal/controller/pin.go
# The two majors of the opm catalog. Each moves within itself, also in a file
# that pins both.
CAT4=opmodel.dev/catalogs/opm@v4
CAT5=opmodel.dev/catalogs/opm@v5
CORE=opmodel.dev/core@v1
POD=testing.opmodel.dev/modules/cli/podinfo@v0
REP=templates/minimal # the representative file for catalog 5 (design.md D2)
REP4=hack/platform    # the representative file for catalog 4
KIND=hack/kind-platform.yaml
CUE_PIN_SOURCE=.github/workflows/pr.yml # design.md D8

# The cue.mod files the consistent set covers, in writing order (design.md D3).
# An explicit list, never a glob: .claude/worktrees/ and bin/ hold other modules.
CUE_DIRS=(
  templates/minimal templates/standard templates/advanced
  hack/platform
  tests/fixtures/modules/podinfo
  examples
  tests/e2e/testdata/controller-owned
  internal/instinit/testdata/initvalues
  internal/workflow/render/testdata/skip-unprovided
  tests/e2e/testdata/duplicate-identities
  tests/integration/module-apply/testdata
  tests/fixtures/valid/simple-module
  tests/fixtures/valid/module-with-debug-values
)
# The podinfo fixture's consumers (design.md D7).
CONSUMERS=(examples tests/e2e/testdata/controller-owned)
PODDIR=tests/fixtures/modules/podinfo
# Version-advance modules and their coordinates (design.md D6).
ADV_DIRS=(templates/minimal templates/standard templates/advanced "$PODDIR")
declare -A ADV_COORD=(
  [templates/minimal]=opmodel.dev/templates/minimal@v2
  [templates/standard]=opmodel.dev/templates/standard@v2
  [templates/advanced]=opmodel.dev/templates/advanced@v2
  [$PODDIR]=$POD
)

# ---------------------------------------------------------------------------
# Setup (contract §5.2 rules 1 to 4).

snapshot() {
  { git status --porcelain --untracked-files=all
    git diff HEAD --binary
    git ls-files -z --others --exclude-standard | xargs -0 -r sha256sum
  } | sha256sum
}
START=""
if [ "${CASCADE_ALLOW_DIRTY:-}" = 1 ]; then
  START=$(snapshot)
elif [ -n "$(git status --porcelain --untracked-files=all)" ]; then
  die "the working tree is not clean; commit or stash first, or set CASCADE_ALLOW_DIRTY=1"
fi

STATE="$(git rev-parse --absolute-git-dir)/cascade"
mkdir -p "$STATE"
: >"$STATE/warnings"
export CASCADE_WARNINGS="$STATE/warnings"

# warn KEY MESSAGE: a warning for the PR body (contract §2.2 format).
warn() {
  printf 'cascade: warning: %s\n' "$2" >&2
  printf '%s\t%s\n' "$1" "$2" >>"$CASCADE_WARNINGS"
}

# The merge base: version advances count from it, and the Go programs the
# task runs are built from its export (see the header).
BASE_REF=${CASCADE_BASE:-origin/main}
M=$(git merge-base "$BASE_REF" HEAD) || die "no merge base between \`$BASE_REF\` and HEAD"

REGISTRY='testing.opmodel.dev=ghcr.io/open-platform-model,opmodel.dev=ghcr.io/open-platform-model,registry.cue.works'
export CUE_REGISTRY="$REGISTRY" OPM_REGISTRY="$REGISTRY" GOWORK=off

# ---------------------------------------------------------------------------
# Helpers.

# r ARGS...: run the resolver. Sets OUT to its stdout and RC to 0 (move, yes)
# or 3 (stay, no); any other exit ends the task with that code, so a failure
# never turns into a fallback version.
r() {
  RC=0
  OUT=$("$RES" "$@") || RC=$?
  case "$RC" in
    0 | 3) ;;
    *) die "resolver \`$1\` failed (exit $RC): $*" "$RC" ;;
  esac
}

# newest KEY ARGS...: r newest ARGS..., adding --expect when CASCADE_EXPECT
# names KEY (contract §5.4). Sets NEW to the target, or empty to stay.
newest() {
  local key="$1" kv e="" words=()
  shift
  read -r -a words <<<"${CASCADE_EXPECT:-}"
  for kv in "${words[@]}"; do
    if [ "${kv%%=*}" = "$key" ]; then e=${kv#*=}; fi
  done
  if [ -n "$e" ]; then r newest "$@" --expect "$e"; else r newest "$@"; fi
  NEW=""
  if [ "$RC" = 0 ]; then NEW=$OUT; fi
}

# vcmp A B: sets CMP to -1, 0 or 1 by SemVer precedence. Equal strings need
# no resolver call; anything else asks the resolver, which owns the ordering.
vcmp() {
  if [ "$1" = "$2" ]; then
    CMP=0
  else
    r semver-cmp "$1" "$2"
    CMP=$OUT
  fi
  case "$CMP" in -1 | 0 | 1) ;; *) die "semver-cmp \`$1\` \`$2\` answered '$CMP'" ;; esac
}

# pin_of CAT C: sets X to the core version catalog C of major CAT pins (cached).
declare -A PINOF=()
pin_of() {
  if [ -z "${PINOF[$1|$2]:-}" ]; then
    r pin-of "$1" "$2" "$CORE"
    [ "$RC" = 0 ] || die "catalog \`$2\` pins no \`$CORE\`"
    PINOF[$1|$2]=$OUT
  fi
  X=${PINOF[$1|$2]}
}

# frozen FILE KEY: true when .cascade-frozen freezes KEY for FILE (cached).
declare -A FROZEN=()
frozen() {
  local k="$1|$2"
  if [ -z "${FROZEN[$k]:-}" ]; then
    r is-frozen "$1" "$2" --repo-root .
    FROZEN[$k]=$RC
  fi
  [ "${FROZEN[$k]}" = 0 ]
}

# published COORD VERSION: true when the resolver says that exact cue
# module version is published (cached).
declare -A PUBLISHED=()
published() {
  local k="$1|$2"
  if [ -z "${PUBLISHED[$k]:-}" ]; then
    r published cue "$1" "$2"
    PUBLISHED[$k]=$RC
  fi
  [ "${PUBLISHED[$k]}" = 0 ]
}

# cue_dep_v FILE KEY: the v: of KEY in FILE's deps, or nothing.
cue_dep_v() {
  awk -v k="\"$2\": {" '
    index($0, k) { f = 1; next }
    f && /^[[:space:]]*v:/ { match($0, /"[^"]*"/); print substr($0, RSTART + 1, RLENGTH - 2); exit }
    f && /^[[:space:]]*}/ { exit }' "$1"
}

# cue_deps FILE: every dep in FILE as "key version" lines.
cue_deps() {
  awk '
    /^[[:space:]]*"[^"]+": \{/ { match($0, /"[^"]+"/); k = substr($0, RSTART + 1, RLENGTH - 2); next }
    k != "" && /^[[:space:]]*v:/ { match($0, /"[^"]*"/); print k, substr($0, RSTART + 1, RLENGTH - 2); k = "" }' "$1"
}

# rewrite FILE AFTER_PATTERN VERSION: rewrite the first quoted value on the
# first `v:` or `version:` line after the line containing AFTER_PATTERN, as
# text, and check the result.
rewrite() {
  local f="$1" tmp
  tmp=$(mktemp "$STATE/edit.XXXXXX")
  awk -v k="$2" -v nv="$3" '
    !done && index($0, k) { f = 1; print; next }
    f && /^[[:space:]]*(v|version):/ { sub(/"[^"]*"/, "\"" nv "\""); f = 0; done = 1 }
    { print }' "$f" >"$tmp"
  cat "$tmp" >"$f"
  rm -f "$tmp"
}
set_cue_dep_v() { # FILE KEY VERSION
  rewrite "$1" "\"$2\": {" "$3"
  [ "$(cue_dep_v "$1" "$2")" = "$3" ] || die "could not rewrite \`$2\` in \`$1\`"
}
kind_version() {
  awk -v k="$CAT4:" '
    index($0, k) { f = 1; next }
    f && /^[[:space:]]*version:/ { match($0, /"[^"]*"/); print substr($0, RSTART + 1, RLENGTH - 2); exit }' "$KIND"
}

# lang_line FILE: the language.version line of a module.cue.
lang_line() { awk '/^language:/ { f = 1 } f && /version:/ { print; exit }' "$1"; }

# id_version: the bare ^Version: value of the identity file on stdin.
id_version() { sed -n 's/^Version: "\(.*\)"$/\1/p'; }

# f_changed M FDIR IFILE: exit 0 when FDIR differs from M in any path other than
# IFILE, or when IFILE differs from M outside its ^Version: line; exit 1 otherwise.
# Copied as is from Phase 2 cascade contract §5.2 rule 11.
f_changed() {
  local m="$1" d="$2" i="$3" p
  while IFS= read -r p; do
    [ "$p" = "$i" ] || return 0
  done < <({ git diff --name-only "$m" -- "$d"
             git ls-files --others --exclude-standard -- "$d"; } | sort -u)
  git cat-file -e "$m:$i" 2>/dev/null || return 0
  if diff -q <(git show "$m:$i" | grep -v '^Version:') \
             <(grep -v '^Version:' "$i") >/dev/null; then
    return 1
  fi
  return 0
}

# build_base PKG NAME: build the cli package PKG from an export of the merge
# base into $STATE/bin/NAME, never from the work tree, which in merge mode may
# carry an earlier run's library move that no one has reviewed.
build_base() {
  rm -rf "$STATE/$2-src"
  mkdir -p "$STATE/bin" "$STATE/$2-src"
  git archive "$M" | tar -x -C "$STATE/$2-src"
  go build -C "$STATE/$2-src" -buildvcs=false -o "$STATE/bin/$2" "$1"
  rm -rf "$STATE/$2-src"
}

# go_requires: every require line of go.mod as "path version".
go_requires() {
  awk '/^require \($/ { f = 1; next } f && /^\)/ { f = 0 } f && NF >= 2 { print $1, $2 }
       /^require [^(]/ { print $2, $3 }' go.mod
}

report() { # report DISPLAY FROM TO
  if [ -n "$3" ] && [ "$3" != "$2" ]; then say "$1 $2 -> $3"; else say "$1 $2 (current)"; fi
}

# ---------------------------------------------------------------------------
# Phase A: resolve. Every call that decides a target runs here, before any
# edit, so an error leaves the tree unchanged (contract §5.2 rule 5). The
# controller module lane builds hack/controller-pin from the merge base here, not
# in Phase B, because its select walk decides the target; still before any edit.

r check-files --repo-root .
[ "$RC" = 0 ] || die "check-files answered $RC"

LIB_CUR=$(awk -v m="$LIB" '$1 == m { print $2; exit }' go.mod)
[ -n "$LIB_CUR" ] || die "go.mod does not require \`$LIB\`"
newest "$LIB" go "$LIB" --current "$LIB_CUR" --repo-root .
LIB_T=$NEW
report library "$LIB_CUR" "$LIB_T"

# The controller module: the newest published release in the pinned major whose
# controller MAJOR.MINOR is not above the cli's, the rule install applies to a
# target (enhancement 0021). The resolver answers the newest release; controller-pin
# walks down from it, reading each candidate's controller package (no render).
# controller-pin is built from the merge base, and also writes the pin in Phase C.
MOD_CUR=$(sed -n 's/^const PinnedModuleVersion = "\(.*\)"$/\1/p' "$PIN")
[ -n "$MOD_CUR" ] || die "\`$PIN\` has no PinnedModuleVersion"
# The module path names the major of the pinned version: @v0 for 0.y.z, @v1 for 1.y.z.
MOD=$MOD_PATH@v${MOD_CUR%%.*}
MOD_CUR=v$MOD_CUR
newest "$MOD" cue "$MOD" --current "$MOD_CUR" --repo-root .
MOD_T=""
if [ -n "$NEW" ]; then
  CLI_V=$(jq -er '."."' .release-please-manifest.json) || die "cannot read the cli version from .release-please-manifest.json"
  build_base ./hack/controller-pin controller-pin
  SEL_RC=0
  SEL=$("$STATE/bin/controller-pin" select "$NEW" "$CLI_V") || SEL_RC=$?
  case "$SEL_RC" in
    0) if [ "v$SEL" != "$MOD_CUR" ]; then MOD_T=v$SEL; fi ;;
    3) warn "$MOD" "no \`$MOD\` release up to \`$NEW\` deploys a controller the cli \`$CLI_V\` can drive; the pin stays" ;;
    *) die "\`hack/controller-pin select $NEW $CLI_V\` failed (exit $SEL_RC)" "$SEL_RC" ;;
  esac
  if [ -n "$MOD_T" ]; then vcmp "$MOD_T" "$MOD_CUR"; if [ "$CMP" != 1 ]; then MOD_T=""; fi; fi
fi
report "opm-controller module" "$MOD_CUR" "$MOD_T"

# Each major moves to the newest published catalog of its own major.
declare -A TARGET=()
for pair in "$CAT5=$REP" "$CAT4=$REP4"; do
  cat=${pair%%=*} rep=${pair#*=}
  cur=$(cue_dep_v "$rep/cue.mod/module.cue" "$cat")
  [ -n "$cur" ] || die "\`$rep/cue.mod/module.cue\` pins no \`$cat\`"
  newest "$cat" cue "$cat" --current "$cur" --repo-root .
  TARGET[$cat]=${NEW:-$cur}
  report "opm catalog ${cat##*@}" "$cur" "${TARGET[$cat]}"
done

r hold "$CORE" --repo-root .
HOLD=""
if [ "$RC" = 0 ]; then HOLD=$OUT; fi

# The consistent set, per file (design.md D3; contract §5.2 rules 7 and 8).
# CAT_KEY[d] holds the majors planned for a file; CAT_CUR and CAT_T are keyed
# "file|major".
declare -A CAT_KEY=() CAT_CUR=() CAT_T=() CORE_T=() MOVES=() FROZEN_KEYS=()
plan_file() {
  local d="$1" m="$1/cue.mod/module.cue" cat cc kc cand kt held=0 k top=""
  local -a cats=()
  [ -f "$m" ] || die "\`$m\` does not exist"
  # The majors the file pins; a file with no catalog follows the templates'.
  for cat in "$CAT4" "$CAT5"; do
    if [ -n "$(cue_dep_v "$m" "$cat")" ]; then cats+=("$cat"); fi
  done
  if [ "${#cats[@]}" = 0 ]; then cats=("$CAT5"); fi
  CAT_KEY[$d]=${cats[*]}
  kc=$(cue_dep_v "$m" "$CORE")
  [ -n "$kc" ] || die "\`$m\` pins no \`$CORE\`"
  MOVES[$d]=""

  for cat in "${cats[@]}"; do
    cc=$(cue_dep_v "$m" "$cat")
    CAT_CUR["$d|$cat"]=$cc

    # Catalog: up to the target of its major, never lowered, never past a
    # freeze. A file without a catalog takes the representative's catalog
    # after its move.
    if [ -n "$cc" ]; then
      cand=$cc
      vcmp "$cc" "${TARGET[$cat]}"
      if [ "$CMP" = -1 ] && ! frozen "$m" "$cat"; then cand=${TARGET[$cat]}; fi
    else
      cand=${CAT_T["$REP|$cat"]}
    fi

    # Core follows the catalog's own pin, under an in-date hold (contract §9.11).
    pin_of "$cat" "$cand"
    if [ -n "$HOLD" ]; then
      vcmp "$X" "$HOLD"
      if [ "$CMP" = 1 ] && [ -n "$cc" ] && [ "$cand" != "$cc" ]; then
        warn "$cat" "catalog \`$cand\` needs core \`$X\`, above the hold \`$HOLD\`; catalog held too"
        cand=$cc
        pin_of "$cat" "$cand"
        vcmp "$X" "$HOLD"
      fi
      if [ "$CMP" = 1 ]; then
        warn "$CORE" "core \`$X\` that catalog \`$cand\` pins is above the hold \`$HOLD\`; core held"
        held=1
      fi
    fi
    CAT_T["$d|$cat"]=$cand
    if [ -n "$cc" ] && [ "$cand" != "$cc" ]; then MOVES[$d]+=" ${cat%@*}@$cand"; fi
    # The file's core is the highest its catalogs pin.
    if [ -z "$top" ]; then
      top=$X
    else
      vcmp "$X" "$top"
      if [ "$CMP" = 1 ]; then top=$X; fi
    fi
  done

  kt=$kc
  if [ "$held" = 0 ]; then
    vcmp "$top" "$kc"
    if [ "$CMP" = 1 ] && ! frozen "$m" "$CORE"; then kt=$top; fi
    if [ "$CMP" = -1 ]; then
      warn "$CORE" "core \`$kc\` is ahead of the core \`$top\` that catalog \`$cand\` pins"
    fi
  fi
  CORE_T[$d]=$kt
  if [ "$kt" != "$kc" ]; then MOVES[$d]+=" ${CORE%@*}@$kt"; fi

  # Every key frozen for a file the task touches, for the check after tidy.
  if [ -n "${MOVES[$d]}" ]; then
    FROZEN_KEYS[$d]=""
    for k in $(cue_deps "$m" | awk '$1 ~ /^(testing\.)?opmodel\.dev\// { print $1 }'); do
      if frozen "$m" "$k"; then FROZEN_KEYS[$d]+=" $k"; fi
    done
  fi
}
for d in "${CUE_DIRS[@]}"; do plan_file "$d"; done

KIND_CUR=$(kind_version)
[ -n "$KIND_CUR" ] || die "\`$KIND\` has no version under \`$CAT4\`"
# The kind file follows hack/platform's catalog up, never down (contract v1.1
# clarification C8): a kind version above it stays, with a warning.
KIND_T=""
vcmp "v$KIND_CUR" "${CAT_T["$REP4|$CAT4"]}"
if [ "$CMP" = -1 ] && ! frozen "$KIND" "$CAT4"; then
  KIND_T=${CAT_T["$REP4|$CAT4"]#v}
elif [ "$CMP" = 1 ]; then
  warn "$CAT4" "\`$KIND\` \`$KIND_CUR\` is ahead of \`hack/platform\` \`${CAT_T["$REP4|$CAT4"]}\`; left as is"
fi

# Version advances, once per PR (design.md D6; contract §5.2 rule 11).
declare -A ADV_B=() ADV_T=() ADV_FINAL=()
for d in "${ADV_DIRS[@]}"; do
  i="$d/identity/identity.cue"
  cur=$(id_version <"$i")
  B=$(git show "$M:$i" | id_version)
  [ -n "$cur" ] && [ -n "$B" ] || die "no Version in \`$i\` (worktree or merge base)"
  ADV_B[$d]=$B
  tgt=$B
  if f_changed "$M" "$d" "$i" || [ -n "${MOVES[$d]:-}" ]; then
    if published "${ADV_COORD[$d]}" "v$B"; then
      r next-patch "v$B"
      tgt=${OUT#v}
    fi
  fi
  ADV_FINAL[$d]=$cur
  vcmp "v$tgt" "v$cur"
  if [ "$CMP" = 1 ]; then
    ADV_T[$d]=$tgt
    ADV_FINAL[$d]=$tgt
  elif [ "$CMP" = -1 ]; then
    warn "${ADV_COORD[$d]}" "\`$i\` declares \`$cur\`, above the cascade target \`$tgt\`; left as is"
  fi
done

# The podinfo consumers (design.md D7).
POD_FINAL=v${ADV_FINAL[$PODDIR]}
declare -A SWAP=() REPIN=()
for c in "${CONSUMERS[@]}"; do
  m="$c/cue.mod/module.cue"
  pc=$(cue_dep_v "$m" "$POD")
  [ -n "$pc" ] || die "\`$m\` pins no \`$POD\`"
  swap=""
  # A consumer whose catalog or core moves runs get and tidy, which need its
  # podinfo published. On a branch that already advanced podinfo, point it at
  # the merge base's published podinfo for that step.
  if [ -n "${MOVES[$c]}" ] && ! published "$POD" "$pc"; then swap=v${ADV_B[$PODDIR]}; fi
  if [ -z "$swap" ] && [ "$pc" = "$POD_FINAL" ]; then continue; fi
  # A frozen pin is never edited, not even for a moment, so a frozen
  # unpublished podinfo leaves get and tidy nothing to resolve.
  if frozen "$m" "$POD"; then
    [ -z "$swap" ] ||
      die "\`$m\` freezes \`$POD\` at the unpublished \`$pc\`, so its catalog and core cannot move; freeze those too, or lift the podinfo freeze"
    continue
  fi
  if [ -n "$swap" ]; then
    published "$POD" "$swap" ||
      die "\`$m\` pins the unpublished \`$POD\` \`$pc\`, and the merge base's \`$swap\` is not published either"
    SWAP[$c]=$swap
  fi
  REPIN[$c]=$POD_FINAL
done

# language.version of every moved CUE upstream against the cue that PR CI
# installs, never the cue on PATH (design.md D8; contract §5.2 rule 10).
CUE_PIN=$(awk 'match($0, /cuelang\.org\/go\/cmd\/cue@v[0-9]+\.[0-9]+\.[0-9]+/) {
  print substr($0, RSTART + 23, RLENGTH - 23); exit }' "$CUE_PIN_SOURCE")
declare -A LANG_DONE=()
lang_check() { # lang_check MODULE VERSION
  [ -z "${LANG_DONE[$1|$2]:-}" ] || return 0
  LANG_DONE[$1|$2]=1
  if [ -z "$CUE_PIN" ]; then
    warn - "no \`cuelang.org/go/cmd/cue\` version in \`$CUE_PIN_SOURCE\`; \`language.version\` not checked"
    return 0
  fi
  local lang
  r language-of "$1" "$2"
  [ "$RC" = 0 ] || return 0
  lang=$OUT
  vcmp "$lang" "$CUE_PIN"
  if [ "$CMP" = 1 ]; then
    warn "$1" "\`$1\` \`$2\` declares \`language.version\` \`$lang\`, newer than the cue \`$CUE_PIN\` that \`$CUE_PIN_SOURCE\` installs"
  fi
}
# Every pin that differs from the merge base once this run is done, not only
# this run's moves: the warnings file starts empty on every run, and the PR
# body lists every pin moved against the base (contract §6.4 step 6).
base_dep_v() { # base_dep_v FILE KEY: the v: of KEY in FILE at the merge base
  git show "$M:$1" 2>/dev/null | cue_dep_v /dev/stdin "$2" || true
}
for d in "${CUE_DIRS[@]}"; do
  m="$d/cue.mod/module.cue"
  for cat in ${CAT_KEY[$d]}; do
    if [ -n "${CAT_CUR["$d|$cat"]}" ] && [ "${CAT_T["$d|$cat"]}" != "$(base_dep_v "$m" "$cat")" ]; then lang_check "$cat" "${CAT_T["$d|$cat"]}"; fi
  done
  if [ "${CORE_T[$d]}" != "$(base_dep_v "$m" "$CORE")" ]; then lang_check "$CORE" "${CORE_T[$d]}"; fi
done

# Anything to do?
work=0
if [ -n "$LIB_T" ] || [ -n "$MOD_T" ] || [ -n "$KIND_T" ]; then work=1; fi
for d in "${CUE_DIRS[@]}"; do if [ -n "${MOVES[$d]}" ]; then work=1; fi; done
if [ "${#ADV_T[@]}" -gt 0 ] || [ "${#REPIN[@]}" -gt 0 ]; then work=1; fi

finish() {
  if [ -n "$START" ]; then
    if [ "$(snapshot)" != "$START" ]; then exit 0; fi
    exit 3
  fi
  if [ -n "$(git status --porcelain --untracked-files=all)" ]; then exit 0; fi
  exit 3
}
if [ "$work" = 0 ]; then
  say "nothing to move"
  finish
fi

# ---------------------------------------------------------------------------
# Phase B: tools, before any edit, so a library move that breaks compilation
# cannot stop the task from producing its diff (contract rule 11).

# cue only when a cue.mod runs get and tidy, opm only for a version advance,
# so a library- or controller-module-only run needs neither.
for d in "${CUE_DIRS[@]}"; do
  if [ -n "${MOVES[$d]}" ]; then command -v cue >/dev/null || die "cue is not on PATH"; break; fi
done
if [ "${#ADV_T[@]}" -gt 0 ]; then
  build_base ./cmd/opm opm
fi

# ---------------------------------------------------------------------------
# Phase C: edit (contract §5.2 rule 12 and §6.4). A failure here exits
# non-zero and may leave a partly edited tree; callers discard it.

# 1. Shipped: library, then the controller module pin.
if [ -n "$LIB_T" ]; then
  before=$(go_requires)
  go get "$LIB@$LIB_T"
  go mod tidy
  after=$(go_requires)
  while read -r p v; do
    [ "$p" != "$LIB" ] || continue
    old=$(awk -v p="$p" '$1 == p { print $2 }' <<<"$before")
    if [ "$old" != "$v" ]; then
      warn "$LIB" "\`go mod tidy\` moved \`$p\` from \`${old:-none}\` to \`$v\`"
    fi
  done <<<"$after"
fi
if [ -n "$MOD_T" ]; then
  # task controller:pin's program, built from the merge base in Phase A.
  "$STATE/bin/controller-pin" "${MOD_T#v}" >&2
fi

# 2. Catalog and core: templates first, then the test trees (CUE_DIRS order).
for d in "${CUE_DIRS[@]}"; do
  [ -n "${MOVES[$d]}" ] || continue
  m="$d/cue.mod/module.cue"
  if [ -n "${SWAP[$d]:-}" ]; then set_cue_dep_v "$m" "$POD" "${SWAP[$d]}"; fi
  before=$(cue_deps "$m")
  lang_before=$(lang_line "$m")
  say "$d:${MOVES[$d]}"
  # shellcheck disable=SC2086 # MOVES holds one word per moved key
  (cd "$d" && cue mod get ${MOVES[$d]} >&2 && cue mod tidy >&2)
  [ "$(lang_line "$m")" = "$lang_before" ] || die "\`cue mod\` changed \`language.version\` in \`$m\`"
  while read -r k v; do
    old=$(awk -v k="$k" '$1 == k { print $2 }' <<<"$before")
    [ "$old" != "$v" ] || continue
    case " ${FROZEN_KEYS[$d]} " in
      *" $k "*) die "\`cue mod tidy\` raised the frozen \`$k\` in \`$m\` from \`$old\` to \`$v\`; freeze the whole module, or hold the upstream" ;;
    esac
    case "$k" in
      "$CAT4" | "$CAT5")
        t=${CAT_T["$d|$k"]:-}
        [ "$v" = "$t" ] || warn "$k" "\`cue mod tidy\` set \`$k\` in \`$m\` to \`$v\`, not the target \`${t:-none}\`" ;;
      "$CORE") [ "$v" = "${CORE_T[$d]}" ] || warn "$k" "\`cue mod tidy\` set \`$k\` in \`$m\` to \`$v\`, not the target \`${CORE_T[$d]}\`" ;;
      *) warn "$k" "\`cue mod tidy\` moved \`$k\` in \`$m\` from \`${old:-none}\` to \`$v\`" ;;
    esac
  done < <(cue_deps "$m")
done
if [ -n "$KIND_T" ]; then
  say "$KIND: $KIND_CUR -> $KIND_T"
  rewrite "$KIND" "$CAT4:" "$KIND_T"
  [ "$(kind_version)" = "$KIND_T" ] || die "could not rewrite the catalog version in \`$KIND\`"
fi

# 3. Version advances.
for d in "${ADV_DIRS[@]}"; do
  [ -n "${ADV_T[$d]:-}" ] || continue
  "$STATE/bin/opm" module version set "${ADV_T[$d]}" "$d" >&2
done

# 4. The podinfo consumers follow the fixture, as text, never followed by get
# or tidy: the new podinfo is published only when this PR merges.
for c in "${CONSUMERS[@]}"; do
  [ -n "${REPIN[$c]:-}" ] || continue
  set_cue_dep_v "$c/cue.mod/module.cue" "$POD" "${REPIN[$c]}"
done

finish
