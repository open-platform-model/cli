# Spec Delta

## ADDED Requirements

### Requirement: A module that lists no core at the major of the kernel fails as a validation failure with the library message

When the kernel refuses to make the synthetic instance of a module because the dependency list of the module holds no `opmodel.dev/core` at the major of the kernel, every command that renders a module SHALL fail as a validation failure and SHALL print the library's message on one error line under the header `render failed`, in place of the grouped form of the load failure. The CLI SHALL find the refusal by the type of the error.

#### Scenario: A module with no core dependency is refused with the library message

- **WHEN** a command that renders a module runs on a module directory whose dependency list holds no `opmodel.dev/core` entry
- **THEN** the command fails with the validation exit code 2, prints one error line that starts with `render failed:` and holds the library's message, which names the module path and the core package of the kernel, and prints no manifest

#### Scenario: The message names the core paths that the module lists

- **WHEN** the kernel's refusal names `opmodel.dev/core@v2` as the core path that the module lists, and its load failure carries a source position
- **THEN** the printed line holds the library's message whole, with that path, and the output holds no count of issues and no grouped block of messages and positions
