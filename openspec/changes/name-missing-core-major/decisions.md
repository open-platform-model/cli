# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### What does the cli print when a module lists no core at the major of the kernel?

> The kernel's whole message on the one error line, under the header 'render failed'

**Doubt:** The line is long and ends with the load failure, which names a file inside a staged copy of the module that the user never wrote; a shorter line needs an accessor from the library.

### Does the cli add a hint of its own beside the kernel's message?

> No hint: the kernel's message is the whole print

**Doubt:** A user who renders a published module of another author can follow neither of the two actions that the kernel's message names, and may need the hint after all.

### Do the instance commands get a plain message for an instance package on another core major in this change?

> No: it stays out, and the session reports it as a lead for the library

**Doubt:** A user who follows the cli's own first steps on a module of the core 2 line meets the instance commands next, and their failure stays without a cause until the library names it.

### The cli reads the core major of a published release from an unordered list. Is that fixed in this change?

> No: an issue in the cli repo now, and its own small change before 1.0.0

**Doubt:** The owner may want the unordered read fixed in this change, to spare a second round and a second beta before 1.0.0.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| The cli hides the cause when a module is still on another core major. Is it fixed now? | Yes, one cli change and a beta | owner |
| What does the cli print when a module lists no core at the major of the kernel? | The kernel's whole message on the one error line, under the header 'render failed' | agent |
| Which commands print the message? | Every command that renders a module, through the one function that prints a failed module render | agent |
| Does the exit code of the refused render change? | No, it stays 2, the code of a validation failure | rule |
| Does the cli add a hint of its own beside the kernel's message? | No hint: the kernel's message is the whole print | agent |
| Is the change breaking? | No: a fix, with no breaking mark | rule |
| Do the instance commands get a plain message for an instance package on another core major in this change? | No: it stays out, and the session reports it as a lead for the library | agent |
| Does this change correct the example '--version 1.0.4' of web_app in the help and the README? | No: it stays out until web_app 1.1.0 is released | agent |
| The cli reads the core major of a published release from an unordered list. Is that fixed in this change? | No: an issue in the cli repo now, and its own small change before 1.0.0 | agent |

### The cli hides the cause when a module is still on another core major. Is it fixed now?

> Yes, one cli change and a beta

**Why:** recommendation: Every user of a module of the core 2 line meets the hidden cause.

**Not chosen:**

- No, an issue for later: The cause stays hidden while the fleets move

---

### What does the cli print when a module lists no core at the major of the kernel?

> The kernel's whole message on the one error line, under the header 'render failed'

**Why:** The type alone decides the print, and the cli reads no error text. The skew refusal and the older-core refusal of the library print the same way.

**Not chosen:**

- The kernel's message cut before the load failure, with the load failure as details below it: The cut reads the text of an error, and the repo allows that in three listed cases only, none of them a resolution failure
- Words of the cli, made from the fields of the error: The cli and the controller would name one fault in different words, and the cli would hold a copy of the library's wording

---

### Which commands print the message?

> Every command that renders a module, through the one function that prints a failed module render

**Why:** One place prints every failure of a module render, so one case there reaches all four commands.

**Not chosen:**

- Module vet and module build only, each in its own command file: Two places to keep in step, and module apply and controller install would still hide the cause

---

### Does the exit code of the refused render change?

> No, it stays 2, the code of a validation failure

**Why:** The spec of module vet gives a render refusal the exit code 2, and the fault is in the module, not in the registry or the cluster.

---

### Does the cli add a hint of its own beside the kernel's message?

> No hint: the kernel's message is the whole print

**Why:** The owner asked for the kernel's plain message. The message names both core majors, which is the fact that the user of a published module needs.

**Not chosen:**

- A hint for a published module: use a release of the module that is built on this core major, or an opm of the core line the module needs: A second text to keep true beside the library's, for a case that the message already explains: it says which core the module lists and which core the kernel uses

---

### Is the change breaking?

> No: a fix, with no breaking mark

**Why:** The constitution counts a breaking command, flag or behaviour change as a break, and a bug fix as a patch. The command, its flags and its exit code stay; only the text of one failure changes, and no rule of the repo freezes an error text.

---

### Do the instance commands get a plain message for an instance package on another core major in this change?

> No: it stays out, and the session reports it as a lead for the library

**Why:** The cli calls the kernel and nothing else: a cause that the library does not name is a gap of the library, to fix there.

**Not chosen:**

- Yes: the cli reads the failure and names the core major: The cli would decide from the text of an error, which the repo refuses, and it would hold kernel logic that belongs to the library

---

### Does this change correct the example '--version 1.0.4' of web_app in the help and the README?

> No: it stays out until web_app 1.1.0 is released

**Why:** An example must name a release that exists and that this cli can render.

**Not chosen:**

- Yes, with the new version: The new value does not exist yet: web_app 1.1.0 is released in a later step of the same stage

---

### The cli reads the core major of a published release from an unordered list. Is that fixed in this change?

> No: an issue in the cli repo now, and its own small change before 1.0.0

**Why:** An assumption: the owner has not answered this. The owner asked for one change that names the hidden cause; the read is a second fault with its own rule to settle, and no module of the fleets meets it after a full move.

**Not chosen:**

- Yes: a second slice of this change: It is another behaviour with a spec rule of its own, in another package, and the one changelog line of this change would not name it

---

### Critical behaviours

No behaviour of this change is marked as critical.

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Which part of the cli holds the new print? | The function of the render workflow that prints a failed render, beside the skew refusal and the older-core refusal | agent |
| Where do the tests of the print go? | The function that prints a failed render, called with a missing-core error that the test makes; the test reads the log stream | agent |
| Where do the tests of the whole path go, from a real module to the exit code? | The function of the render workflow that renders a module, called with a module that the test writes with no dependency; the test reads the returned error and the log stream | agent |

### Which part of the cli holds the new print?

> The function of the render workflow that prints a failed render, beside the skew refusal and the older-core refusal

**Why:** The error comes only from the making of a synthetic instance, which only the render workflow does, and that function already holds the typed refusals of the library.

**Not chosen:**

- The shared funnel of the command helpers: The funnel also serves the platform check and the publish refusals, which never see this error, and the two other typed refusals of the library are not there
- Each command that renders a module: Four places to keep in step

---

### Where do the tests of the print go?

> The function that prints a failed render, called with a missing-core error that the test makes; the test reads the log stream

**Why:** It is the seam where the repo tests the print of the skew refusal, the older-core refusal and the duplicate identities. Catches: that the whole message prints under the header, with the core paths that the module lists, and that the grouped print is gone for this error. Misses: that the kernel gives this error for a real module, and the exit code; the seam of the module render catches both.

---

### Where do the tests of the whole path go, from a real module to the exit code?

> The function of the render workflow that renders a module, called with a module that the test writes with no dependency; the test reads the returned error and the log stream

**Why:** Catches: that the kernel's error reaches the print for a real module, exit code 2, and that the error is marked as printed. Misses: the form of the message for a module that lists another core major, which needs a core 2 pin; the seam of the print catches that form. Outside systems: none, the kernel runs for real and no registry is read.

**Not chosen:**

- The built binary in the end-to-end suite, with a fixture module that pins core 2: It adds a module file that pins a core 2 beta to a repo that holds none, it needs the registry, and the end-to-end suite needs the fixtures job

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| Which error value does the print take its text from? | The missing-core error itself, found in the chain by its type | agent |
| Where do the new case and its tests stand in the files? | The case stands in the function that prints a failed render, after the older-core case and before the duplicate identities; its doc comment names the case; the test of the print stands beside the tests of the skew and older-core prints, and the flow test beside the tests of the module render | agent |
| Is the module of the flow test a file of the repo or a module that the test writes? | The test writes it into a temporary folder: one module file with no dependency and one package file | agent |

### Which error value does the print take its text from?

> The missing-core error itself, found in the chain by its type

**Why:** The message of the typed error is the kernel's plain message; the prefix before it is a call path.

**Not chosen:**

- The whole chain, as the two other typed refusals print: The line would start with 'Kernel.SynthesizeInstance:', the name of a Go function that tells a user nothing

---

### Where do the new case and its tests stand in the files?

> The case stands in the function that prints a failed render, after the older-core case and before the duplicate identities; its doc comment names the case; the test of the print stands beside the tests of the skew and older-core prints, and the flow test beside the tests of the module render

**Why:** Each piece goes where its nearest relative stands, so a reader finds the typed refusals of the library in one run of the function and their tests in one file.

---

### Is the module of the flow test a file of the repo or a module that the test writes?

> The test writes it into a temporary folder: one module file with no dependency and one package file

**Why:** The module is two short files, and the test that owns them is the only reader.

**Not chosen:**

- A fixture folder in the repo: One more module file in the tree for the pin tools to list or to leave out, for two short files that no other test needs

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | One slice: the print of the missing-core error, with the test of the print and the flow test | agent |

### How is the change cut into slices?

> One slice: the print of the missing-core error, with the test of the print and the flow test

**Why:** The change is one case in one function. A change of one slice is not cut.
