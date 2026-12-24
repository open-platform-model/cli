## Why

The CLI and the controller must agree on who uses a provider. Two cases differed: a user that is a provider itself and whose own delete the controller holds still runs, and a registration that the controller refuses now serves nobody.

## What Changes

- A user that is being deleted counts while the controller holds its delete for its own users.
- A registration counts only while the controller accepts it.

SemVer: patch, part of the unreleased refusal to delete a provider in use.

## User stories

- As a user, I want the CLI and the controller to refuse the same deletes, so that the answer does not depend on the tool.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `provider-registration`: who counts as a user of a provider.

## Impact

`internal/workflow/apply`.
