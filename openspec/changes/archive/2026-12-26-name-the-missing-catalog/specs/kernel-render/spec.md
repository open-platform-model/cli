## ADDED Requirements

### Requirement: A missing catalog major is named in a refused render

When a render is refused for unresolved demands or unmatched components, and the module or instance package depends on a catalog path with a major that the platform's registry does not have, the CLI SHALL print one hint that names that path. For a cluster Platform the hint SHALL give the `kubectl patch` command with the pinned version, and SHALL say that catalog 5 needs controller 1.5.0 or newer. The facts SHALL come from the dependencies and the registry, never from the error text.

#### Scenario: A catalog 5 module on a platform of catalog 4

- **WHEN** `opm module build` or `vet` renders a module of catalog 5 on a platform directory that has catalog 4 only
- **THEN** one hint names `opmodel.dev/catalogs/opm@v5`

#### Scenario: The platform has the major

- **WHEN** the platform has every catalog major that the module depends on
- **THEN** no such hint is printed
