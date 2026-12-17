# An instance package on core 2 under the released cli

## Hypothesis

The instance commands never reach the missing-core error of the library. An instance package
on core 2 fails earlier, with another text that names no core major.

## Setup

- The released cli 1.0.0-beta.17, which renders on core 1.
- An instance package that `opm instance init web opmodel.dev/modules/web_app -n demo
  --version v1` of that cli wrote on 2026-12-17: `module.cue.txt` is its module file and
  `instance.cue.txt` is its instance file. It imports core at major 2 and pins `web_app`
  1.0.6, core 2.0.0-beta.4 and the catalog 4.6.0.
- A scratch home, no cluster, registry `opmodel.dev=ghcr.io/open-platform-model,registry.cue.works`.

## Run

In the folder of the instance package (the two files under their own names, `module.cue` in
`cue.mod/`):

```sh
opm instance vet instance.cue
opm instance build --offline instance.cue
```

## Outcome

`instance-commands.txt` holds both outputs. Both commands exit 1 before any render: the
platform that the cli generates from the pins of the package does not build, and the text is
"field not allowed" at the `provides` field of the catalog entry. No line names a core major.

Hypothesis held. The failure is in the build of the platform, where the library gives no typed
error for a catalog on another core major. The change does not reach it.
