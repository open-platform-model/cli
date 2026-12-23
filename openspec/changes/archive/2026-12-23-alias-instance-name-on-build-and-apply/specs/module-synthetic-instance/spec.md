# Spec Delta

## ADDED Requirements

### Requirement: `--instance-name` is a deprecated alias of `--name` on module build and apply

On `opm module build` and `opm module apply`, `--instance-name` SHALL be accepted as a deprecated alias of `--name` with the same effect. It SHALL NOT appear in the command's help, and its use SHALL print one line that names `--name`. Passing both `--name` and `--instance-name` SHALL be a usage error, and nothing SHALL be rendered or applied.

#### Scenario: Deprecated alias names the instance

- **WHEN** `opm module build ./my-module --instance-name web` or `opm module apply ./my-module --instance-name web` is run
- **THEN** the synthesized instance SHALL be named `web`
- **AND** the command SHALL print one line saying that `--instance-name` is deprecated and naming `--name`

#### Scenario: Both spellings together are refused

- **WHEN** `opm module build` or `opm module apply` is run with both `--name a` and `--instance-name b`
- **THEN** the command SHALL fail with a usage error before the module is loaded
