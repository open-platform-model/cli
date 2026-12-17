# A module that lists core at two majors under the released cli

## Hypothesis

A module whose dependency list holds core at major 1 and at major 2 renders with a cli on core
major 1. An instance package around it builds with the same cli when the package imports core
at major 1, the core major of the cli.

## Setup

- The released cli 1.0.0-beta.17, which renders on core 1.
- A scratch copy of `opmodel.dev/modules/web_app` 1.0.6, whose `module.cue` imports core at
  major 2. In the copy, `cue mod get opmodel.dev/core@v1.2.0 opmodel.dev/catalogs/opm@v4.9.0`
  and `cue mod tidy` ran, and the import line stayed as it was. `module.cue.txt` is the module
  file after that: it lists core at `v1.2.0` and at `v2.0.0-beta.4`, and the catalog at
  `v4.9.0`.
- Two instance packages inside the copy, so that nothing is published. `instance-core-1.cue.txt`
  imports core at major 1, and the second package is the same file with the import at major 2.
  Both set the same values.
- A scratch home, no cluster, registry
  `opmodel.dev=ghcr.io/open-platform-model,registry.cue.works`.

## Run

In the folder of the copy, on 2026-12-17:

```sh
opm module build .
opm instance vet inst1/instance.cue
opm instance build --offline inst1/instance.cue
opm instance vet inst2/instance.cue
opm instance build --offline inst2/instance.cue
```

## Outcome

`runs.txt` holds the exit codes and the output of the two vet runs.

- `opm module build .` exits 0 and renders 2 objects. The kernel renders a module that lists
  both core majors, so the walk is right to take such a release.
- The instance package on core major 1 vets and builds: exit 0, 2 objects.
- The instance package on core major 2 vets and builds too: exit 0, and its output is equal,
  byte for byte, to the output of the package on core major 1.

Hypothesis held. One more thing showed: for this module the package on the other core major
builds as well. So the unordered read in `opm instance init` does not give a package that
fails. It gives a package whose import line and core pin differ between runs.

Not measured: a real run of `opm instance init` on such a release. The check found no
published release that lists two core majors.
