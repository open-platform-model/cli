# Design

## Context

The list of an instance says from which version somebody went back. The library recognizes that version.

## Goals / Non-Goals

**Goals:** the broken version returns only when somebody wants it.

**Non-Goals:** a stop for somebody who writes the ModuleInstance without the CLI.

## Research & Decisions

### Every time, or the first time only

**Decision**: every time, until the files change or the flag is given. **Rationale**: a job applies the same files each night, and nobody reads what it said the first time.

### Where the check stands

**Decision**: after the record is read and before any other question to the cluster, for an instance of either owner, and in a dry run too. **Rationale**: nothing has been written then, and a dry run shows the refusal of the real run and its exit code.

### What is not stopped

**Decision**: `opm instance rollback` itself. Whoever names a version there wants it.

## Commands

| Flag | Type, default | Meaning |
| --- | --- | --- |
| `--allow-rolled-back` | bool, `false` | apply a version again that somebody went back from |

```text
$ opm instance apply instance.cue
this is revision 4 of instance "shop", and somebody went back from it on 2026-12-29 14:15
Change the files, or repeat the command with --allow-rolled-back
The values that run now: opm instance history shop -n shop --revision 5 -o yaml
Nothing was changed
```

## Risks / Trade-offs

- [The fault was somewhere else and is repaired, and the same version is right again] -> one more command with the flag, which the message names.
