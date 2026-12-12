# The first scanner run on the cli

Outside tool: zizmor 1.33.1, the release file `zizmor-x86_64-unknown-linux-gnu.tar.gz`, checked
against the sha256 `3e6a301c7a820a2501915f5a9de8c0486da82bdec7965f068477538a98743d43` (the digest of
the release asset in the GitHub API, and the value of a download on 2026-12-12). Run on 2026-12-12
at the root of a checkout of `origin/main` `bc8f1595`, offline, with no token:

```sh
zizmor --offline --no-progress .
zizmor --offline --no-progress --persona pedantic .
zizmor --offline --no-progress --persona auditor .
```

| File | What it holds |
| --- | --- |
| `regular-before.txt` | The output at the default level. Exit code in `regular-before.exit`: 14 |
| `regular-before.tsv` | The same findings, one line each: audit, severity, file, line, note |
| `pedantic-before.txt` | The output at the level `pedantic` |
| `auditor-before.txt` | The output at the level `auditor` |

## The default level: 30 findings

| Audit | Count | Where | On the October list |
| --- | --- | --- | --- |
| `artipacked` (a checkout stores its credential) | 17 | `cascade-task.yml:40`; `ci.yml:20`, `:73`, `:93`; `e2e-cluster.yml:53`; `labels.yml:23`, `:37`; `pr.yml:33`, `:129`, `:150`, `:175`, `:213`, `:249`, `:298`; `publish-fixtures.yml:45`; `release.yml:175`, `:229` | yes |
| `template-injection` (a value in script text) | 3 | `release.yml:194`, `:249`; `publish-fixtures.yml:61` | yes |
| `unpinned-uses` (an action by tag) | 4 | `docs.yml:68`, `:80`, `:92`; `release.yml:275` (the docs-kit workflow) | yes, as the exception |
| `dangerous-triggers` | 2 | `pr-title.yml:21`; `cascade-gates.yml:15` | the first yes; the second no |
| `dependabot-cooldown` | 1 | `dependabot.yml:22` (`gomod`) | yes |
| `github-app` (an App token with every permission of the installation) | 1 | `release.yml:91` | yes |
| `adhoc-packages` (a package installed outside a lockfile) | 2 | `ci.yml:101`, `pr.yml:158` (`npm install -g` of the OpenSpec CLI) | no |

Three findings were not on the list for the cli: the trigger of `cascade-gates.yml`, and the two
installs of the OpenSpec CLI.

## The stricter levels

Both stricter levels report the same 53 findings: the 30 above and 23 more of low or informational
severity (`undocumented-permissions` 14, `concurrency-limits` 4, `template-injection` 3 as help,
`anonymous-definition` 2). The plan does not gate on them.

## What the scanner does not report

A floating tool version (`version: 3.x` of Task) and a tool installed with `go install` at an exact
version are not reported at any level.
