## ADDED Requirements

### Requirement: A dry run does not say that it pushes

The verdict of `publish --dry-run` SHALL say that it is a dry run, which version a publish would push, and that nothing was pushed.

#### Scenario: Dry run GO

- **WHEN** a dry run passes every gate
- **THEN** the verdict reads `GO (dry run)` and says nothing was pushed
