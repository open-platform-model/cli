# Proposal

## Why

The controller applies an instance as a ServiceAccount, and Kubernetes gives a new ServiceAccount no rights. A move to an account without rights is found out only when the wait ends, after up to five minutes, and the message then names one right at a time.

## What Changes

- Before a move to the controller, the command asks the cluster what the account may do with each kind of object of the app. A missing right stops the move.
- The YAML that gives the missing rights goes to standard output, and nothing else does. It binds the ClusterRole `edit` in the namespace and adds what that role lacks for this app. After `kubectl apply` of it the same command succeeds.
- The rights include what the roles of the app grant, because Kubernetes lets nobody grant a right that they do not hold.
- An account that does not exist stops the move, and the YAML then holds it too.
- Without an account the command says as whom the controller will work, checks that one, and recommends an account for the app.
- Who may not ask about the rights of an account gets a warning, and the move goes on.

The command itself never grants a right.

SemVer: MINOR, as a part of the new command `opm instance handoff`, which is not released yet.

## User stories

- As an operator, I want to know before the move which rights the account lacks, so that my app is never with a controller that cannot change it.
- As an operator without the right to grant rights, I want a file that I can hand to whoever has it.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `instance-handoff`: the check of the rights before a move to the controller, and the YAML that gives them.

## Impact

`internal/workflow/handoff`, `internal/kubernetes` (the questions to the cluster and the rules of a role), `internal/inventory` (the account of the controller). Command: `opm instance handoff`.
