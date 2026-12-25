## ADDED Requirements

### Requirement: Uninstall says what stays

A successful `opm controller uninstall` SHALL say that the CustomResourceDefinitions, the Platform and the instances stay, that their status no longer changes, and how to list them.

#### Scenario: After uninstall

- **WHEN** the uninstall succeeds
- **THEN** the output names the Platform and `kubectl get platform,moduleinstance -A`
