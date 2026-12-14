# Spec Delta

## MODIFIED Requirements

### Requirement: The CLI exports a render's compiled objects once

The CLI SHALL convert a render's compiled objects with the library's `opm/k8s/object`: it SHALL pass the kernel's compiled objects, as the render result holds them, to exactly one `object.Export` call per render, and SHALL NOT wrap or copy them in a type of its own.

#### Scenario: The digest and the apply objects come from one export

- **WHEN** `opm instance apply` or `opm module apply` renders a module
- **THEN** the render digest and the objects passed to apply both come from one `object.Export` over the render's compiled objects

#### Scenario: The export takes the compiled objects of the render result

- **WHEN** the CLI converts a render result
- **THEN** it SHALL pass the result's compiled objects to `object.Export` in render order, with no wrapper between them

### Requirement: The applied objects and the render digest come from the same exported set

The objects the CLI applies SHALL be the exported objects, in render order, and the render digest SHALL be the library's `opm/k8s/inventory.RenderDigest` of the same exported set, so no compiled object is read twice and the CLI keeps no render digest algorithm of its own (enhancement 0012, "Labels are stamped by the CUE render; the shared render digest ignores the runtime-name label value").
(Requirement: The CLI exports a render's compiled objects once)

#### Scenario: The render digest is the library's

- **WHEN** the CLI digests an exported object set
- **THEN** the digest equals `inventory.RenderDigest` of that set

## REMOVED Requirements

### Requirement: An export failure exits with the general error code and names the failing resource

**Reason**: The library's export error no longer holds a resource. It holds the component and the transformer of the object that failed.

**Migration**: The requirement "An export failure exits with the general error code and names the component and the transformer" replaces it. The exit code does not change.

## ADDED Requirements

### Requirement: An export failure exits with the general error code and names the component and the transformer

An export failure SHALL exit with the general error code. Its message SHALL hold the words `converting rendered resources` and the library's export error, which names the place of the object in the render, its component and its transformer.
(Requirement: The CLI exports a render's compiled objects once)

#### Scenario: A failed export names the component and the transformer

- **WHEN** the export of a render's compiled objects fails
- **THEN** the CLI SHALL exit with the general error code
- **AND** the message SHALL name the component and the transformer of the object that failed
