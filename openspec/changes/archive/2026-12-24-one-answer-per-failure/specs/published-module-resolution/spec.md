## ADDED Requirements

### Requirement: An exact pin names a published tag, development builds included, and a pin the registry does not hold is not found

An exact pin SHALL name a published tag, development builds included; a pin the registry does not hold SHALL be refused with exit code 5 naming the module path, the missing version and the registry consulted. (Requirement: `--version` accepts exactly the forms `vN` and `X.Y.Z` or `X.Y.Z-<prerelease>` and any other value is refused with exit code 5)

**Source**: enhancement 0016 ("`opm instance init` mirrors `opm module init`, takes a major-free module path, and floats to the highest core-compatible major when no version is given").

#### Scenario: Exact pin

- **WHEN** the selector is `1.0.3` and the registry holds that tag
- **THEN** `1.0.3` is selected even though `1.0.4` exists

## REMOVED Requirements

### Requirement: An exact pin names a published tag, development builds included, and a pin the registry does not hold is refused with exit code 2

**Reason**: A version that is not published is not found, exit 5, in every command.

**Migration**: see the requirement that replaces it and the upgrade note.
