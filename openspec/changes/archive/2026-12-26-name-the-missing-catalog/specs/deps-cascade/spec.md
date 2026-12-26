## ADDED Requirements

### Requirement: A file that pins both catalog majors moves both

`task -x deps:cascade` SHALL plan each catalog major that a file of the set pins, each within itself, and the file's core SHALL follow the highest core those catalogs pin.

#### Scenario: A hold holds both majors of a file

- **WHEN** a file pins catalog 4 and catalog 5, and a hold on core is below what the newer catalogs pin
- **THEN** both catalogs are held, each with a warning
