# Spec Delta

## ADDED Requirements

### Requirement: A user who may not read CustomResourceDefinitions passes the CRD gates from the OpenAPI document

When reading the `moduleinstances.opmodel.dev` CustomResourceDefinition is forbidden, the CRD-presence and field-floor gates SHALL be judged from the OpenAPI document of the API server, which every signed-in user can read. When that document cannot be read either, the gates SHALL be skipped with a debug line. A gate read that the API server denies SHALL exit 4.

#### Scenario: Namespace user applies

- **WHEN** a user who may not read CustomResourceDefinitions runs `opm instance apply` against a current CRD
- **THEN** the apply SHALL proceed

#### Scenario: Namespace user sees the missing CRD

- **WHEN** reading the CustomResourceDefinition is forbidden and the API server does not serve `opmodel.dev/v1alpha1`
- **THEN** apply SHALL fail with the install hint before any resource is applied
