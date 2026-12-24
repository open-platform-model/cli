## Why

`config init` and `config vet` work on the default file when another one is named, so `init --force` can overwrite the wrong file and `vet` can pass a file it never read. A typo in a subcommand exits 0. `module build` and `vet` ignore the configured namespace. A terminal that does not answer a color query delays every command by ten seconds. A `null` in the Docker config crashes `registry login`.

## What Changes

- `config init` and `config vet` honour `--config` and `OPM_CONFIG`.
- An unknown subcommand under any command group exits 1 and names the nearest one. A group alone prints its help.
- `module build`, `vet` and `apply` take `kubernetes.namespace` of the config file, and apply refuses to make a second copy of an app that runs in `default`.
- A command that takes no argument refuses one.
- The terminal is not asked for its colors.
- A `null` credential file or `auths` map counts as empty.

SemVer: MINOR.

## User stories

- As a user, I want the file I name to be the file the command works on, so that nothing else is changed.
- As a script author, I want a mistyped command to fail, so that my pipeline does not pass by mistake.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `config-commands`: init writes the resolved config file.
- `cmd-structure`: unknown subcommands fail.
- `module-synthetic-instance`: the namespace comes from the config file.
- `log-output-style`: no terminal query.
- `registry-login`: a null map is empty.

## Impact

`internal/cmd`, `internal/output`, `internal/dockercfg`.
