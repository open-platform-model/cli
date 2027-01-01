# Proposal

## Why

`opmodel.dev/keep` keeps an object when its instance is deleted. The files of an instance can set it beside the settings of the module. The controller never sees such a mark: the user thinks that the database is safe, and a delete removes it. Today `opm instance apply` of an instance of the controller only warns of it.

The move of an instance also has to treat a marked object as the released controller does. It leaves a mark that somebody set by hand, and it does not delete a marked object that the module no longer has.

## What Changes

- `opm instance apply` of an instance of the controller, and its dry run, apply nothing and exit 2 when only the files set a keeping mark on an object that nobody marked by hand. The output says where to put the mark.
- When somebody marked the object by hand, the mark in the files is a warning like every other field of the files.
- The move to the controller is not refused for a mark of the files that somebody also set by hand, and shows no difference for a mark set by hand where the module has another value.
- A tracked object that is marked and that the module no longer has is no difference any more. The move names it, because nobody tracks it afterwards, and does not wait for the controller to take it over.

A mark that the module itself sets is applied as before. No flag changes.

SemVer: PATCH by itself. It is a part of the move of an instance, which is MINOR.

## User stories

- As somebody who marks a database in the files of an app of the controller, I want to hear before anything changes that the mark would not arrive.
- As somebody who marked an object with `kubectl`, I want to move its app without losing the mark.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `inventory-ownership`: an apply of an instance of the controller can refuse.
- `instance-handoff`: what the checks and the wait of a move make of a marked object.

## Impact

`internal/workflow/apply`, `internal/workflow/handoff`, `internal/kubernetes`. It uses `fieldowner.KeepSetByHand` and `ownership.MarkedKeep` of the library.
