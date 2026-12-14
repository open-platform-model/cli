# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### What does the move of the cli to core 1 hold, and in how many pull requests?

> One pull request: the library release on core 1, catalog 4.9.0, the templates, the fixtures, the cascade key, the hold removed, and the controller pin on the install module on core 1

**Doubt:** The pull request stays open until the controller has released and published its install module on core 1, and the branch can age while main and the catalog move under it.

### Where do the tests of the cascade task and the pin report go?

> Through task -x deps:cascade and the pin report script, run by the suite task -x deps:cascade:test, and through the wiring check

**Doubt:** Three network scenarios of the cascade suite cannot pass on the pull request, because GHCR holds the new podinfo fixture only after the merge, so the check that is not required stays red until then.

### What do the tests use that need a core older than the kernel reads?

> Core 1.1.0 where a bare platform is enough; the two check tests that need a core with the inventory but without a later report are removed with their requirement text

**Doubt:** After the two check tests are gone, only library proves that a platform without the comparable report or the provider count is refused, and the cli proves the wording on one field.

### What do the two e2e tests of version skew use as the older catalog build?

> They name catalog 4.9.0 as the older build and skip with that reason while the examples pin 4.9.0; they run again when the examples pin a later catalog

**Doubt:** The skew warning and the skew refusal have no test through a real render until a catalog release after 4.9.0 exists, and nothing forces the tests back on at that point but their own condition.

### Until a published module has a release on core 1.2.0, a cli on core 1 renders no release of it, and with no version it takes an old release and fails with an identity error. What does the change do about it?

> Nothing in the code: the walk keeps its rule, and the breaking note says both effects

**Doubt:** Until a fleet module has a release on core 1.2.0, a user who names no version gets an old release and an identity error that does not name the cause.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| What does the move of the cli to core 1 hold, and in how many pull requests? | One pull request: the library release on core 1, catalog 4.9.0, the templates, the fixtures, the cascade key, the hold removed, and the controller pin on the install module on core 1 | agent |
| What does the change leave out? | The plain refusal for a tool and a catalog on different core majors, library's render output as plain data, the catalog's pin of the new cli, the fleets and the 1.0.0 release stay out | agent |
| Where does the build get the new version of the podinfo fixture before the merge? | From a registry on the build machine that holds only testing.opmodel.dev fixtures, seeded from the tree, as the repo's own pull request tests do | agent |
| What do the two e2e tests of version skew use as the older catalog build? | They name catalog 4.9.0 as the older build and skip with that reason while the examples pin 4.9.0; they run again when the examples pin a later catalog | agent |
| Until a published module has a release on core 1.2.0, a cli on core 1 renders no release of it, and with no version it takes an old release and fails with an identity error. What does the change do about it? | Nothing in the code: the walk keeps its rule, and the breaking note says both effects | agent |

### What does the move of the cli to core 1 hold, and in how many pull requests?

> One pull request: the library release on core 1, catalog 4.9.0, the templates, the fixtures, the cascade key, the hold removed, and the controller pin on the install module on core 1

**Why:** A cli on core 1 does not render install module 0.1.2, and the required cluster check installs the pinned module with the cli of the tree. So a pull request without the new pin cannot pass its required check.

**Not chosen:**

- Two pull requests: the kernel and the trees first, the controller pin later: The first pull request is red on the required check 'E2E (kind, embedded operator)' until the second one lands, and main would hold a cli that cannot install its pinned controller.

---

### What does the change leave out?

> The plain refusal for a tool and a catalog on different core majors, library's render output as plain data, the catalog's pin of the new cli, the fleets and the 1.0.0 release stay out

**Why:** The owner decided that the plain refusal is a change of its own in library before the 1.0.0 releases. The other points are later steps of the road, each with its own change.

**Not chosen:**

- The plain refusal is part of this change: It changes library and the wording of two commands, which a move of pins does not need.

---

### Where does the build get the new version of the podinfo fixture before the merge?

> From a registry on the build machine that holds only testing.opmodel.dev fixtures, seeded from the tree, as the repo's own pull request tests do

**Why:** The repo's rule writes a consumer's module file from a seeded registry, and two unit tests and a part of the e2e suite load the fixture at its new version. The owner allowed the same step for the controller's build.

**Not chosen:**

- From GHCR only, so the two consumer module files and the tests that load them wait for the merge: No tool can write the two module files before the merge, a hand edit of a pin is forbidden, and the build cannot run the tests that load the fixture.

---

### What do the two e2e tests of version skew use as the older catalog build?

> They name catalog 4.9.0 as the older build and skip with that reason while the examples pin 4.9.0; they run again when the examples pin a later catalog

**Why:** The owner chose the skip for the same tests of the controller's move. A platform that pins core 1 with catalog 4.8.0 fails in the render, and one with catalog 4.0.0 does not build. A unit test still proves the wording of the skew warning from made rows.

**Not chosen:**

- They use the dev build v4.8.0-0.dev.1797176080.gc69a261, which is on core 1 and older than 4.9.0: A test would rest on a dev build, and no rule says that a dev build stays in the registry.
- They use a platform that is wholly on core 2, with catalog 4.8.0: A platform on core 2 under a kernel on core 1 is the pairing that library's planned plain refusal ends, so the tests would break in a pull request of the cascade bot.

---

### Until a published module has a release on core 1.2.0, a cli on core 1 renders no release of it, and with no version it takes an old release and fails with an identity error. What does the change do about it?

> Nothing in the code: the walk keeps its rule, and the breaking note says both effects

**Why:** No code change makes a fleet release of today render with a cli on core 1; only the wording of one error is at stake, and it ends for a module with its first release on core 1.2.0.

**Not chosen:**

- The walk also passes a release whose core is older than the kernel reads, in this change: It changes a specified command inside a move of pins, and no version of the module renders either way.

---

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| The pinned controller module is built on the core major of the kernel | public-contract | opm controller install is a public command, and a cli that cannot render its pinned module cannot install the controller. | agent |
| The templates are built on the core major of the kernel | public-contract | The release publishes the three templates under opmodel.dev/templates, and every new module of a user starts from one of them. | agent |
| The render on core 1 was compared with the render before the move | public-contract | The rendered objects of a user's module are what the cli applies to a cluster, and the move must not change them. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Which parts does the change have? | Six parts: the kernel on core 1, the templates and fixtures on core 1, the controller pin on core 1, the cascade task and pin report, the record of the move, and the docs | agent |
| Where do the tests of the kernel on core 1 go? | Through the commands of the cli, in the unit suites of the command and workflow packages and in the e2e suite that runs the built binary | agent |
| Where do the tests of the templates and fixtures on core 1 go? | Through the fixture script and the publish command of the tree's cli: the publish gates as a dry run, the seed of a local registry, and the check of the consumers | agent |
| Where do the tests of the controller pin go? | Through the release pin check, which renders the pinned module with the kernel of the tree, and through opm controller install in the cluster check of the pull request | agent |
| Where do the tests of the cascade task and the pin report go? | Through task -x deps:cascade and the pin report script, run by the suite task -x deps:cascade:test, and through the wiring check | agent |
| What proves that the rendered objects do not change with the move? | A record in the change: the renders of five local modules before and after, on the trial and again on the built branch | agent |
| What proves the docs? | No test of the words: the docs bundle check catches a broken bundle, and verify reads the docs list | agent |

### Which parts does the change have?

> Six parts: the kernel on core 1, the templates and fixtures on core 1, the controller pin on core 1, the cascade task and pin report, the record of the move, and the docs

**Why:** Each of the six is reached through another interface, and the controller pin waits for a release of another repo while the other five do not.

**Not chosen:**

- One part: the cli on core 1: One part hides that the controller pin has its own outside system and its own wait.

---

### Where do the tests of the kernel on core 1 go?

> Through the commands of the cli, in the unit suites of the command and workflow packages and in the e2e suite that runs the built binary

**Why:** The repo tests its commands at this seam only, and the core major reaches the cli only through library.

---

### Where do the tests of the templates and fixtures on core 1 go?

> Through the fixture script and the publish command of the tree's cli: the publish gates as a dry run, the seed of a local registry, and the check of the consumers

**Why:** The repo tests its fixtures and templates at this seam only: the same commands run in its pull request tests.

---

### Where do the tests of the controller pin go?

> Through the release pin check, which renders the pinned module with the kernel of the tree, and through opm controller install in the cluster check of the pull request

**Why:** These two run the pinned module through the kernel of the tree. The unit tests of the install use a made render and cannot see the core major.

---

### Where do the tests of the cascade task and the pin report go?

> Through task -x deps:cascade and the pin report script, run by the suite task -x deps:cascade:test, and through the wiring check

**Why:** The repo tests its cascade files at this seam only.

---

### What proves that the rendered objects do not change with the move?

> A record in the change: the renders of five local modules before and after, on the trial and again on the built branch

**Why:** A stored render changes with every catalog release and with every version advance of a template, so a lasting test would be rewritten by the cascade bot.

**Not chosen:**

- A lasting test with stored renders: The files of the test change in every cascade pull request, and a reviewer cannot tell a real change from the churn.

---

### What proves the docs?

> No test of the words: the docs bundle check catches a broken bundle, and verify reads the docs list

**Why:** The repo has no test of the words of a doc.

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| How does each module file cross from core 2 to core 1? | The import text changes first, then cue mod get and cue mod tidy run in each module directory, then the hold goes and the repo's cascade task runs once | agent |
| What do the tests use that need a core older than the kernel reads? | Core 1.1.0 where a bare platform is enough; the two check tests that need a core with the inventory but without a later report are removed with their requirement text | agent |
| What versions does the cascade suite use for an older and a newer core? | The published cores v1.1.0 and v1.1.0-alpha.1 as the older ones, the made versions v1.99.0 and v1.0.0-alpha.1, and stub rows that pair an older catalog with a core of major 1 | agent |
| How does the controller pin move? | With task controller:pin VERSION=<version>, after the install module on core 1 is published, with the version that the parent session names | agent |
| How does the pin of the org workflow repo move? | In this pull request, as its last slice, to the commit that holds the partner change, with one new case in the cascade suite that compares the tree's files with the recorded checksums | agent |
| Which libraries change? | The Go module of library to v1.0.0-beta.11, the CUE modules core to v1.2.0 and the opm catalog to v4.9.0, and the pinned install module of the controller to its first release on core 1; none is new | agent |

### How does each module file cross from core 2 to core 1?

> The import text changes first, then cue mod get and cue mod tidy run in each module directory, then the hold goes and the repo's cascade task runs once

**Why:** The trial made the whole crossing this way with no hand edit of a pin, and the task then needs one changed line.

**Not chosen:**

- The cascade task learns to cross a core major by itself: It changes a recorded cascade file by many lines for a move that happens once, and the org workflow repo holds a copy of that file.
- Each module file is edited by hand: The repo forbids a hand edit of a pin.

---

### What do the tests use that need a core older than the kernel reads?

> Core 1.1.0 where a bare platform is enough; the two check tests that need a core with the inventory but without a later report are removed with their requirement text

**Why:** No release of core major 1 has the shape that the two tests need, and library proves these refusals on made values. A platform on core 2 under a kernel on core 1 is the pairing that library's planned plain refusal will change.

**Not chosen:**

- The two check tests keep their core 2 prerelease pins as frozen pins: The two tests would break at the library release that adds the plain refusal, inside a pull request of the cascade bot.

---

### What versions does the cascade suite use for an older and a newer core?

> The published cores v1.1.0 and v1.1.0-alpha.1 as the older ones, the made versions v1.99.0 and v1.0.0-alpha.1, and stub rows that pair an older catalog with a core of major 1

**Why:** The suite needs versions that are older than the tree and resolve; which catalog pins which core is fed to its stub resolver. The offline set passed with these values.

**Not chosen:**

- Dev builds of the catalog on core 1 as real pairs: No rule says that a dev build stays in the registry.

---

### How does the controller pin move?

> With task controller:pin VERSION=<version>, after the install module on core 1 is published, with the version that the parent session names

**Why:** The pin file records a published version, and the release pin check asks the registry for it.

**Not chosen:**

- The CRD manifests are written from a local checkout of the module before it is published: The pin file could still not name the version, so the pull request would stay red on the same checks.

---

### How does the pin of the org workflow repo move?

> In this pull request, as its last slice, to the commit that holds the partner change, with one new case in the cascade suite that compares the tree's files with the recorded checksums

**Why:** The receiver refuses to publish a bot pull request while a recorded file on main differs from the record at the pinned commit. One squash commit leaves no such state on main.

**Not chosen:**

- In a pin pull request of its own after the merge: Between the two merges the receiver of this repo refuses every publish.

---

### Which libraries change?

> The Go module of library to v1.0.0-beta.11, the CUE modules core to v1.2.0 and the opm catalog to v4.9.0, and the pinned install module of the controller to its first release on core 1; none is new

**Why:** They are OPM's own modules from OPM's own registries, so the library check does not run for them.

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | Three slices: the cli builds on core 1; the controller pin; the pin of the org workflows | agent |

### How is the change cut into slices?

> Three slices: the cli builds on core 1; the controller pin; the pin of the org workflows

**Why:** The first slice needs nothing that is not published today. The second waits for the install module on core 1, and the third for the partner change in the org workflow repo.

**Not chosen:**

- One slice: Nothing could be built or tested before the install module exists.
