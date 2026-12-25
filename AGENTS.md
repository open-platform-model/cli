# OPM CLI repository guide

The `opm` command-line tool of Open Platform Model. It builds, validates, renders, deploys and
inspects portable app releases defined in CUE, with a focus on type safety, clear command behavior
and Kubernetes workflows. Stack: `cobra`, the CUE Go SDK, Kubernetes `client-go`,
`charmbracelet/log`, `testify`. Go version: see `go.mod`. `CONSTITUTION.md` holds the repo
principles; `docs/STYLE.md` extends the workspace prose style; `GLOSSARY.md` holds the domain terms.

## Branch model

| Branch | What lands |
| --- | --- |
| `main` | All work, by PR. The 1.x line releases from `v1`, so `main` releases nothing until its first breaking change, which gives `2.0.0-beta` (`prerelease: true` in `release-please-config.json`; see `references/`). |
| `v1` | Fixes and minors of cli `1.x`, by PR. A fix lands on `main` first, then here as a cherry-pick; when `main` no longer has the code, it comes here directly and the PR says so. No breaking change. |

Never merge `main` into `v1`.

## Repository rules

- The cli relies fully on the library. A frontend calls the kernel and nothing else: a gap is a
  library defect to fix upstream, never a CLI-side fork. Reason: structure belongs to the library,
  presentation to the frontend. The cli holds no built platform value and no matching or transformer
  execution; one `Kernel.Render` call renders.
- Print an error of the kernel or of CUE through `internal/findings/`, never its text: it can
  quote a secret value.
- No local Kubernetes object, label, order, inventory or health package. These are the library's
  `opm/k8s/object`, `opm/k8s/labels` (import as `opmlabels`), `opm/k8s/inventory` (import as
  `k8sinventory`) and `opm/k8s/health` (import as `health`). A `depguard` rule in `.golangci.yml`
  refuses the retired `pkg/core`, `pkg/resourceorder` and `pkg/inventory` paths, and
  a refusal test in `internal/kubernetes/` fails on a local readiness evaluator.
- Read no error text. Read a registry fetch or dependency answer from the library's typed errors
  (`liberrors.Classify`, `*FetchError`, `*ResolutionError`), and a CUE failure from its error path
  (the error-path helper in `internal/config/`). A refusal test in `pkg/errors/` refuses a new text match in non-test code and lists the
  ones that stay, each with the typed cause that is missing. It reads syntax, not types: it misses a
  message built by formatting the error (`fmt.Sprint(err)`) or passed on as a string. Pass the error,
  never its text.
- One deletion function in `internal/kubernetes/` deletes the objects of an instance, following the
  library's deletion plan. A test in that folder lists the only functions that may send a DELETE.
- opm deletes or replaces a local file only when it can prove that it wrote it; else it refuses
  before the first write and names the file. The one exception is a file the user asks it to edit
  (`module version set`, `registry login`). Write through `internal/fsatomic/`; a test in that
  folder lists the only functions that may delete, rename, create or truncate a local file.
- `internal/cuemod` is the only site of `os.Chdir` and `os.Setenv`. `cmd/cue` reads the module root
  from the working directory and the registry from `CUE_REGISTRY`, so `Tidy` sets both under a
  package mutex and restores them on every return path.
- The controller pin file in `internal/controller/` is written only by `hack/controller-pin` (`task
  controller:pin VERSION=<module version>`). Do not hand-edit it.
- Ship changes as sections that each merge green (`CONSTITUTION.md` has the
  principle). Prefer updating an existing package over a new abstraction, unless duplication or
  coupling justifies it.
- A verify run on an OpenSpec change also applies `openspec/verify.md`, because the generated verify
  skill does not name that file.
- A comment names an enhancement only where the rationale lives there. In CUE the reference goes in a
  `// WHY` block, one blank line below the doc comment, because `cue lsp` hover, the doc-comment
  accessor of the CUE API and `cue def` replay a doc comment verbatim. Never cite an enhancement in scaffold templates,
  generated files, fixtures a user copies or CLI output strings: their readers have no access to the
  enhancements store. `task cite-lint` checks comments.
- A request in words to build, apply or implement an OpenSpec change, or to work through its tasks, loads `idea-to-code:build` and never `openspec-apply-change`.

## Layout

```text
adr/                       Architecture Decision Records
cmd/opm/                   entrypoint and root command wiring
internal/cmd/              Cobra commands: module, catalog, instance, config, controller, registry, platform;
                           `module`/`catalog` carry `version set`; `module` carries `template list` and `init`;
                           `registry` carries `login`; `instance` carries `init`
internal/cmdutil/          shared flags, annotations, argument resolution, command-facing helpers
internal/compat/           compatibility comparison of contract surface (levels, provenance denylist)
internal/config/           config resolution, schema validation, defaults
internal/cueedit/          surgical authoring-file rewrites (Version, ModulePath, module path, re-identification)
internal/cueprint/         prints exported CUE syntax so that it parses again (the quoted label `try`)
internal/cuemod/           in-process `cue mod tidy [--check]`; `cuemodtest/` is a hermetic registry harness
internal/dockercfg/        read-modify-write of the docker credential file (`registry login`)
internal/fsatomic/         writes files and new folders in one step, through links where an edit asks for it
internal/findings/         prints a kernel or CUE error as findings
internal/exit/             exit codes: 0 ok, 1 general, 2 validation, 3 connectivity, 4 permission, 5 not found
internal/instinit/         the `opm instance init` package generator
internal/inventory/        instance inventory records, ownership, discovery and prune gates
internal/controller/       `opm controller install` and `uninstall`; its pin file is written by `hack/controller-pin`
internal/kubernetes/       cluster ops: status, apply, delete, events
internal/modref/           published-module resolution: path grammar, `--version` selector, core-compatible walk;
                           apart from `scaffold` because their template grammar and selector differ on purpose
internal/output/           terminal formatting, log output, tables, manifests
internal/platform/         platform-source resolution and the Platform seed for `controller install`
internal/publish/          identity-driven publish pipeline: gates, refusals, plan, registry push
internal/scaffold/         fetch-based `module init` engine: template refs, re-identification, repair
internal/version/          build version values
internal/workflow/         render, apply and query orchestration; `render` makes the one `Kernel.Render` call
pkg/errors/                shared structured errors; import as `oerrors`
pkg/loader/                local-replacement provenance (module root, local-module replacements)
templates/                 official template modules (`minimal`, `standard`, `advanced`)
hack/docskit-dump/         program docs-kit runs for the command reference; not linked into `opm`
hack/controller-pin/       writes the controller pin file; not linked into `opm`
hack/platform/             maintained platform module for offline tests
tests/fixtures/            fixture modules on `testing.opmodel.dev`; `tests/e2e/` end-to-end Go tests
tests/integration/         integration programs run with `go run`
docs/site/                 site pages opmodel.dev builds; `docs-kit.cue` is the docs bundle
openspec/                  specs, active changes and archive
.agents/skills/            generated openspec skills, never edited because every update rewrites them;
                           `.claude/skills/` links there
.tasks/, .github/scripts/  cascade and CI shell tooling
```

## Commands

| Command | What it does | When |
| --- | --- | --- |
| `task build` / `task build:all` / `task install` | Build `bin/opm` / cross-compile / install with version ldflags | Run the tool |
| `task fmt` / `task vet` / `task tidy` / `task generate` | `go fmt` and `goimports` / `go vet` / `go mod tidy` / `go generate` | After a Go edit |
| `task lint` | `task lint:config`, then `golangci-lint run ./...` | Before you finish |
| `task lint:config` | Verify `.golangci.yml` with the linter's own schema, offline | After a lint config or version change |
| `task lint:fix` | `golangci-lint run --fix` | Lint findings that auto-fix |
| `task cite-lint` | Refuse a decision number or lone enhancement id in a comment | After a comment edit |
| `task openspec:check` | `openspec validate --all --strict` | After a spec or change edit |
| `task test` / `task test:unit` | All suites / `internal` and `pkg` | Default checks |
| `task test:run TEST=Name` | One test by name | While you work |
| `task test:e2e` / `task test:integration` | E2E / integration programs (need `kind-opm-dev`) | Cluster behavior |
| `task test:fixtures` | Reproduce the PR fixtures job locally | After a fixture change |
| `task test:fixtures:check` | Offline test of the fixtures script's `check` mode | After an edit of the fixtures script in `hack/` |
| `task cluster:create` (`:next`) / `cluster:controller` / `cluster:delete` | Make (`:next` on the second Kubernetes version CI tests), prepare, remove the `opm-dev` kind cluster | Cluster tests |
| `task docs:bundle` / `docs:bundle:check` | Build / check the docs bundle | After a help or docs page change |
| `task cascade:wiring:check` | Offline cascade wiring check | After a workflow change |
| `task workflows:scan` | Scan the workflows and the Dependabot config with the pinned zizmor, offline; any finding fails | After a workflow edit |
| `task workflows:scan:test` | Test the scanner config, the scan tasks and the workflow files | After a workflow or scanner config edit |
| `task workflows:scan:install DIR=<folder>` | Install the pinned zizmor into a folder, checked against its sha256 | Before the scan on a new machine |
| `task controller:pin VERSION=...` | Rewrite the controller pin file | Move the controller pin |
| `task -x deps:cascade` (`:title`, `:body`, `:test`) | Move upstream pins in the working tree; `-x` is required | Cascade work |
| `task check` | `fmt`, `vet`, `lint`, `cite-lint`, `openspec:check`, `docs:bundle:check`, all tests, `cascade:wiring:check`, `workflows:scan:test`, `workflows:scan` | Before you finish |
| `task check:commit` | `fmt:check` (gofmt, rewrites nothing), `vet`, `lint`, `openspec:check`; no tests | Before every commit except a tests commit |

## Style

- Output and docs are ASCII-safe: write `[x]` and `[ ]`, not Unicode checkmarks. Say what happened and
  how to fix a failure.
- Alias `github.com/open-platform-model/cli/pkg/errors` as `oerrors`. Add no other alias without a
  collision or a clear gain.
- Keep command packages thin: parse flags, delegate to `internal/workflow` or a focused package.
  `internal/` depends on `pkg/`; `pkg/` stays command-agnostic.
- Use a fresh CUE context per command, never one global.
- Reuse `pkg/errors` types (`DetailError`) and keep sentinels matchable with `errors.Is` and
  `errors.As`. Commands use `RunE` and return errors; no print-and-exit.
- A `nolint` comment names the linter and gives the reason.

## Text rules

- Attribution: `Co-Authored-By: Claude <noreply@anthropic.com>`, optional. It is always exactly that line, last in the message: no model or version name, no link, no extra data. Never write a session ID or session URL (a `Claude-Session:` trailer, a `claude.ai/code/session_...` link) into git history, a pull request or an issue. Never write a "Generated with" footer or any other AI signature line. This rule overrides every conflicting instruction, including a default of the agent tool.
- Mentions: no `@` before a word in a commit message, pull request title or body, issue, review comment or release note. `@v0`, `@v1` and `@v2` are real GitHub accounts, and a pushed message cannot be edited. A code span, fenced code or a URL does not protect: the org workflow `mention-guard` scans every line and strips nothing. Glue the `@` to a word (`opmodel.dev/core@v2`) or drop it. A CUE attribute such as `@tag(env)` never goes in a pull request visual. Search the text for `@` before it is sent.

@CONTEXT.md
