# Decisions

The context tool printed this file from the log. Do not edit it: the next print writes it again.

## Least confident

### What does the diff do when the ModuleInstance cannot be read (for example Forbidden)?

> Warn and render as the cli

**Doubt:** The owner could prefer that the diff refuse, as the apply does on an unreadable record.

### Where does the owner read live?

> A function in internal/cmd/instance/diff.go using inventory.GetRecord and inventory.ResolveOwnership

**Doubt:** A later caller, such as a dry-run preview, could want the same function in internal/workflow.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| What does opm instance diff show for the managed-by label on an instance that the controller owns? | Read the ModuleInstance first and render with the controller's runtime name | owner |
| What does the diff do when the ModuleInstance cannot be read (for example Forbidden)? | Warn and render as the cli | agent |
| Which commands change? | Only opm instance diff | agent |

### What does opm instance diff show for the managed-by label on an instance that the controller owns?

> Read the ModuleInstance first and render with the controller's runtime name

**Why:** 

**Not chosen:**

- Leave the managed-by label out of the comparison: A real managed-by change is hidden too

---

### What does the diff do when the ModuleInstance cannot be read (for example Forbidden)?

> Warn and render as the cli

**Why:** The diff keeps its exit codes and today's behaviour for such a user, and the warning says why the managed-by line may be wrong; orphan detection already treats an unreadable record as a warning.

**Not chosen:**

- Fail the diff with the class of the read error: A user with no read right on ModuleInstance loses the diff they have today

---

### Which commands change?

> Only opm instance diff

**Why:** Only the diff compares with the cluster; build and vet need no cluster, and apply on a controller-owned instance applies no rendered object.

**Not chosen:**

- Every render command reads the owner: build and vet render offline and need no cluster

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| opm instance diff renders a controller-owned instance with the controller runtime name | public-contract | Users read the diff to decide whether to run the apply, so a false line in it misleads them. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Where is the runtime name picked? | A chooser option on the instance-file render, called after the acquire and before the platform resolution | agent |
| Seam of the render chooser | FromInstanceFile with an offline fixture and a chooser stub, asserting the managed-by label of the rendered objects | agent |
| Seam of the owner read of the diff | The diff's runtime-name function against the fake dynamic client with a ModuleInstance object | agent |

### Where is the runtime name picked?

> A chooser option on the instance-file render, called after the acquire and before the platform resolution

**Why:** The instance name and namespace are known after the acquire, so one render with the right name is enough, and the kernel keeps stamping the label.

**Not chosen:**

- Rewrite the managed-by label on the rendered objects in the diff: A label edit in the cli breaks the rule that structure belongs to the library
- Render twice: Two renders cost time and the first is thrown away

---

### Seam of the render chooser

> FromInstanceFile with an offline fixture and a chooser stub, asserting the managed-by label of the rendered objects

**Why:** The existing skip tests render offline fixtures through FromInstanceFile, so the test proves the label end to end with no cluster.

**Not chosen:**

- newRenderInput only: Misses the wiring from the option to the kernel

---

### Seam of the owner read of the diff

> The diff's runtime-name function against the fake dynamic client with a ModuleInstance object

**Why:** The command tests of the instance package already use a fake dynamic client with ModuleInstance objects.

**Not chosen:**

- A kind cluster e2e: Slow, and the e2e suite needs the embedded controller

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| Form of the chooser | InstanceFileOpts.RuntimeName func(ctx, name, namespace) (string, error); nil keeps opm-cli | agent |
| Where does the owner read live? | A function in internal/cmd/instance/diff.go using inventory.GetRecord and inventory.ResolveOwnership | agent |
| Values of the runtime name | opmlabels.ManagedByController and opmlabels.ManagedByCLI from the library | rule |

### Form of the chooser

> InstanceFileOpts.RuntimeName func(ctx, name, namespace) (string, error); nil keeps opm-cli

**Why:** Every other caller passes nothing and keeps today's behaviour; an error from the chooser fails the render as a general error.

**Not chosen:**

- A plain string field: The diff cannot know the name before the render

---

### Where does the owner read live?

> A function in internal/cmd/instance/diff.go using inventory.GetRecord and inventory.ResolveOwnership

**Why:** The repo guide prefers updating an existing package; ResolveOwnership is the single branch point of ownership.

**Not chosen:**

- A new package: One caller does not justify a package

---

### Values of the runtime name

> opmlabels.ManagedByController and opmlabels.ManagedByCLI from the library

**Why:** The repo guide says labels come from the library package opm/k8s/labels.

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut? | Two slices: the render chooser, then the owner read of the diff | agent |

### How is the change cut?

> Two slices: the render chooser, then the owner read of the diff

**Why:** Each slice merges green alone: the first adds an unused option with nil keeping opm-cli, the second wires the diff.

**Not chosen:**

- One slice: The render option and the command wiring are two seams
