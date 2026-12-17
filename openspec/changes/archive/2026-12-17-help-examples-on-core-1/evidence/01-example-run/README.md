# Run: the version examples of the help, with the released cli

Run on 2026-12-17 with the released `opm` 1.0.0-beta.18 (the linux amd64 archive of the release,
checked against its `checksums.txt`), with a new empty home folder, no cluster, and the registry
mapping `OPM_REGISTRY='opmodel.dev=ghcr.io/open-platform-model,registry.cue.works'`. Nothing was
published. The commands are the examples of the help, with the release that the help names today
(`1.0.4`) and the release that this change names (`1.1.0`).

## What ran, and what it printed

1. `opm module build opmodel.dev/modules/web_app --version 1.0.4`: exit 2, no manifest.

   ```text
   INFO Resolved opmodel.dev/modules/web_app -> v1 1.0.4 (pinned)
   INFO Building synthetic instance "web-app-debug" for module "web_app"
   ERRO render failed: module opmodel.dev/modules/web_app@v1 lists no opmodel.dev/core@v1 in its dependencies (it lists opmodel.dev/core@v2), and the kernel makes an instance on opmodel.dev/core@v1: pin a release of a catalog that is built on opmodel.dev/core@v1, or add opmodel.dev/core@v1 to the dependencies of the module: ...
   ```

2. `opm module build opmodel.dev/modules/web_app --version 1.1.0`: exit 0. Standard output holds
   two objects, a Service and a Deployment. Standard error starts with
   `INFO Resolved opmodel.dev/modules/web_app -> v1 1.1.0 (pinned)`.
3. `opm instance init web opmodel.dev/modules/web_app --version 1.0.4 -n demo --dir <dir>`:
   exit 0. The package pins `opmodel.dev/core@v2` at `v2.0.0-alpha.9` and the module at `v1.0.4`.
   `opm instance vet <dir>/instance.cue` on it: exit 1; the platform of the package cannot be
   built.
4. `opm instance init web opmodel.dev/modules/web_app --version 1.1.0 -n demo --dir <dir>`:
   exit 0. The package pins `opmodel.dev/core@v1` at `v1.2.0` and the module at `v1.1.0`.
   `opm instance vet <dir>/instance.cue` on it: exit 0.
5. `opm module build opmodel.dev/modules/web_app --version v1.0.4` (a malformed value): exit 2,
   before any registry access.

   ```text
   ERRO refused error="instance validation failed: --version \"v1.0.4\" must be vN (float) or X.Y.Z (pin), e.g. v1 or 1.0.4"
   ```

## The stale lines in the help of 1.0.0-beta.18

- `opm module build --help`: "--version 1.0.4 pins that release", and the example
  `opm module build opmodel.dev/modules/web_app --version 1.0.4 -f values.cue`.
- `opm module apply --help`: "(v1: newest in major 1; 1.0.4: that release; ...)". Its example
  uses `--version v1` and names no release.
- `opm instance init --help`: the example
  `opm instance init web opmodel.dev/modules/web_app --version 1.0.4 -n demo --dir deploy/web`.

## What it settles

- A reader who copies an example with `--version 1.0.4` gets a refused build, or an instance
  package that does not pass `opm instance vet`.
- `1.1.0` is a release of `opmodel.dev/modules/web_app` that this cli builds: it is built on
  `opmodel.dev/core@v1`.

## Not covered

- `opm module apply` was not run: it needs a cluster. It resolves the module as `module build`
  does, before the cluster is contacted.
- No later release of the cli or of the module was tried.
