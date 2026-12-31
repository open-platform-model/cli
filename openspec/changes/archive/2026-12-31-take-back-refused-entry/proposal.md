# Proposal

## Why

After a port was changed with `kubectl edit` or by `kubectl rollout undo`, every later `opm instance apply` with another port is refused: `spec.ports[1].name: Duplicate value: "http"`. `kubectl` still owns the old list entry, so the apply cannot remove it, and two ports of one name are not allowed. The same happens in the first apply after the controller handed the instance back to the CLI. The only way out is to set each new port with `kubectl` first, and nothing says so.

## What Changes

- When Kubernetes refuses an object because of a list entry that `kubectl` or the controller owns, the apply takes over that entry and goes through. It names each field and the program it took it from.
- It takes only the entry that is in the way. Everything else that was changed by hand stays.
- When another program owns the entry, the apply is refused as before, and the output also names that program and the field.
- An apply that Kubernetes accepts sends the same requests as before.

Not covered: `--dry-run` and `opm instance diff` still report the refusal, and `opm controller install` applies its objects as before.

SemVer: PATCH. No command, flag or exit code is new.

## User stories

- As an operator who changed a port with `kubectl` in an emergency, I want the next apply to go through, so that I can change the port with OPM again.
- As an operator, I want to see what the apply took back and from whom, so that I notice when a change by hand goes away.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `apply-preflight-gates`: a refusal that a takeover of the entry answers no longer stops the apply.

## Impact

`internal/kubernetes`, `internal/workflow/apply`. Commands: `opm instance apply` and `opm module apply`. The library pin moves to a version with `fieldowner.TakeOverRefused`.
