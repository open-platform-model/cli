## Why

The cli and the controller it installs are meant to share their middle version number from 1.5 on, and nothing checked it.

## What Changes

- The release-pin check refuses a pinned controller whose MAJOR.MINOR differs from that of the cli version released next.
- The controller module selection takes a `release-as` as the cli version.

SemVer: PATCH.

## User stories

- As a user, I want cli 1.5 to install controller 1.5.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-gates`: the shared middle number.

## Impact

`hack/controller-pin`, the release reference.
