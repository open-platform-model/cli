## MODIFIED Requirements

### Requirement: Init writes exactly three files forming a standalone CUE module

`opm instance init` SHALL write exactly three files into the target directory, forming a standalone CUE module whose package evaluates to a `#ModuleInstance`. Every line derives from the acquired module; nothing is copied from a template the user did not name. Source: enhancement 0016 ("A new CLI command scaffolds an on-disk instance package from a published module reference").

#### Scenario: Package for a published module

- **WHEN** the user runs `opm instance init cert-manager opmodel.dev/modules/cert_manager --namespace cert-manager` and the newest release of the highest core-compatible major is `2.0.1` in major v2
- **THEN** `cert-manager/cue.mod/module.cue` declares module `instance.local/cert-manager@v0`, pins `opmodel.dev/modules/cert_manager@v2` at `v2.0.1` and `opmodel.dev/core@v1` at the version cert_manager 2.0.1 declares, and lists the rest of the closure
- **AND** `cert-manager/instance.cue` embeds `core.#ModuleInstance` with name `cert-manager`, namespace `cert-manager`, and `#module` set to the imported cert_manager package

#### Scenario: Builds with no step in between

- **WHEN** init has written a package whose values satisfy the module's `#config`
- **THEN** `opm instance build <dir>/instance.cue` and `opm instance vet <dir>/instance.cue` both succeed without any other command in between, and the package loads from CUE's module cache when the registry is unreachable. Source: enhancement 0016 ("A new CLI command scaffolds an on-disk instance package from a published module reference" and "The generated module file pins the module exactly, carries core at the module's major, and names a local placeholder module path")
