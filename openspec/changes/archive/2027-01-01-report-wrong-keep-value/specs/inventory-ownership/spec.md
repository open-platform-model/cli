## ADDED Requirements

### Requirement: A thin-editor apply reports the wrong keep values of the module

An apply of a controller-managed instance, and its dry run, SHALL warn once for each rendered object whose `opmodel.dev/keep` annotation has a value other than `true` and `false`. It SHALL NOT read the live objects for it: the controller reports a value that was set by hand. The warning SHALL say what the controller in the cluster does with such an object, and SHALL NOT stop the apply.

#### Scenario: The module sets a wrong value

- **WHEN** a rendered Secret of a controller-managed instance carries `opmodel.dev/keep: "ture"`
- **THEN** the apply and its dry run warn with the object and the value, and the spec is written as without it
