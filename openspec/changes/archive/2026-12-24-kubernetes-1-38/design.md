## Context

kind has published no `kindest/node` image for Kubernetes 1.38.0. `kind build node-image v1.38.0` of kind v0.33.0 builds one from the official release files.

## Goals / Non-Goals

**Goals:** the same cluster tests on 1.37 and 1.38; the required checks keep their names.

**Non-Goals:** making the 1.38 checks required; moving the `library` pin.

## Decisions

- A matrix in each cluster job, with a suffix in the job name that is empty on 1.37. The required check `E2E (kind, embedded operator)` keeps its name, and the steps are not copied into a second job. `fail-fast` is off.
- `Taskfile.yml` is the one place that pins the second version. `task cluster:create:next` builds the image and creates the cluster. The check names carry the minor version as a label.
- golangci-lint v2.14.0 is the first release that loads the standard library of Go 1.27.5. It has no `--schema` flag and verifies against its embedded schema, offline.
- goconst of that release counts strings in composite literals. The configuration leaves them out, as before, and no code gains constants for it.

## Risks / Trade-offs

- [The built image is not pinned by digest] -> it runs only in a throwaway CI cluster; switch to the published image when kind ships it.
- [Each run builds the image] -> a minute or two more for the 1.38 run.
