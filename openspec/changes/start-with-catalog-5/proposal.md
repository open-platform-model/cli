## Why

Catalog 5.0.0 is out. New clusters get catalog 4 and catalog 5, and new modules use catalog 5. Existing clusters and modules stay as they are.

## What Changes

- `opm controller install` seeds a new cluster Platform with the newest release of catalog 4 and of catalog 5. A major with no release in the registry is left out with a warning. Catalog 5 is also left out when the controller to install is older than 1.5.
- `--catalog-prerelease` takes the newest prerelease of each major.
- The official templates move to module major 2 (version 2.0.0) on catalog 5, and `opm module init` resolves that major. The templates of major 1 stay published.
- The cascade moves the pins of each catalog major within that major.

SemVer: MINOR.

## User stories

- As a user with a new cluster, I want modules of catalog 4 and of catalog 5 to render.
- As a module author, I want `opm module init` to give me a module on catalog 5.
- As a user of an older `opm`, I want `opm module init` to keep giving me a module that my cluster renders.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `controller-lifecycle`: the seed holds two catalog majors.
- `platform-resolution`: the seed subscribes to each major that resolves.
- `template-modules`: the templates are of major 2, on catalog 5.
- `deps-cascade`: two catalog lanes.

## Impact

`internal/platform`, `internal/cmd/controller`, `internal/scaffold`, `templates/`, `.tasks/cascade/`. The `.github` mirror of the cascade files must change with them.
