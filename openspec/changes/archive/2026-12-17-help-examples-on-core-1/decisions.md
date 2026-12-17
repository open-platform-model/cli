# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### Which release do the examples of a pinned release name?

> 1.1.0, a release of web_app that this cli builds

**Doubt:** Nothing keeps the number true: a later core major makes 1.1.0 stale in the same way, and no test reads the registry.

### Which texts of the cli change?

> The four lines of help and the example in the refusal

**Doubt:** The example in the refusal shows a form and not a module, so the change of it buys only one number across the texts, at the price of a changed requirement.

### Does a test prove that the named release builds?

> No test; the run with the released cli is the proof, kept as evidence

**Doubt:** With no test on the registry, a later move of the cli to another core major leaves the example stale with green tests, as it did this time.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| Which release do the examples of a pinned release name? | 1.1.0, a release of web_app that this cli builds | agent |
| Which texts of the cli change? | The four lines of help and the example in the refusal | agent |
| Do other texts that name a version change in this pull request? | No: only the texts of the question before | agent |
| Which commit type does the change take, and does it release? | fix, which releases the next beta of the cli | rule |

### Which release do the examples of a pinned release name?

> 1.1.0, a release of web_app that this cli builds

**Why:** The trial with the released cli built 1.1.0 and refused 1.0.4. An example in a help text is a command to copy.

**Not chosen:**

- The form X.Y.Z, with no number: An example that a reader cannot copy and run, and the other examples of the help are runnable commands
- 1.0.4, as today: A reader who copies the example gets a refused build

---

### Which texts of the cli change?

> The four lines of help and the example in the refusal

**Why:** One number in every text that shows a pinned release. The cost is one changed requirement of a spec and one changed assertion of a test.

**Not chosen:**

- Only the four lines of help; the refusal keeps 1.0.4: The help and the refusal of one flag then show two different numbers, and a reader of the refusal who tries its example on web_app gets a refused build

---

### Do other texts that name a version change in this pull request?

> No: only the texts of the question before

**Why:** Each of the other texts has its own home or is true as it stands.

**Not chosen:**

- Yes: the README, the help of controller install and the scenarios too: The README loses its numbers in the pull request of the install page, so two pull requests would change the same lines; the example of controller install names a module release that exists and changes when the cli pins version 1 of that module; a scenario states its own registry and stays true

---

### Which commit type does the change take, and does it release?

> fix, which releases the next beta of the cli

**Why:** The release rules of the repo: the type follows what ships, and a help text needs a release to reach users and the site.

**Not chosen:**

- docs, which releases nothing: The text ships in the binary and in the command reference of the next release, so a hidden type would hide a change that users receive

---

### Critical behaviours

No behaviour of this change is marked as critical.

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Through what do the tests of the help texts go? | The help text of each command, read from its constructor in a Go test of its package | agent |
| Through what does the test of the refusal go? | The parser of the --version value, in its existing table test | agent |
| Does a test prove that the named release builds? | No test; the run with the released cli is the proof, kept as evidence | agent |

### Through what do the tests of the help texts go?

> The help text of each command, read from its constructor in a Go test of its package

**Why:** The existing tests of the help of module build use this seam.

**Not chosen:**

- The output of --help of a built binary, in the e2e suite: A build of the binary and a slower suite for a text that the constructor already gives

---

### Through what does the test of the refusal go?

> The parser of the --version value, in its existing table test

**Why:** The table test is the one place that asserts the words today.

**Not chosen:**

- A command run with a malformed value, in a test of a command: A longer path to the same text, and the table test would still hold the old words

---

### Does a test prove that the named release builds?

> No test; the run with the released cli is the proof, kept as evidence

**Why:** The run settles the fact for today, and a test on the public registry would make the suite depend on the network.

**Not chosen:**

- An e2e test that builds web_app 1.1.0 from the public registry: A test that fails when the public registry is down, for one line of help

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| Where do the tests of the help texts stand? | One test in the test file of each command | agent |

### Where do the tests of the help texts stand?

> One test in the test file of each command

**Why:** The tests of a help text stand beside the command in this repo, and each test names what its command shows.

**Not chosen:**

- One test that walks the whole command tree and refuses the number 1.0.4 anywhere: A test on one old number in every help text, which says nothing on what a help text must show

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | One slice: the tests, then the five lines | agent |

### How is the change cut into slices?

> One slice: the tests, then the five lines

**Why:** No part of the change is of use without the other, and one section ends green.

**Not chosen:**

- Two slices: the help texts, then the refusal: Two rounds of tests and code for five lines that ship in one release
