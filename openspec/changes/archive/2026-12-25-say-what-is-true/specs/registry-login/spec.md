## ADDED Requirements

### Requirement: Login uses the configured credential helper

When the docker config names a credential helper for the host, `opm registry login` SHALL store the credential with the `store` call of that helper, under a time limit. It SHALL read the credential back as later commands do before it reports success. It SHALL remove an entry of `auths` for the host that holds only a plain `auth` value, and only after the read succeeded. No message SHALL hold the secret.

#### Scenario: A credential store

- **WHEN** the config has `credsStore`
- **THEN** the helper holds the credential and no plain copy stays

#### Scenario: A helper that does not work

- **WHEN** the helper is missing, fails, does not answer or does not return the credential
- **THEN** the command fails and reports no success
