# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### What does a user of the cli see after the move?

> Nothing: the same printed YAML and JSON, the same applied objects, render digest and inventory, and the same exit codes

**Doubt:** The words of the error for a failed export change, and a tool that matches the old words would miss it, although no real render reaches that failure.

### Which pins does this pull request move?

> The library pin only; the pin of the controller's install module, with the CRDs that the cli embeds from it, stays for the bot's pull request

**Doubt:** The owner may want the controller pin with its clean CRDs in the same pull request, so that the cli needs one merge less before its next beta.

### What proves that the output keeps its bytes across the two library releases?

> No test: one compare of four modules, rendered by a binary of each pin, which the build repeats on the built branch against its base commit

**Doubt:** One compare of four small modules on one day stands in for a test, and a module with unusual numbers or very large objects was not rendered.

### How do the two tests that read a field of the merged value prove their fact, now that the validation returns only an error?

> Through the validation itself: the expected value goes in as one more values source, so a source that holds another value is refused as a conflict

**Doubt:** The pinned schema trap shows that a wrong form of this proof can pass with nothing read, and the writer of the tests picks the form for each of the two facts.

### Which command moves the library pin?

> go get for the library at v1.0.0-beta.13, then task tidy: the two commands that the cascade task runs for the library

**Doubt:** The repo rule says that pins move by the cascade task, and the owner may read it as a rule with no exception for a single pin.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| How does the cli follow the breaking releases of library? | A hand-made pull request that moves the pin, the code and the tests together | owner |
| What does a user of the cli see after the move? | Nothing: the same printed YAML and JSON, the same applied objects, render digest and inventory, and the same exit codes | agent |
| Which pins does this pull request move? | The library pin only; the pin of the controller's install module, with the CRDs that the cli embeds from it, stays for the bot's pull request | agent |
| Which library release does the pull request pin? | 1.0.0-beta.13, so the cli takes both breaks at once | agent |

### How does the cli follow the breaking releases of library?

> A hand-made pull request that moves the pin, the code and the tests together

**Why:** Plain pull requests, each with a plan review and a result review in this thread

**Not chosen:**

- Fix commits pushed to the branch of the bot's pull request: A code move of this size rides a pull request that is made for pins, with no plan and no result review

---

### What does a user of the cli see after the move?

> Nothing: the same printed YAML and JSON, the same applied objects, render digest and inventory, and the same exit codes

**Why:** The cli reads only the decoded object of each exported entry, and a compare of four modules gave equal bytes on both library releases.

**Not chosen:**

- A breaking change, with an exclamation mark in the title and a migration note: No command, flag, output or exit code of a case that a user can reach changes; only the words of the error for an export that fails change, and no real render reaches that failure

---

### Which pins does this pull request move?

> The library pin only; the pin of the controller's install module, with the CRDs that the cli embeds from it, stays for the bot's pull request

**Why:** The cli builds and its release-pin gate passes with the controller pin as it is. After this merge the bot's pull request holds the controller pin alone and can go green by itself.

**Not chosen:**

- Every pin that the cascade task moves on the day of the build: the library, and the controller's install module 0.2.1 with its CRDs when that release is out: A second upstream, generated CRDs and the cluster test would ride a pull request about a library API, and the content of the pull request would depend on what is published on the day of the build

---

### Which library release does the pull request pin?

> 1.0.0-beta.13, so the cli takes both breaks at once

**Why:** One move of the pin, one review and one beta. The version was published while this plan was written, and a trial build on it passed.

**Not chosen:**

- 1.0.0-beta.12 now, and 1.0.0-beta.13 in a second pull request: Two pull requests and two betas of the cli for one move, and the approved plan of the library says that the cli takes the second break in the same pull request

---

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| The CLI exports a render's compiled objects once | public-contract | The objects that apply sends and the render digest that a cluster stores come from this read, and the controller compares the same digest. | agent |
| An export failure exits with the general error code and names the component and the transformer | public-contract | A script that runs the cli reads the exit code of a failed command. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Which parts does the change have? | Four parts: the library pin; the render conversion, which reads the kernel's compiled objects and computes the render digest; the callers of the values validation in the vet command and in the render workflow; and the render-parity program of the integration tests | agent |
| Where do the tests of the render conversion go? | Through the two functions of the render workflow package that read a render result: the export with the digest, and the refusal of duplicate identities | agent |
| Where do the tests of the callers of the values validation go? | Through the functions of the render workflow package that load, resolve and validate values, and through the print of a validation error in the command helpers | agent |
| What proves the library pin? | The test suite and the checks of the repo on the new pin, and the release-pin gate on the release pull request; the pin has no test of its own | agent |
| What proves the render-parity program? | The program itself, in the fixtures job of every pull request, which compares the digest of a local render with the digest of a render from the registry | agent |
| What proves that the output keeps its bytes across the two library releases? | No test: one compare of four modules, rendered by a binary of each pin, which the build repeats on the built branch against its base commit | agent |
| What proves that the cli keeps no object wrapper of its own? | The lint rule that refuses the retired package paths, as today; the change corrects the words of two requirements and adds no test | agent |

### Which parts does the change have?

> Four parts: the library pin; the render conversion, which reads the kernel's compiled objects and computes the render digest; the callers of the values validation in the vet command and in the render workflow; and the render-parity program of the integration tests

**Why:** These are the places of the tree that name the removed API, and the tree builds only when all of them move.

**Kept:** The pinned release is the same one, so the four parts are the same.

---

### Where do the tests of the render conversion go?

> Through the two functions of the render workflow package that read a render result: the export with the digest, and the refusal of duplicate identities

**Why:** The unit tests of the package go there today, and they catch the order, the digest and the exit of a failed export.

**Not chosen:**

- Through a full render of a module from a registry: A full render needs a registry, and it cannot make an export fail

---

### Where do the tests of the callers of the values validation go?

> Through the functions of the render workflow package that load, resolve and validate values, and through the print of a validation error in the command helpers

**Why:** The tests of both packages go there today; only their calls of the kernel's method change.

---

### What proves the library pin?

> The test suite and the checks of the repo on the new pin, and the release-pin gate on the release pull request; the pin has no test of its own

**Why:** A pin has no behaviour of its own. A wrong pin does not compile, or fails the gate.

---

### What proves the render-parity program?

> The program itself, in the fixtures job of every pull request, which compares the digest of a local render with the digest of a render from the registry

**Why:** The job runs the real program against a real registry on the pull request.

**Not chosen:**

- A unit test of the program: The program is a main package behind a build tag that the test command does not build; a unit test would test a copy

---

### What proves that the output keeps its bytes across the two library releases?

> No test: one compare of four modules, rendered by a binary of each pin, which the build repeats on the built branch against its base commit

**Why:** The library holds its own bytes equal to a pure CUE oracle on every shipped case, and the cli reads only the decoded object.

**Not chosen:**

- A test that holds the output of the old release as golden files: Golden files of rendered objects change with every catalog release, so the test would fail for another reason than the one it names

---

### What proves that the cli keeps no object wrapper of its own?

> The lint rule that refuses the retired package paths, as today; the change corrects the words of two requirements and adds no test

**Why:** The change alters only the name of the library type in the text of the two requirements.

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| What does the render conversion take, now that the tier has no wrapper type? | The export with the digest takes the kernel's compiled objects as the render result holds them, and keeps its name and its three results | agent |
| Which exit code and which words does an export failure get? | As today: the general error code and the words converting rendered resources, followed by the library's error, which now names the component and the transformer of the object in place of the resource | agent |
| How does the test of a failed export make an object that fails? | A compiled object whose JSON is a list, which is JSON and no object | agent |
| How do the two tests that read a field of the merged value prove their fact, now that the validation returns only an error? | Through the validation itself: the expected value goes in as one more values source, so a source that holds another value is refused as a conflict | agent |
| Which command moves the library pin? | go get for the library at v1.0.0-beta.13, then task tidy: the two commands that the cascade task runs for the library | agent |
| Which type do the code commit and the pull request title take? | fix(deps), with no exclamation mark: fix(deps): build the cli on library v1.0.0-beta.13 | rule |
| How do the tests of the render conversion build a compiled object? | One helper of the test package keeps the CUE source text of each test and makes the JSON from it with CUE's own JSON export, the call that the kernel uses | agent |
| Does the new library version get a library check? | No: it is OPM's own module, released by this road; the plan lists it as not checked | agent |

### What does the render conversion take, now that the tier has no wrapper type?

> The export with the digest takes the kernel's compiled objects as the render result holds them, and keeps its name and its three results

**Why:** The library's export takes that list, and the function has one caller.

**Not chosen:**

- A new result type of the cli that copies the fields of a compiled object: A copy of a library type in the cli is what the repo rule on the library forbids

---

### Which exit code and which words does an export failure get?

> As today: the general error code and the words converting rendered resources, followed by the library's error, which now names the component and the transformer of the object in place of the resource

**Why:** The spec fixes the general error code, and the cli passes the library's error on and reads no text of it.

**Not chosen:**

- The validation error code, because the kernel now makes the JSON and a failure of the read is close to a render failure: It changes an exit code that the spec of the cli fixes, for a failure that no real render reaches

---

### How does the test of a failed export make an object that fails?

> A compiled object whose JSON is a list, which is JSON and no object

**Why:** Today's test uses a CUE value that is not concrete, and a compiled object holds no CUE value any more. The library names three inputs that fail the read: bytes that are no JSON, JSON that is no object, and a missing entry.

---

### How do the two tests that read a field of the merged value prove their fact, now that the validation returns only an error?

> Through the validation itself: the expected value goes in as one more values source, so a source that holds another value is refused as a conflict

**Why:** The library's own tests prove the same facts this way, and its plan names the trap of the pinned schema.

**Not chosen:**

- The schema of the test pins the expected value: A schema that pins the value passes also when the source is missing, so the test could pass with nothing read
- The tests drop the check of the value and keep the check that the validation passes: The two tests then no longer show that the values of the source reach the validation

---

### Which command moves the library pin?

> go get for the library at v1.0.0-beta.13, then task tidy: the two commands that the cascade task runs for the library

**Why:** The pull request moves the library pin only.

**Not chosen:**

- The cascade task as a whole, task -x deps:cascade: The task moves every pin that the cascade allows, so it would also move the pin of the controller's install module and the embedded CRDs, which this pull request leaves to the bot

---

### Which type do the code commit and the pull request title take?

> fix(deps), with no exclamation mark: fix(deps): build the cli on library v1.0.0-beta.13

**Why:** The release rules type a commit by what ships: a shipped pin is fix(deps), and the title check of the cli refuses a bare deps type.

**Not chosen:**

- refactor, because no behaviour changes: A shipped pin releases, and a refactor title would cut no beta

---

### How do the tests of the render conversion build a compiled object?

> One helper of the test package keeps the CUE source text of each test and makes the JSON from it with CUE's own JSON export, the call that the kernel uses

**Why:** The tests keep their inputs, and the two helpers of today become one.

**Not chosen:**

- Each test writes its object as a JSON literal: Each object of the two test files would be written again by hand, and the tests would read less like the objects that a render gives

---

### Does the new library version get a library check?

> No: it is OPM's own module, released by this road; the plan lists it as not checked

**Why:** The cli's previous move of the same library took no check either.

**Not chosen:**

- Yes, with the check script: The check reads public registry facts to judge a library of another party, and the answer for OPM's own release would change nothing in the plan

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | One slice: the tests first, then the pin, the code and the program in one commit | agent |

### How is the change cut into slices?

> One slice: the tests first, then the pin, the code and the program in one commit

**Why:** The tree builds only when every part has moved, so a smaller slice would not end green.

**Not chosen:**

- Two slices, one for each library release: The second slice would move the pin a second time, and the first would ship a pin that the pull request does not keep
