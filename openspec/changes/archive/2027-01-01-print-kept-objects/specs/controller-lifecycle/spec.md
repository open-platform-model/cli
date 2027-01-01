## ADDED Requirements

### Requirement: Uninstall counts a marked object as kept

`opm controller uninstall` SHALL NOT delete a recorded object of the controller's instance that is marked with `opmodel.dev/keep`. It SHALL list it as `kept`, and the closing line SHALL give the number of kept objects apart from the number left behind. Without a marked object the closing line SHALL be as before.

#### Scenario: Marked object

- **WHEN** a recorded ConfigMap is marked and uninstall runs
- **THEN** the ConfigMap SHALL still exist and be listed as `kept`, and the closing line SHALL count it as kept and not as left behind

#### Scenario: Marked controller Deployment

- **WHEN** the controller's Deployment is marked and `opm controller uninstall --remove-finalizers` runs
- **THEN** the command SHALL exit 2, say that the mark holds the Deployment, and change no instance
