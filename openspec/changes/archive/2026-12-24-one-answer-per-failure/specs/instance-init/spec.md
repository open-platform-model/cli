## MODIFIED Requirements

### Requirement: Init exit codes are those of module init

Exit codes SHALL be those of `opm module init`: 0 written, 2 refused, 3 registry unreachable or failing at any stage, including while the dependency closure is resolved; 4 access denied by the registry; 5 a module or version that is not published; an unexpected internal failure exits 1. Source: enhancement 0016 ("`opm instance init` mirrors `opm module init`, takes a major-free module path, and floats to the highest core-compatible major when no version is given").

#### Scenario: Registry unreachable

- **WHEN** the registry serving the module path cannot be reached
- **THEN** init exits 3 naming the module path and the registry, and writes nothing

#### Scenario: Registry unreachable while resolving dependencies

- **WHEN** the module was acquired, and the registry cannot be reached while the staged package's dependency closure is resolved
- **THEN** init exits 3 naming the registry, and nothing is left at the target path or beside it
