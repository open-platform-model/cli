## ADDED Requirements

### Requirement: Values are recorded exactly

The CLI SHALL record every whole number of the values as written. It SHALL refuse, before any write and with exit code 2, a whole number outside the range of a signed 64-bit integer, and name the field.

#### Scenario: A long identifier

- **WHEN** a value is 1234567890123456789
- **THEN** `spec.values` holds that number

#### Scenario: A number that cannot be kept

- **WHEN** a value is 18446744073709551616
- **THEN** the apply fails, names the field and writes nothing

### Requirement: A kept object carries the identity of its instance

When the record keeps an object that the render does not hold and the identity of the instance changed, the apply SHALL set the identity label of an object that is the instance's own to the new identity, with a precondition on the object read. When it cannot, it SHALL warn and record the identity the object carries as `status.previousInstanceUUID`.

#### Scenario: Two changes of the module path

- **WHEN** a claim was kept and the module path changes twice
- **THEN** the claim carries the current identity and a delete accepts it

#### Scenario: No right to patch the claim

- **WHEN** the patch is Forbidden
- **THEN** the record keeps the identity of the claim as the earlier one
