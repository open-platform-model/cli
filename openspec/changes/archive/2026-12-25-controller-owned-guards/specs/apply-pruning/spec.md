## ADDED Requirements

### Requirement: An instance that a ModulePackage installs gets no second owner

Before it writes, and on a dry run, `opm instance apply` and `opm module apply` SHALL look for a `ModulePackage` in the instance namespace whose `status.instanceUUID` is the identity of the render. When there is one the command SHALL exit 2 and name it. When the `ModulePackage` CRD is absent or the caller may not list packages, the apply SHALL go on.

#### Scenario: A package installs the instance

- **WHEN** a `ModulePackage` in the namespace has the identity of the render
- **THEN** the command exits 2, names the package and writes nothing

#### Scenario: Packages cannot be listed

- **WHEN** the list of packages answers Forbidden or NotFound
- **THEN** the apply goes on
