#!/usr/bin/env bash
# Scenario test of the workflow scan: task workflows:scan on the fixture trees
# under .tasks/workflows-scan/testdata/ (each with its own .github/ folder,
# scanned under the .github/zizmor.yml of this repository), the content of
# that config, task workflows:scan:install with a stand-in for curl, and the
# scan steps of the Lint job of pr.yml, the script text of the run: steps,
# the release App token step of release.yml, the trigger and the grant of
# pr-title.yml, the cooldown of the gomod entry of dependabot.yml, the
# package file and the lockfile of the OpenSpec CLI under .github/openspec/,
# the install steps of the two openspec jobs, the openspec:install and check
# tasks of Taskfile.yml, the scan step of the Lint job of ci.yml, and
# task workflows:scan on the repository itself. Offline.
#
# Needs zizmor at the pinned version on PATH (task workflows:scan:install),
# Task, mikefarah yq v4 and jq. Local: task workflows:scan:test.
#
# Prints "ok   <case>" or "FAIL <case>: <why>" for each case; exits 0 when
# nothing failed, else 1.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"
DATA=.tasks/workflows-scan/testdata

need() { echo "workflows-scan-test: $1" >&2; exit 2; }
command -v task >/dev/null || need "task is required"
grep -q mikefarah <<<"$(yq --version 2>/dev/null)" || need "mikefarah yq v4 is required"
command -v jq >/dev/null || need "jq is required"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

failed=0
count=0
ok() { count=$((count + 1)); echo "ok   $1"; }
# fail CASE WHY [OUTPUT_FILE]: one FAIL line, then the last lines of the
# output, indented.
fail() {
  count=$((count + 1))
  failed=$((failed + 1))
  echo "FAIL $1: $2"
  if [ -n "${3:-}" ] && [ -s "$3" ]; then tail -n 20 "$3" | sed 's/^/    /'; fi
}

# scan CASE [ENV=VALUE...]: task workflows:scan on the tree of CASE, with the
# given variables in its environment. Sets RC and OUT (the file of the output).
scan() {
  local name=$1
  shift
  OUT=$work/$name.out
  RC=0
  env "$@" task workflows:scan DIR="$DATA/$name" >"$OUT" 2>&1 || RC=$?
}

# refused CASE AUDIT FILE: the scan of CASE fails, and its output names the
# audit in square brackets and FILE of that tree.
refused() {
  local name=$1 audit=$2 file=$3
  scan "$name"
  if [ "$RC" -eq 0 ]; then fail "$name" "the scan passed, want a failure" "$OUT"; return; fi
  if ! grep -Fq -- "[$audit]" "$OUT"; then fail "$name" "output names no [$audit]" "$OUT"; return; fi
  if ! grep -Fq -- "$name/$file" "$OUT"; then fail "$name" "output names no $file" "$OUT"; return; fi
  ok "$name"
}

# accepted CASE: the scan of CASE passes.
accepted() {
  scan "$1"
  if [ "$RC" -ne 0 ]; then fail "$1" "the scan failed with exit $RC, want a pass" "$OUT"; return; fi
  ok "$1"
}

# The rules that refuse, each on a tree with one finding of its audit.
refused tag-pin unpinned-uses .github/workflows/tag-pin.yml
refused dangerous-trigger dangerous-triggers .github/workflows/target.yml
refused stored-credential artipacked .github/workflows/checkout.yml
refused actor-in-script template-injection .github/workflows/login.yml
refused app-token-no-permission github-app .github/workflows/app-token.yml
refused adhoc-package adhoc-packages .github/workflows/npm-global.yml
refused dependabot-no-cooldown dependabot-cooldown .github/dependabot.yml

# The two exceptions of .github/zizmor.yml.
accepted docs-kit-tag
accepted cascade-gates

# The config holds the two exceptions and nothing else.
config_case() {
  local name=config-exceptions got want
  want='{"rules":{"dangerous-triggers":{"ignore":["cascade-gates.yml"]},"unpinned-uses":{"config":{"policies":{"open-platform-model/docs-kit/*":"ref-pin"}}}}}'
  if [ ! -f .github/zizmor.yml ]; then fail "$name" ".github/zizmor.yml is missing"; return; fi
  if ! got=$(yq -o=json '.' .github/zizmor.yml 2>"$work/$name.err" | jq -cS .); then
    fail "$name" ".github/zizmor.yml does not parse" "$work/$name.err"
    return
  fi
  if [ "$got" != "$want" ]; then fail "$name" "config is $got, want $want"; return; fi
  ok "$name"
}
config_case

# No workflow carries an ignore comment of the scanner.
ignore_comment_case() {
  local name=no-ignore-comment
  if grep -rnE 'zizmor:[[:space:]]*ignore' .github/workflows/ >"$work/$name.out"; then
    fail "$name" "a workflow carries an ignore comment" "$work/$name.out"
    return
  fi
  ok "$name"
}
ignore_comment_case

# A scanner of another version on PATH: the scan is refused before it runs the
# scanner on the tree, and the message names the install task. The tree scans
# clean, so a scan that ran anyway would pass.
version_case() {
  local name=other-version bin=$work/other-version-bin log=$work/other-version-scans.log
  mkdir -p "$bin"
  cp "$DATA/other-version/zizmor" "$bin/zizmor"
  chmod +x "$bin/zizmor"
  OUT=$work/$name.out
  RC=0
  PATH="$bin:$PATH" WORKFLOWS_SCAN_ZIZMOR_LOG="$log" \
    task workflows:scan DIR="$DATA/docs-kit-tag" >"$OUT" 2>&1 || RC=$?
  if [ "$RC" -eq 0 ]; then fail "$name" "the scan passed, want a failure" "$OUT"; return; fi
  if [ -e "$log" ]; then fail "$name" "the scanner ran on the tree: $(tr '\n' ' ' <"$log")" "$OUT"; return; fi
  if ! grep -Fq -- "task workflows:scan:install" "$OUT"; then
    fail "$name" "message names no 'task workflows:scan:install'" "$OUT"
    return
  fi
  ok "$name"
}
version_case

# The install, with a stand-in for curl that hands over a prepared archive:
# one zizmor file at its root, as in the release archive.
src=$work/archive-src
mkdir -p "$src" "$work/curl-bin"
cp "$DATA/install/zizmor" "$src/zizmor"
chmod +x "$src/zizmor"
ARCHIVE=$work/zizmor-test.tar.gz
tar -czf "$ARCHIVE" -C "$src" zizmor
ARCHIVE_SHA256=$(sha256sum "$ARCHIVE" | cut -d' ' -f1)
cp "$DATA/install/curl" "$work/curl-bin/curl"
chmod +x "$work/curl-bin/curl"

# run_install CASE [VAR=VALUE...]: task workflows:scan:install into a new
# folder, with the stand-in for curl first on PATH. Sets RC, OUT, TARGET and
# CURL_LOG.
run_install() {
  local name=$1
  shift
  OUT=$work/$name.out
  TARGET=$work/$name-target
  CURL_LOG=$work/$name-curl.log
  RC=0
  PATH="$work/curl-bin:$PATH" WORKFLOWS_SCAN_ARCHIVE="$ARCHIVE" WORKFLOWS_SCAN_CURL_LOG="$CURL_LOG" \
    task workflows:scan:install DIR="$TARGET" "$@" >"$OUT" 2>&1 || RC=$?
}

# An archive whose sha256 equals the pin: given for this call on the command
# line, in the place of the pin.
install_match_case() {
  local name=install-match got
  run_install "$name" ZIZMOR_SHA256="$ARCHIVE_SHA256"
  if [ "$RC" -ne 0 ]; then fail "$name" "the install failed with exit $RC, want a pass" "$OUT"; return; fi
  if [ ! -s "$CURL_LOG" ]; then fail "$name" "the install never asked curl for the archive" "$OUT"; return; fi
  if [ ! -x "$TARGET/zizmor" ]; then fail "$name" "the target folder holds no zizmor binary" "$OUT"; return; fi
  got=$("$TARGET/zizmor" 2>&1 || true)
  if [ "$got" != "zizmor from the test archive" ]; then
    fail "$name" "the target zizmor is not the one of the archive: $got" "$OUT"
    return
  fi
  ok "$name"
}
install_match_case

# The same archive against the pin of Taskfile.yml, which differs from it.
install_mismatch_case() {
  local name=install-mismatch
  run_install "$name"
  if [ "$RC" -eq 0 ]; then fail "$name" "the install passed, want a failure" "$OUT"; return; fi
  if [ ! -s "$CURL_LOG" ]; then fail "$name" "the install never asked curl for the archive" "$OUT"; return; fi
  if [ -e "$TARGET/zizmor" ]; then fail "$name" "the target folder holds a zizmor binary" "$OUT"; return; fi
  ok "$name"
}
install_mismatch_case

# The Lint job of pr.yml: after "Verify the docs-kit pins agree", a step that
# runs task workflows:scan:install, and after it a step that runs
# task workflows:scan:test.
pr_lint_case() {
  local name=pr-lint-steps steps
  if ! steps=$(yq -o=json '.jobs.lint.steps' .github/workflows/pr.yml 2>"$work/$name.err"); then
    fail "$name" "pr.yml does not parse" "$work/$name.err"
    return
  fi
  if jq -e '
      def at(f): [range(length) as $k | select(.[$k] | f) | $k];
      def runs(t): (.run // "") | test("(^|\\s)task " + t + "(\\s|$)");
      (at(.name == "Verify the docs-kit pins agree") | first) as $pin
      | $pin != null
        and ((at(runs("workflows:scan:install")) | map(select(. > $pin)) | first) as $install
          | $install != null
            and (at(runs("workflows:scan:test")) | map(select(. > $install)) | length > 0))
    ' >/dev/null <<<"$steps"; then
    ok "$name"
    return
  fi
  jq -r '.[] | "step: " + (.name // .uses // (.run | split("\n") | first))' <<<"$steps" >"$work/$name.out"
  fail "$name" "no step that runs task workflows:scan:install after \"Verify the docs-kit pins agree\", with a step that runs task workflows:scan:test after it" "$work/$name.out"
}
pr_lint_case

# No script text of a run: step under .github/workflows/ holds an expression
# that names the secrets context or github.actor. The scanner refuses the actor
# name there and not a secret alone, so this case reads the files. Each hit is
# printed as "<file>: job <id>, step <index>: <expression>".
run_text_case() {
  local name=run-no-secret-or-actor f json=$work/run-no-secret-or-actor.json hits=$work/run-no-secret-or-actor.out
  local expr_re='\$\{\{(?:[^}]|\}(?!\}))*\}\}'
  local named_re="(^|[^A-Za-z0-9_.-])secrets([^A-Za-z0-9_-]|\$)|github(\\.actor([^A-Za-z0-9_-]|\$)|\\[\\s*'actor'\\s*\\])"
  : >"$hits"
  for f in .github/workflows/*.yml .github/workflows/*.yaml; do
    [ -e "$f" ] || continue
    if ! yq -o=json '.' "$f" >"$json" 2>"$work/$name.err"; then
      fail "$name" "$f does not parse" "$work/$name.err"
      return
    fi
    if ! jq -r --arg file "$f" --arg expr "$expr_re" --arg named "$named_re" '
        (.jobs // {}) | to_entries[] | .key as $job
        | (.value.steps // []) | to_entries[] | select(.value.run | type == "string")
        | .key as $i
        | [.value.run | scan($expr)] | map(select(test($named; "i"))) | .[]
        | "\($file): job \($job), step \($i): \(.)"
      ' "$json" >>"$hits" 2>"$work/$name.err"; then
      fail "$name" "the run steps of $f could not be read" "$work/$name.err"
      return
    fi
  done
  if [ -s "$hits" ]; then
    fail "$name" "$(wc -l <"$hits") expressions of secrets or github.actor in run: script text" "$hits"
    return
  fi
  ok "$name"
}
run_text_case

# The step of the release-please job of release.yml that uses
# actions/create-github-app-token: one such step, whose inputs name the owner
# and the repository of this workflow run, contents write and pull-requests
# write, and no other permission-* input. The scanner does not ask for the
# repository, so this case reads the file.
token_step_case() {
  local name=release-app-token-scope steps
  if ! steps=$(yq -o=json '.jobs."release-please".steps' .github/workflows/release.yml 2>"$work/$name.err"); then
    fail "$name" "release.yml does not parse" "$work/$name.err"
    return
  fi
  if jq -e '
      [(. // [])[] | select((.uses // "") | startswith("actions/create-github-app-token@"))]
      | length == 1
        and (.[0].with // {}
          | .owner == "${{ github.repository_owner }}"
            and .repositories == "${{ github.event.repository.name }}"
            and ."permission-contents" == "write"
            and ."permission-pull-requests" == "write"
            and ([keys[] | select(startswith("permission-"))] | sort)
              == ["permission-contents", "permission-pull-requests"])
    ' >/dev/null <<<"$steps"; then
    ok "$name"
    return
  fi
  jq -c '[(. // [])[] | select((.uses // "") | startswith("actions/create-github-app-token@")) | .with]' \
    <<<"$steps" >"$work/$name.out"
  fail "$name" "the token step of the release-please job is not one step with owner, repositories, permission-contents: write and permission-pull-requests: write and no other permission-* input" "$work/$name.out"
}
token_step_case

# The title check, pr-title.yml: its only trigger is pull_request with the
# types opened, edited, reopened and synchronize; its only grant is
# pull-requests: read (an absent permissions block is the default grant, a
# string such as read-all is more than that grant); no step uses a checkout
# action. The scanner does not see the types or the grant, so this case reads
# the file.
title_check_case() {
  local name=title-check-one-trigger wf
  if ! wf=$(yq -o=json '.' .github/workflows/pr-title.yml 2>"$work/$name.err"); then
    fail "$name" "pr-title.yml does not parse" "$work/$name.err"
    return
  fi
  if jq -e '
      .permissions as $top
      | (.on | type == "object" and keys == ["pull_request"])
        and ((.on.pull_request.types // []) | sort == ["edited", "opened", "reopened", "synchronize"])
        and ($top | type == "object")
        and ([(.jobs // {})[] | (.permissions // $top)] as $grants
          | ($grants | all(type == "object"))
            and ([$grants[] | to_entries[] | select(.value != "none") | "\(.key): \(.value)"] | unique)
              == ["pull-requests: read"])
        and ([(.jobs // {})[] | (.steps // [])[]
          | select((.uses // "") | ascii_downcase | startswith("actions/checkout"))] | length == 0)
    ' >/dev/null <<<"$wf"; then
    ok "$name"
    return
  fi
  jq -c '{on, permissions, jobs: ((.jobs // {}) | map_values({permissions, uses: [(.steps // [])[] | .uses // empty]}))}' \
    <<<"$wf" >"$work/$name.out"
  fail "$name" "pr-title.yml does not run only on pull_request with the types opened, edited, reopened and synchronize, with the one grant pull-requests: read and no checkout step" "$work/$name.out"
}
title_check_case

# The gomod entry of dependabot.yml: one such entry, and it holds cooldown
# with default-days: 7.
gomod_cooldown_case() {
  local name=gomod-cooldown updates
  if ! updates=$(yq -o=json '.updates' .github/dependabot.yml 2>"$work/$name.err"); then
    fail "$name" "dependabot.yml does not parse" "$work/$name.err"
    return
  fi
  if jq -e '
      [(. // [])[] | select(."package-ecosystem" == "gomod")]
      | length == 1 and .[0].cooldown."default-days" == 7
    ' >/dev/null <<<"$updates"; then
    ok "$name"
    return
  fi
  jq -c '[(. // [])[] | select(."package-ecosystem" == "gomod") | {cooldown}]' <<<"$updates" >"$work/$name.out"
  fail "$name" "the gomod entry of dependabot.yml is not one entry with cooldown default-days: 7" "$work/$name.out"
}
gomod_cooldown_case

# The package file of the OpenSpec CLI that CI installs: .github/openspec/
# package.json holds @fission-ai/openspec as its only dependency (no other
# dependency field holds a package either), at an exact version with no range
# sign, and package-lock.json holds that package at the same version.
openspec_package_case() {
  local name=openspec-package-pin pkg=.github/openspec/package.json lock=.github/openspec/package-lock.json f want got
  for f in "$pkg" "$lock"; do
    if [ ! -f "$f" ]; then fail "$name" "$f is missing"; return; fi
    if ! jq -e . "$f" >/dev/null 2>"$work/$name.err"; then fail "$name" "$f does not parse" "$work/$name.err"; return; fi
  done
  if ! want=$(jq -er '
      (.dependencies // {}) as $d
      | select(($d | type == "object") and ($d | keys) == ["@fission-ai/openspec"]
        and ([.devDependencies, .optionalDependencies, .peerDependencies]
          | map(select(type == "object") | length) | add // 0) == 0)
      | $d["@fission-ai/openspec"]
      | select(type == "string"
        and test("^[0-9]+\\.[0-9]+\\.[0-9]+(-[0-9A-Za-z.-]+)?(\\+[0-9A-Za-z.-]+)?$"))
    ' "$pkg" 2>/dev/null); then
    jq -c '{dependencies, devDependencies, optionalDependencies, peerDependencies}' "$pkg" >"$work/$name.out"
    fail "$name" "$pkg does not hold @fission-ai/openspec as its only dependency at an exact version" "$work/$name.out"
    return
  fi
  got=$(jq -r '.packages["node_modules/@fission-ai/openspec"].version // "no version"' "$lock")
  if [ "$got" != "$want" ]; then
    fail "$name" "$lock holds @fission-ai/openspec at $got, $pkg names $want"
    return
  fi
  ok "$name"
}
openspec_package_case

# The openspec jobs of ci.yml and pr.yml: each holds a step that runs
# npm ci --ignore-scripts --prefix .github/openspec, and no step of either runs
# npm install (or its short forms i, in and add).
openspec_jobs_case() {
  local name=openspec-jobs-lockfile f job bad=0
  : >"$work/$name.out"
  for f in .github/workflows/ci.yml .github/workflows/pr.yml; do
    if ! job=$(yq -o=json '.jobs.openspec' "$f" 2>"$work/$name.err"); then
      fail "$name" "$f does not parse" "$work/$name.err"
      return
    fi
    if ! jq -e '
        def runs(re): (.run // "") | test(re);
        (.steps // []) as $s
        | ($s | any(runs("(^|\\s)npm ci --ignore-scripts --prefix \\.github/openspec(\\s|$)")))
          and ($s | any(runs("(^|[\\s;&|(])npm\\s+(install|i|in|add)(\\s|$)")) | not)
      ' >/dev/null <<<"$job"; then
      echo "$f, job openspec:" >>"$work/$name.out"
      jq -r '(.steps // [])[] | "  step: " + (.name // .uses // ((.run // "") | split("\n") | first))' \
        <<<"$job" >>"$work/$name.out"
      bad=1
    fi
  done
  if [ "$bad" -ne 0 ]; then
    fail "$name" "an openspec job has no step that runs npm ci --ignore-scripts --prefix .github/openspec, or a step that runs npm install" "$work/$name.out"
    return
  fi
  ok "$name"
}
openspec_jobs_case

# The openspec jobs of ci.yml and pr.yml validate with the CLI of the
# lockfile: after the step that runs npm ci from .github/openspec, the folder
# .github/openspec/node_modules/.bin goes onto $GITHUB_PATH (in that step or a
# later one), and after that a step runs task openspec:check.
openspec_check_case() {
  local name=openspec-check-uses-locked-cli f job bad=0
  : >"$work/$name.out"
  for f in .github/workflows/ci.yml .github/workflows/pr.yml; do
    if ! job=$(yq -o=json '.jobs.openspec' "$f" 2>"$work/$name.err"); then
      fail "$name" "$f does not parse" "$work/$name.err"
      return
    fi
    if ! jq -e '
        def at(f): [range(length) as $k | select(.[$k] | f) | $k];
        def runs(re): (.run // "") | test(re);
        (.steps // [])
        | (at(runs("(^|\\s)npm ci --ignore-scripts --prefix \\.github/openspec(\\s|$)")) | first) as $ci
        | $ci != null
          and ((at(runs("\\.github/openspec/node_modules/\\.bin\"?\\s*>>\\s*\"?\\$\\{?GITHUB_PATH"))
              | map(select(. >= $ci)) | first) as $path
            | $path != null
              and (at(runs("(^|\\s)task openspec:check(\\s|$)")) | map(select(. > $path)) | length > 0))
      ' >/dev/null <<<"$job"; then
      echo "$f, job openspec:" >>"$work/$name.out"
      jq -r '(.steps // [])[] | "  step: " + (.name // .uses // ((.run // "") | split("\n") | first))' \
        <<<"$job" >>"$work/$name.out"
      bad=1
    fi
  done
  if [ "$bad" -ne 0 ]; then
    fail "$name" "an openspec job does not put .github/openspec/node_modules/.bin on \$GITHUB_PATH after its npm ci step and then run task openspec:check" "$work/$name.out"
    return
  fi
  ok "$name"
}
openspec_check_case

# The openspec:install task of Taskfile.yml: its command names
# .github/openspec/package.json and holds no version number.
openspec_install_task_case() {
  local name=openspec-install-reads-package task_json text
  if ! task_json=$(yq -o=json '.tasks."openspec:install"' Taskfile.yml 2>"$work/$name.err"); then
    fail "$name" "Taskfile.yml does not parse" "$work/$name.err"
    return
  fi
  text=$(jq -r '
      def text: if type == "string" then .
        elif type == "array" then (.[] | text)
        elif type == "object" then ((.cmd // empty | text), ((.cmds // [])[] | text))
        else empty end;
      [text] | join("\n")
    ' <<<"$task_json")
  printf '%s\n' "$text" >"$work/$name.out"
  if [ -z "$text" ]; then fail "$name" "Taskfile.yml has no openspec:install task with a command"; return; fi
  if ! grep -Fq -- ".github/openspec/package.json" <<<"$text"; then
    fail "$name" "the command names no .github/openspec/package.json" "$work/$name.out"
    return
  fi
  if grep -Eq -- '[0-9]+(\.[0-9]+)+|@[~^]?[0-9]' <<<"$text"; then
    fail "$name" "the command holds a version number" "$work/$name.out"
    return
  fi
  ok "$name"
}
openspec_install_task_case

# The Lint job of pr.yml: after the step that runs task workflows:scan:test, a
# step that runs task workflows:scan.
pr_lint_scan_case() {
  local name=pr-lint-scans-repository steps
  if ! steps=$(yq -o=json '.jobs.lint.steps' .github/workflows/pr.yml 2>"$work/$name.err"); then
    fail "$name" "pr.yml does not parse" "$work/$name.err"
    return
  fi
  if jq -e '
      def at(f): [range(length) as $k | select(.[$k] | f) | $k];
      def runs(t): (.run // "") | test("(^|\\s)task " + t + "(\\s|$)");
      (. // [])
      | (at(runs("workflows:scan:test")) | first) as $test
      | $test != null and (at(runs("workflows:scan")) | map(select(. > $test)) | length > 0)
    ' >/dev/null <<<"$steps"; then
    ok "$name"
    return
  fi
  jq -r '(. // [])[] | "step: " + (.name // .uses // ((.run // "") | split("\n") | first))' <<<"$steps" >"$work/$name.out"
  fail "$name" "no step that runs task workflows:scan after the step that runs task workflows:scan:test" "$work/$name.out"
}
pr_lint_scan_case

# The Lint job of ci.yml: a step that runs task workflows:scan:install, and
# after it a step that runs task workflows:scan.
ci_lint_scan_case() {
  local name=ci-lint-scans-repository steps
  if ! steps=$(yq -o=json '.jobs.lint.steps' .github/workflows/ci.yml 2>"$work/$name.err"); then
    fail "$name" "ci.yml does not parse" "$work/$name.err"
    return
  fi
  if jq -e '
      def at(f): [range(length) as $k | select(.[$k] | f) | $k];
      def runs(t): (.run // "") | test("(^|\\s)task " + t + "(\\s|$)");
      (. // [])
      | (at(runs("workflows:scan:install")) | first) as $install
      | $install != null and (at(runs("workflows:scan")) | map(select(. > $install)) | length > 0)
    ' >/dev/null <<<"$steps"; then
    ok "$name"
    return
  fi
  jq -r '(. // [])[] | "step: " + (.name // .uses // ((.run // "") | split("\n") | first))' <<<"$steps" >"$work/$name.out"
  fail "$name" "no step that runs task workflows:scan:install with a step that runs task workflows:scan after it" "$work/$name.out"
}
ci_lint_scan_case

# The check task of Taskfile.yml runs the tasks workflows:scan:test and
# workflows:scan, as a task: entry or as a task command in cmds, or in deps.
check_task_case() {
  local name=check-task-runs-scan check
  if ! check=$(yq -o=json '.tasks.check' Taskfile.yml 2>"$work/$name.err"); then
    fail "$name" "Taskfile.yml does not parse" "$work/$name.err"
    return
  fi
  if jq -e '
      [ ((.cmds // [])[]
          | if type == "string" then (scan("(?:^|\\s)task\\s+([^\\s;&|]+)") | .[0])
            elif type == "object" then (.task // empty)
            else empty end),
        ((.deps // [])[]
          | if type == "string" then .
            elif type == "object" then (.task // empty)
            else empty end)
      ] | map(ltrimstr(":")) as $run
      | ($run | any(. == "workflows:scan:test")) and ($run | any(. == "workflows:scan"))
    ' >/dev/null <<<"$check"; then
    ok "$name"
    return
  fi
  jq -c '{cmds, deps}' <<<"$check" >"$work/$name.out"
  fail "$name" "the check task does not run both workflows:scan:test and workflows:scan" "$work/$name.out"
}
check_task_case

# The scan of the repository itself, run once for the cases that read it.
# Sets REPO_RC and REPO_OUT.
REPO_OUT=$work/repository-scan.out
REPO_RC=0
task workflows:scan >"$REPO_OUT" 2>&1 || REPO_RC=$?

# clean_of CASE AUDIT: the scan of the repository ran, and its output names
# no finding of AUDIT. The scan as a whole may still fail on findings of other
# audits. A scan that failed with no finding at all in its output did not run
# the scanner (a refused precondition, a missing task), so it counts as a
# failure of the case and not as a clean repository.
clean_of() {
  local name=$1 audit=$2
  if [ "$REPO_RC" -ne 0 ] && ! grep -Eq -- '\[[a-z-]+\]' "$REPO_OUT"; then
    fail "$name" "the scan of the repository failed with exit $REPO_RC and named no finding" "$REPO_OUT"
    return
  fi
  if grep -Fq -- "[$audit]" "$REPO_OUT"; then
    grep -F -A3 -- "[$audit]" "$REPO_OUT" >"$work/$name.out"
    fail "$name" "the scan of the repository names [$audit] $(grep -Fc -- "[$audit]" "$REPO_OUT") times" "$work/$name.out"
    return
  fi
  ok "$name"
}

# No checkout of the repository stores its credential.
clean_of repository-no-artipacked artipacked

# No run step of the repository expands the actor name, and the release App
# token names its permissions.
clean_of repository-no-template-injection template-injection
clean_of repository-no-github-app github-app

# The title check runs on no dangerous trigger, and every Dependabot entry has
# a cooldown.
clean_of repository-no-dangerous-triggers dangerous-triggers
clean_of repository-no-dependabot-cooldown dependabot-cooldown

# The scan of the repository passes: it reports no finding of any audit.
repository_no_finding_case() {
  local name=repository-no-finding
  if [ "$REPO_RC" -ne 0 ]; then
    fail "$name" "the scan of the repository failed with exit $REPO_RC, want a pass" "$REPO_OUT"
    return
  fi
  ok "$name"
}
repository_no_finding_case

if [ "$failed" -ne 0 ]; then
  echo "workflows-scan-test: $failed of $count cases failed"
  exit 1
fi
echo "workflows-scan-test: all $count cases passed"
