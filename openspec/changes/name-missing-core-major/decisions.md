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

### What does the walk report as the reason when it skips a release that lists core at several majors, none of them the core major of the cli?

> Every core major that the release lists, lowest first, joined by 'or': 'requires core v2 or v3'

**Doubt:** No published release lists two core majors, so nobody has read this reason in a real run, and the owner has not seen the words 'requires core v2 or v3'.

### What does a caller give the reader of the core majors, and what does it get?

> The dependency paths of a module file as a sequence, in any order; it gets the majors of core among them, lowest first by version order, and an empty list when the file lists no core

**Doubt:** A sequence of paths as the input is an unusual interface for two callers that both hold a module file, and a reviewer may prefer the module file as the input.

### How do the tests prove that the read no longer depends on order?

> The test of the reader gives the same dependency paths in two orders and expects one answer; the test of the walk resolves one release with two core majors for a cli on each of them, and holds the case of the skip reason in the same test function

**Doubt:** The test of the walk reads a real map, so its two selection cases alone would pass on the old read in about one run in nine; only the skip reason case in the same test function makes it fail in every run.

### Which core does 'opm instance init' give the written package when the selected release lists core at several majors?

> The core major of the cli when the release lists it, and otherwise the highest core major that the release lists

**Doubt:** The rule for instance init adds a second spec to the refine that the owner's answer did not name, and a real run of the command on a release with two core majors was not measured.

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
| The cli reads the core major of a published release from an unordered list. Is that fixed in this change? | Yes: a second slice of this change | owner |
| When does a published release count as built on a core major? | When its dependency list holds core at that major, whatever other core major it also lists | agent |
| What does the walk report as the reason when it skips a release that lists core at several majors, none of them the core major of the cli? | Every core major that the release lists, lowest first, joined by 'or': 'requires core v2 or v3' | agent |
| Is the change breaking with the second slice? | No: no command, flag, exit code or form of output changes, and a pick that differed between runs becomes the same in every run | agent |
| Which core does 'opm instance init' give the written package when the selected release lists core at several majors? | The core major of the cli when the release lists it, and otherwise the highest core major that the release lists | agent |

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

> Yes: a second slice of this change

**Why:** In this change, as a second slice; you see only the added part of the plan

**Not chosen:**

- No: an issue in the cli repo now, and its own small change before 1.0.0: A real defect in how a version is chosen waits for a second round

---

### When does a published release count as built on a core major?

> When its dependency list holds core at that major, whatever other core major it also lists

**Why:** The question that the owner answered stated this rule in its background, and the kernel renders a module that lists both core majors.

**Not chosen:**

- Only when it lists core at that major and at no other: A release that lists two core majors would be skipped by every cli, although the kernel renders it

---

### What does the walk report as the reason when it skips a release that lists core at several majors, none of them the core major of the cli?

> Every core major that the release lists, lowest first, joined by 'or': 'requires core v2 or v3'

**Why:** The report must be the same in every run, and each listed major is a cli line that can take the release. A release with one core major keeps its reason word for word.

**Not chosen:**

- Only the highest core major that the release lists: It hides a core major on which another release of the cli could take the module
- The first core entry that the read finds, as today: The reason then differs between runs for the same release

---

### Is the change breaking with the second slice?

> No: no command, flag, exit code or form of output changes, and a pick that differed between runs becomes the same in every run

**Why:** A release with one core major resolves as before. Only a release with two core majors resolves another way, and for that release no outcome was reliable before.

---

### Which core does 'opm instance init' give the written package when the selected release lists core at several majors?

> The core major of the cli when the release lists it, and otherwise the highest core major that the release lists

**Why:** It is the same unordered read of the same module file, and the written files must not differ between runs.

**Not chosen:**

- Nothing changes: instance init keeps its own read, which takes the first core entry of the unordered list: The import line and the core pin of the written package differ between runs for the same release, and about one run in eight writes a package that pins a core 2 beta
- Always the highest core major that the release lists: A cli on core 1 would write a package on core 2 for a release that it selected because it lists core 1

---

### Critical behaviours

No behaviour of this change is marked as critical.

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Which part of the cli holds the new print? | The function of the render workflow that prints a failed render, beside the skew refusal and the older-core refusal | agent |
| Where do the tests of the print go? | The function that prints a failed render, called with a missing-core error that the test makes; the test reads the log stream | agent |
| Where do the tests of the whole path go, from a real module to the exit code? | The function of the render workflow that renders a module, called with a module that the test writes with no dependency; the test reads the returned error and the log stream | agent |
| Which parts of the cli does the second slice change? | Three parts: one reader of the core majors that a module file lists, in the package of the published-module resolution; the walk with no version, which decides with it; and the core pin of instance init, which decides with it | agent |
| Where do the tests of the reader of the core majors go? | The function of the reader over the dependency paths in a given order, called with the same paths in two orders | agent |
| Where do the tests of the walk with no version go? | The Resolve function of the resolution package, over the in-memory registry of its tests, which serves a release whose module file lists core at two majors | agent |
| Where do the tests of the core pin of instance init go? | The function of the instance command that picks the core pin from a parsed module file and the core major of the cli | agent |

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

---

### Which parts of the cli does the second slice change?

> Three parts: one reader of the core majors that a module file lists, in the package of the published-module resolution; the walk with no version, which decides with it; and the core pin of instance init, which decides with it

**Why:** Both faults are the same loop over the same module file. One reader that returns the listed majors in a fixed order serves both callers.

**Not chosen:**

- Two separate fixes: the read of the walk and the read of instance init each get an order rule of their own: Two readers of one fact can drift apart, and the fault was two copies of one loop

---

### Where do the tests of the reader of the core majors go?

> The function of the reader over the dependency paths in a given order, called with the same paths in two orders

**Why:** The fault is a result that depends on order. A test that gives the order itself, both ways, fails on every reader that depends on it, in every run.

---

### Where do the tests of the walk with no version go?

> The Resolve function of the resolution package, over the in-memory registry of its tests, which serves a release whose module file lists core at two majors

**Why:** The tests of the walk already go there, and the in-memory registry gives the resolver a real module file to parse.

---

### Where do the tests of the core pin of instance init go?

> The function of the instance command that picks the core pin from a parsed module file and the core major of the cli

**Why:** The pick is a rule over a module file and a major, and a fixture with a core 2 pin is a cost that the first plan already refused.

**Not chosen:**

- A run of the whole command on a release that lists two core majors: No published release lists two core majors; a whole run needs a new published fixture, which would put a core 2 pin into a repo that holds none

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| Which error value does the print take its text from? | The missing-core error itself, found in the chain by its type | agent |
| Where do the new case and its tests stand in the files? | The case stands in the function that prints a failed render, after the older-core case and before the duplicate identities; its doc comment names the case; the test of the print stands beside the tests of the skew and older-core prints, and the flow test beside the tests of the module render | agent |
| Is the module of the flow test a file of the repo or a module that the test writes? | The test writes it into a temporary folder: one module file with no dependency and one package file | agent |
| What does a caller give the reader of the core majors, and what does it get? | The dependency paths of a module file as a sequence, in any order; it gets the majors of core among them, lowest first by version order, and an empty list when the file lists no core | agent |
| How does the walk decide and report with the listed core majors? | It takes the major when the list holds the core major of the cli; an empty list keeps the skip 'declares no opmodel.dev/core dependency'; any other list is skipped with 'requires core ' and the listed majors joined by ' or ' | agent |
| Which function holds the pick of the core pin of instance init? | A new function of the instance command that takes the parsed module file, the module version and the core major of the cli, and returns the core module at the version that the file lists for the picked major; the function that fetches the module file calls it with the core major of the cli | agent |
| Where do the reader, its callers and the tests of the second slice stand in the files, and does the slice add a library or an error? | The reader in a new file internal/modref/core.go with its test file beside it; the walk in internal/modref/resolve.go with its tests in resolve_test.go; the pick in internal/cmd/instance/init.go with a new test file beside it. No library is added and no error type: the two refusals of today keep their texts | agent |
| How do the tests prove that the read no longer depends on order? | The test of the reader gives the same dependency paths in two orders and expects one answer; the test of the walk resolves one release with two core majors for a cli on each of them, and holds the case of the skip reason in the same test function | agent |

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

---

### What does a caller give the reader of the core majors, and what does it get?

> The dependency paths of a module file as a sequence, in any order; it gets the majors of core among them, lowest first by version order, and an empty list when the file lists no core

**Why:** The interface is the test surface. With the paths as a sequence, a test gives the same paths in two orders and the callers pass the keys of the map in one line.

**Not chosen:**

- The parsed module file, whose dependencies are a Go map: A test through that interface cannot set the order of a map, so a reader that depends on the order would pass by chance

---

### How does the walk decide and report with the listed core majors?

> It takes the major when the list holds the core major of the cli; an empty list keeps the skip 'declares no opmodel.dev/core dependency'; any other list is skipped with 'requires core ' and the listed majors joined by ' or '

**Why:** Membership in a sorted list is the owner's rule in code, and the two skip texts of today stay word for word for a release with no core and with one core major.

---

### Which function holds the pick of the core pin of instance init?

> A new function of the instance command that takes the parsed module file, the module version and the core major of the cli, and returns the core module at the version that the file lists for the picked major; the function that fetches the module file calls it with the core major of the cli

**Why:** The pick needs no registry. A function over values is tested for a cli on each listed major and on none of them.

**Not chosen:**

- The fetching function itself, which reads the core major of the cli inside: A test could then give it only the core major of this build, and the case of a cli on another major could not be tested

---

### Where do the reader, its callers and the tests of the second slice stand in the files, and does the slice add a library or an error?

> The reader in a new file internal/modref/core.go with its test file beside it; the walk in internal/modref/resolve.go with its tests in resolve_test.go; the pick in internal/cmd/instance/init.go with a new test file beside it. No library is added and no error type: the two refusals of today keep their texts

**Why:** Each part stays in the package that holds it today, and the reader stands beside the resolver that first needed it. The sort uses the version package that the resolver already imports.

---

### How do the tests prove that the read no longer depends on order?

> The test of the reader gives the same dependency paths in two orders and expects one answer; the test of the walk resolves one release with two core majors for a cli on each of them, and holds the case of the skip reason in the same test function

**Why:** A given order makes the test fail on a reader that follows it, in every run. The walk reads a real map, so its test function also holds the skip reason, which the old read fails in every run.

**Not chosen:**

- A test repeats the read or the resolve many times and expects the same answer each time: A repeated random read can pass by chance on a wrong reader, and its failure does not say what is wrong

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | Two slices: slice 1 as built, the print of the missing-core error; slice 2, the release with several core majors: the reader, the walk and the core pin of instance init | agent |

### How is the change cut into slices?

> Two slices: slice 1 as built, the print of the missing-core error; slice 2, the release with several core majors: the reader, the walk and the core pin of instance init

**Why:** Slice 1 is closed and stays as it is, and the second fault is one reader with two callers.

**Not chosen:**

- Three slices: the walk and the core pin of instance init each get a slice of their own after the reader: A slice that holds only the reader makes no scenario of a command true, and the fix would be half in place between two commits
