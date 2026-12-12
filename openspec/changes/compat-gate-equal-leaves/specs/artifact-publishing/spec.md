# Spec Delta

## ADDED Requirements

### Requirement: Catalog publish judges a member by its values when its schema moves to another import path

When the schema that a member is typed against moves to another import path and holds the same types there, `opm catalog publish` SHALL NOT refuse the member for that move alone, nor for a rewrite of a leaf to the same value. A real narrowing in the same build SHALL still refuse as refusal 9, and the refusal SHALL name no path of an unchanged leaf. (Requirement: Catalog publish compares each beta and GA member under the additive-only rule)

#### Scenario: The same schema under another import path passes

- **WHEN** a published beta member types two leaves by a name type of a schema module, and the next build types them by the same name type of a schema module at another import path, with no other change
- **THEN** the compatibility gate compares the member and refuses nothing
- **AND** the plan is a GO

#### Scenario: A name type unified with itself passes

- **WHEN** the next build writes the name type of a leaf as that type unified with itself, with no other change
- **THEN** the compatibility gate compares the member and refuses nothing

#### Scenario: A removed option beside the path move is refused

- **WHEN** the next build moves the schema to another import path and drops an option from an option list of the member
- **THEN** publish refuses with `domain narrowed` at the path of the option list
- **AND** the refusal names no path of a leaf that is typed by the unchanged name type

#### Scenario: A tighter pattern beside the path move is refused

- **WHEN** the next build moves the schema to another import path and adds a pattern to a leaf that is typed by the name type
- **THEN** publish refuses with `domain narrowed` at the path of that leaf
- **AND** the refusal names no path of another leaf

#### Scenario: A default made concrete beside the path move is refused

- **WHEN** the next build moves the schema to another import path and declares a field `optional: bool | *true` as `optional: true`
- **THEN** publish refuses with `default removed` and `domain narrowed` at the path of that field
- **AND** the refusal names no path of a leaf that is typed by the unchanged name type
