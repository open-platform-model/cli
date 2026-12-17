# Proposal

## Why

The cli renders on core major 1. For a module whose dependency list holds no core at that major, such as each published module of the core 2 line, `opm module vet` and `opm module build` exit 2 and print only "import failed" and a position in a file that the cli makes. The user cannot tell what is wrong.

The library names the cause. Since 1.0.0-beta.14 the kernel returns a typed error for this case, whose message names the module, the core package of the kernel, the core paths that the module lists and the two ways to mend the module. The cli holds that error and does not print it: its shared print of a validation failure shows only the CUE errors inside the error chain.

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

Not in this change:

- The instance commands. An instance package on core 2 fails before any render, in the build of the platform that the cli generates, and the library gives no typed error that names the core major there. That is a gap of the library, recorded in `evidence/03-instance-package-on-core-2/README.md`.
- The read of the core major of a published release, which takes the first core entry of an unordered list. It is a second fault with a rule of its own to settle, recorded in `evidence/02-core-major-read/README.md`.
- The example `--version 1.0.4` of `web_app` in the help and the README. Its new value exists only after `web_app` 1.1.0 is released.

SemVer class: PATCH. The change is a fix of one failure text. Before GA it ships as the next beta, 1.0.0-beta.18.

Tracked on open-platform-model/.github#38.

## User stories

- As a user who renders a module of another core major, I want the cli to name the core major that the module lacks, so that I know to take another release of the module or of the cli.
- As an author of a module, I want the cli to name the two ways to mend my dependency list, so that I can move my module to the core major of the cli.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `kernel-render`: a module that lists no core at the major of the kernel fails as a validation failure with the library's message.

## Impact

- Package: `internal/workflow/render`, one production file and two test files.
- Commands: `opm module vet`, `opm module build`, `opm module apply` and `opm controller install` run the changed function. Only a render that the kernel refuses for a missing core major prints another text.
- Dependencies: none moves. The library pin stays at v1.0.0-beta.14, which holds the typed error.
- Downstream: the catalog and the controller pin the cli as their release tool, so the cascade opens a pin pull request in each after the cli's release.
