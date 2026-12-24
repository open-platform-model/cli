# Spec Delta

## MODIFIED Requirements

### Requirement: Install with `--rbac` creates the `opm-cli-user` role

`opm controller install --rbac` SHALL additionally create a ClusterRole `opm-cli-user` with full verbs on `moduleinstances`, `get/patch/update` on its status, `get/list` on `platforms`, and `get` on `transformerregistrations` and the `moduleinstances` CustomResourceDefinition. With `--user` or `--group` it SHALL also bind that subject. Without `--rbac`, no such RBAC objects are created.

#### Scenario: RBAC off by default

- **WHEN** `opm controller install --crds-only` is run
- **THEN** no `opm-cli-user` ClusterRole or ClusterRoleBinding is created

#### Scenario: Role plus binding for a user

- **WHEN** `opm controller install --crds-only --rbac --user alice` is run
- **THEN** the `opm-cli-user` ClusterRole and a ClusterRoleBinding for user `alice` are applied with field manager `opm-cli`
