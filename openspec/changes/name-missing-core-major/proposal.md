# Proposal

## Why

The cli renders on core major 1. For a module whose dependency list holds no core at that major, such as each published module of the core 2 line, `opm module vet` and `opm module build` exit 2 and print only "import failed" and a position in a file that the cli makes. The user cannot tell what is wrong.

The library names the cause. Since 1.0.0-beta.14 the kernel returns a typed error for this case, whose message names the module, the core package of the kernel, the core paths that the module lists and the two ways to mend the module. The cli holds that error and does not print it: its shared print of a validation failure shows only the CUE errors inside the error chain.

A second fault stands beside it. With no `--version`, the cli reads the core major of a published release from the dependency list of its module file, and it takes the first core entry that an unordered list gives. A release that lists core at major 1 and at major 2 is then selected in one run and skipped in another. `opm instance init` reads the core pin of the selected release in the same way, so the import line and the core pin of the package that it writes differ between runs. The kernel renders a module that lists both core majors, so the right answer for such a release is "selected".

## What Changes

- The function of the render workflow that prints a failed render gains one case: an error chain that holds the library's missing-core error prints the message of that error, on one error line under the header `render failed`.
- Every command that renders a module prints it: `opm module vet`, `opm module build`, `opm module apply` and `opm controller install` go through the same function.
- The exit code stays 2, the code of a validation failure. No command, no flag and no other output changes.

What a user sees for `opm module build .` in a copy of `web_app` 1.0.6, before:

```text
ERRO render failed: 1 issue

import failed
  values.opmodel.dev/modules/web_app/opm-synth-instance@v1
    > instance.cue:4:2
```

After, on one line (broken here for the page; `<module directory>` stands for the path of the module):

```text
ERRO render failed: module opmodel.dev/modules/web_app@v1 lists no opmodel.dev/core@v1 in its
dependencies (it lists opmodel.dev/core@v2), and the kernel makes an instance on
opmodel.dev/core@v1: pin a release of a catalog that is built on opmodel.dev/core@v1, or add
opmodel.dev/core@v1 to the dependencies of the module: instance synthesis: loading instance
package from <module directory> (./opm-synth-instance): import failed:
<module directory>/opm-synth-instance/instance.cue:4:2: cannot find package
"opmodel.dev/core@v1": cannot find module providing package opmodel.dev/core@v1
```

The read of the core major of a published release:

- A release counts as built on a core major when its dependency list holds core at that major. With no `--version`, a release that lists core at major 1 and at major 2 is selected by a cli on core 1 in every run, and by a cli on core 2 in every run.
- A major that is skipped for its core keeps its reason for a release with one core major: `requires core v2`. For a release that lists several core majors, none of them the cli's, the reason names each of them, lowest first: `requires core v2 or v3`.
- `opm instance init` gives the package the core major of the cli when the selected release lists it, and otherwise the highest core major that the release lists. The import line and the core pin of the package are the same in every run.
- For a release with one core major nothing changes. No published release that this change looked at lists two.

What a user sees for `opm module build <path>` with no `--version`, when the newest release of major 1 lists core 1 and core 2 and an older major 0 is on core 1. The lines have the form of the report of today; the versions are an example, because the change found no published release that lists two core majors. Before, in a part of the runs (about one in eight in the measurement of the loop; the other runs select the release):

```text
INFO Resolved <path> -> v0 0.1.1 (highest major on core v1)
INFO   skipped v1: requires core v2
```

After, in every run:

```text
INFO Resolved <path> -> v1 1.1.0 (highest major on core v1)
```

Not in this change:

- The instance commands. An instance package on core 2 fails before any render, in the build of the platform that the cli generates, and the library gives no typed error that names the core major there. That is a gap of the library, recorded in `evidence/03-instance-package-on-core-2/README.md`.
- The example `--version 1.0.4` of `web_app` in the help and the README. Its new value exists only after `web_app` 1.1.0 is released.

SemVer class: PATCH. The change is a fix of one failure text and of one read that differed between runs. Before GA it ships as the next beta, 1.0.0-beta.18.

Tracked on open-platform-model/.github#38.

## User stories

- As a user who renders a module of another core major, I want the cli to name the core major that the module lacks, so that I know to take another release of the module or of the cli.
- As an author of a module, I want the cli to name the two ways to mend my dependency list, so that I can move my module to the core major of the cli.
- As a user who names no version, I want the cli to pick the same release of a module in every run, so that a build that passed once passes again.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `kernel-render`: a module that lists no core at the major of the kernel fails as a validation failure with the library's message.
- `published-module-resolution`: a release counts as built on each core major that it lists, and the skip reason names every listed core major.
- `instance-init`: init takes one core major from a release that lists several.

## Impact

- Package: `internal/workflow/render`, one production file and two test files.
- Packages of the read: `internal/modref`, one new production file and one changed, and `internal/cmd/instance`, one changed production file; three test files, two of them new, and the test helper of the in-memory registry.
- Commands: `opm module vet`, `opm module build`, `opm module apply` and `opm controller install` run the changed function. Only a render that the kernel refuses for a missing core major prints another text.
- Commands of the read: every command that takes a published module with no `--version` (`opm module build`, `opm module apply`, `opm instance init`) resolves through the changed walk. Only a release that lists several core majors resolves another way.
- Dependencies: none moves. The library pin stays at v1.0.0-beta.14, which holds the typed error.
- Downstream: the catalog and the controller pin the cli as their release tool, so the cascade opens a pin pull request in each after the cli's release.
