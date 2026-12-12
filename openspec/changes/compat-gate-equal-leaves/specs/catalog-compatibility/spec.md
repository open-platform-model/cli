# Spec Delta

## ADDED Requirements

### Requirement: A leaf that holds the same plain scalar value on both sides reports nothing

A leaf whose emitted syntax differs between the two sides SHALL report nothing when both sides hold the same plain scalar value: a value with no default, that is no error, with no struct and no list in its kind, and equal on both sides by CUE's value equality. The same operands of a constraint in another order are not equal for that equality, and such a leaf SHALL keep the verdict of the forward subsumption. (Requirement: `Check` is a field-wise walk)

#### Scenario: A name type unified with itself is silent

- **WHEN** a field is typed by a definition that holds a pattern and two length validators (`=~"^[a-z]([a-z0-9-]*[a-z0-9])?$" & strings.MinRunes(1) & strings.MaxRunes(63)`), and the new definition types it by that definition unified with itself
- **THEN** `Check` reports no violation at that path

#### Scenario: A length bound written twice is silent

- **WHEN** the new definition repeats a length validator that the prior definition of the field holds once
- **THEN** `Check` reports no violation at that path

#### Scenario: The same operands in another order keep their verdict

- **WHEN** the new definition of a field holds the operands of the prior constraint in another order
- **THEN** `Check` still reports `domain narrowed` at that path, as it did before this rule

### Requirement: The equal-value rule applies to no leaf with a default, an error, a struct or a list

The equal-value rule SHALL NOT apply to a leaf where either side has a default, is an error, or has a struct or a list in its kind. An expression that is not yet complete counts as an error. Such a leaf SHALL keep the verdict of the forward subsumption and of the default rule, because CUE's value equality is blind in these cases. (Requirement: A leaf that holds the same plain scalar value on both sides reports nothing)

#### Scenario: A defaulted option list that loses an option is still reported

- **WHEN** a field declared `t: *"a" | "b" | "c"` is declared `t: *"a" | "b"` in the new definition
- **THEN** `Check` still reports `domain narrowed` at `t`
- **AND** declaring `t: string | *"a"` as `t: *"a" | "b"` still reports `domain narrowed` at `t`
- **AND** declaring `r: int | *1` as `r: (int & >0) | *1` still reports `domain narrowed` at `r`

#### Scenario: A default made concrete is still reported

- **WHEN** a field declared `o: bool | *true` is declared `o: true` in the new definition
- **THEN** `Check` still reports `default removed` and `domain narrowed` at `o`

#### Scenario: A changed expression that is not yet complete is still reported

- **WHEN** a field is computed from a sibling that is not yet concrete, and the new definition changes the expression (`r: "\(a):x"` to `r: "\(a)-x"`, or `r: a + 1` to `r: a + 2`)
- **THEN** `Check` still reports `domain narrowed` at `r`

#### Scenario: A type narrowed inside a branch of a struct disjunction is still reported

- **WHEN** a field declared `s: {[string]: string} | int` is declared `s: {[string]: int} | int` in the new definition
- **THEN** `Check` still reports `domain narrowed` at `s`
- **AND** declaring `s: {a?: string} | int` as `s: {a?: int} | int` still reports `domain narrowed` at `s`

#### Scenario: A real narrowing of a plain scalar is still reported

- **WHEN** the new definition of a field adds a second pattern to a string constraint, lowers a length bound (`strings.MaxRunes(63)` to `strings.MaxRunes(40)`), or drops an option from an option list with no default
- **THEN** `Check` still reports `domain narrowed` at that path

#### Scenario: A defaulted leaf rewritten to the same value keeps its verdict

- **WHEN** a field declared `n: *"a" | #T`, where `#T` holds length validators, is declared `n: *"a" | (#T & #T)` in the new definition
- **THEN** `Check` still reports `domain narrowed` at `n`, as it did before this rule
