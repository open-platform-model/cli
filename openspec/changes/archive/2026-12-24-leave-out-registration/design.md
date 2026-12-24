## Context

A CLI apply in CLI-executor mode sends every rendered object and records it in the inventory. The controller activates a registration only when the instance that rendered it is not owned by the CLI.

## Goals / Non-Goals

Goals: install a provider's software with the CLI, say plainly that it is not registered, and do not upgrade a provider that serves.

Non-goals: registering a provider, handing an instance to the controller, and any change to `build`, `vet` or an instance that the controller owns.

## Decisions

**Leave the registration out once, at the start of the apply.** `apply.Execute` takes every `TransformerRegistration` of the group `opmodel.dev` out of the rendered set after it resolved ownership. The inventory, the inventory digest, the stale set, the ownership guard, the summaries and `--wait` then see one set and cannot disagree. A recorded registration is in no current entry, so the normal prune removes it, and `--no-prune` keeps it as it keeps others.

**The render stays whole where it describes the render.** `lastAppliedRenderDigest` is the digest of the render that the controller computes too, so it covers the registration. A later handover still applies everything, because the inventory digest of the controller holds the registration and the recorded one does not. The duplicate identity refusal is part of the render and is unchanged. The empty render guard asks about the render, so a render that holds only a registration needs no `--force`.

**One GET for the refusal.** The check reads the registration `<namespace>.<name>` only when the render or the recorded inventory holds a registration. It serves when `status.active` is true and it is not released: a deleted registration that the finalizer holds still serves. The check is the last gate, before the first write, and also runs on a dry run.

**A forbidden read warns and goes on.** The registration is cluster-scoped. A user who only has rights in a namespace could not read it, and could then install no provider software at all. A serving registration beside a CLI-owned instance is rare: the controller does not activate one. The warning names the missing right. Every other read error fails the apply, because the CLI cannot tell whether the provider serves.

**The notice comes after the check.** A refused apply prints only the refusal, so that it never says that software is installed when nothing is.

**Diff leaves out what apply leaves out.** `opm instance diff` of a CLI-owned instance, or of one with no record, drops the registration from the render. A recorded registration that does not serve shows as orphaned, which is what the next apply does with it. A serving one is not shown as orphaned, because the next apply refuses instead.

## Risks / Trade-offs

- A script that applies a provider with the CLI still exits 0 and now only warns. → The upgrade note says so.
