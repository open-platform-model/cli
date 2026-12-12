# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### What happens to each of the 30 findings that the scanner reports in the cli?

> Fix 25: the 17 stored checkout credentials, the 3 values in script text, the scope of the App token, the trigger of the title check, the cooldown on Go modules and the 2 installs of the OpenSpec CLI. Except 5, each with its reason: the 4 calls of the docs-kit workflow by tag and the trigger of the cascade gates

**Doubt:** No job of the cli has run with no stored credential: GoReleaser and the publish scripts were read, not run, so the next beta release is the first proof.

### Where in CI does the scan run?

> As steps of both jobs named Lint: in pr.yml after the docs-kit pin check, with the tests of the scanner config, and in ci.yml as the install and the scan

**Doubt:** Which of two check runs named Lint GitHub takes for the required check was not read, and the lint job of the push workflow gains one more Task step with the floating version 3.x.

### How is the token of the release App limited?

> The step names the owner, this repository, contents write and pull-requests write, as library does

**Doubt:** The cli's release-please also makes the tag and a draft release, and no run of the cli has used the limited token, so a missing permission shows only at the first push to main after the merge.

### How does CI install the OpenSpec CLI so that every package of it is fixed?

> A package.json with the one dependency at its exact version and its package-lock.json, in .github/openspec/, and npm ci in the two jobs

**Doubt:** The cli becomes the only repo whose OpenSpec version lives in a lockfile, so the bump that moves every repo at once needs a second procedure here, while library keeps its unlocked install behind a task that the scanner does not read.

### Test seam of what GitHub runs: where do its tests go?

> Not proven by a test. The pull request of this change shows the scan steps and the title check on the new trigger in a real run from a branch of the repo. The first push to main after the merge shows release-please with the limited token. The next beta release shows GoReleaser, the template publish and the fixture publish with no stored credential and with the login values in env

**Doubt:** A pull request from a fork has not run the title check on the new trigger, and the README of the action says that it fails there.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| Which findings of the workflow scanner are fixed before 1.0.0? | Every finding, as one change in each repo | owner |
| How is the docs-kit publish workflow pinned? | By release tag, with a recorded scanner exception | owner |
| Do the hardening changes add a workflow scanner to CI? | Fixes, and the scanner as a check on every pull request | owner |
| What happens to each of the 30 findings that the scanner reports in the cli? | Fix 25: the 17 stored checkout credentials, the 3 values in script text, the scope of the App token, the trigger of the title check, the cooldown on Go modules and the 2 installs of the OpenSpec CLI. Except 5, each with its reason: the 4 calls of the docs-kit workflow by tag and the trigger of the cascade gates | agent |
| How strict is the scan that gates a pull request? | The default level, offline, and any finding fails | agent |
| Does this change also make the floating Task version exact? | No | agent |

### Which findings of the workflow scanner are fixed before 1.0.0?

> Every finding, as one change in each repo

**Why:** I would also do the hardening pass.

**Not chosen:**

- Only the findings on the release path; the rest after 1.0.0: A stable release ships with known findings in its CI

---

### How is the docs-kit publish workflow pinned?

> By release tag, with a recorded scanner exception

**Why:** I believe we have immutable tags configured in github, which should garantuee this

**Not chosen:**

- By full commit SHA: The site would have to trust a commit that no release names

---

### Do the hardening changes add a workflow scanner to CI?

> Fixes, and the scanner as a check on every pull request

**Why:** recommendation: A fix that no check holds comes back, and the exception for the docs workflow pin needs a place that a tool reads.

**Not chosen:**

- Fixes only: Nothing stops a finding from coming back

---

### What happens to each of the 30 findings that the scanner reports in the cli?

> Fix 25: the 17 stored checkout credentials, the 3 values in script text, the scope of the App token, the trigger of the title check, the cooldown on Go modules and the 2 installs of the OpenSpec CLI. Except 5, each with its reason: the 4 calls of the docs-kit workflow by tag and the trigger of the cascade gates

**Why:** The owner asked for every fix. The trigger of the cascade gates is required by a spec of the repo, and the docs-kit pin is the owner's decision.

**Not chosen:**

- The same, but except the 2 installs of the OpenSpec CLI, which were not on the list of October: An exception for a package tree that floats is a security trade-off, and the owner asked for every fix
- The same, but move the 2 installs behind a task, where the scanner does not look: The finding would be hidden and not fixed

---

### How strict is the scan that gates a pull request?

> The default level, offline, and any finding fails

**Why:** It is the form that the library pilot set for all six repos, and an offline scan gives the same result on the same tree.

**Not chosen:**

- The level pedantic: It adds 23 findings of low severity on permission comments and concurrency groups, which nobody asked to fix
- The default level with the audits that need the GitHub API: The scan would need a token and the network, and its result could change with no change of the tree

---

### Does this change also make the floating Task version exact?

> No

**Why:** The rule of the hardening pass: the Task version is fixed only where the list of October has it, which is core.

**Not chosen:**

- Yes, in every workflow step that installs Task: The scanner does not report it, it was not on the cli's list of October, and the rule of the hardening pass fixes it only where that list has it

---

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| The workflow scanner runs in both Lint jobs and a finding fails it | security | It decides whether a workflow that can hold a write token or a secret merges with a known unsafe form. | agent |
| Every scanner exception stands in one config file with its reason | security | An exception that is wider than written lets an unpinned action or an unsafe trigger run with the rights of a publishing job. | agent |
| No checkout stores its credential | security | A stored credential leaves the token of the job on disk for every later step, also in the jobs that publish. | agent |
| The release App token is limited to this repository and to two permissions | security | The token of the release App can otherwise do everything that the installation of the App may do, in every repository of the installation. | agent |
| The pull request title check runs on pull_request | security | The trigger decides whether text that a stranger controls is handled in the context of the base repository. | agent |
| No run step expands a secret or the actor name in its script text | security | A value that is pasted into a script can become code in a job that holds packages write. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Which scanner runs? | zizmor 1.33.1 | agent |
| How does CI get the scanner? | A task downloads the release file for linux amd64 and checks it against a committed sha256 before it extracts anything | agent |
| Where in CI does the scan run? | As steps of both jobs named Lint: in pr.yml after the docs-kit pin check, with the tests of the scanner config, and in ci.yml as the install and the scan | agent |
| Where do the version and the sha256 of the scanner live? | In Taskfile.yml, as two variables beside the tasks that use them | agent |
| Where are the scanner exceptions written? | In one config file, .github/zizmor.yml, each with its reason in a comment | agent |
| How is the docs-kit tag pin excepted? | A pin policy for the docs-kit repository only: a ref is enough there, and every other action needs a full commit SHA | agent |
| How is the trigger of the cascade gates excepted? | An ignore of the trigger audit for the file cascade-gates.yml, in the config | agent |
| How is the token of the release App limited? | The step names the owner, this repository, contents write and pull-requests write, as library does | agent |
| How do the docker login lines get the token and the actor? | Through env: on the step, as two variables that the script quotes | agent |
| How does CI install the OpenSpec CLI so that every package of it is fixed? | A package.json with the one dependency at its exact version and its package-lock.json, in .github/openspec/, and npm ci in the two jobs | agent |
| Test seam of the workflow scan: where do its tests go? | Through task workflows:scan, on small fixture trees and on the repository, with the real scanner at the pinned version and no network. Catches: a rule that stops refusing, an exception that stops holding, a finding in the repository, a scan with a scanner of another version. Misses: the audits that need the GitHub API, and the stricter levels | agent |
| Test seam of the scanner install: where do its tests go? | Through task workflows:scan:install, with a stand-in for curl on PATH that hands over a prepared archive. Catches: an archive that differs from the pin and is still extracted, and a matching archive that leaves no binary. Misses: that the real download works and that the pinned sha256 is the one of the real release | agent |
| Test seam of the workflow and config files: where do their tests go? | Through the files themselves, read as YAML or JSON: the workflows, dependabot.yml, zizmor.yml, Taskfile.yml and the two files of the OpenSpec lockfile. Catches: a removed or moved scan step, another trigger on the title check, a token step that names no repository, a missing cooldown, another exception in the config, an install of the OpenSpec CLI that is not from the lockfile, a check task without the scan. Misses: that GitHub runs the files as written | agent |
| Test seam of what GitHub runs: where do its tests go? | Not proven by a test. The pull request of this change shows the scan steps and the title check on the new trigger in a real run from a branch of the repo. The first push to main after the merge shows release-please with the limited token. The next beta release shows GoReleaser, the template publish and the fixture publish with no stored credential and with the login values in env | agent |

### Which scanner runs?

> zizmor 1.33.1

**Why:** The review of October names zizmor, its audits cover every kind of finding on the list, and the library pilot set this version for all six repos.

**Not chosen:**

- actionlint: It checks the syntax and the expressions of a workflow, and reports none of the findings of October

---

### How does CI get the scanner?

> A task downloads the release file for linux amd64 and checks it against a committed sha256 before it extracts anything

**Why:** It is the form of the library pilot. The cli has no general rule for a tool binary, and its one case, kind in the integration job, is installed the same way: exact version, checksum verified.

**Not chosen:**

- The official action of the scanner: The action downloads the scanner itself, so the repo would trust the action for the bytes, and a developer machine would need a second way
- A pip or cargo install at the exact version: The version is exact and the bytes are not: no checksum that the repo commits holds them

---

### Where in CI does the scan run?

> As steps of both jobs named Lint: in pr.yml after the docs-kit pin check, with the tests of the scanner config, and in ci.yml as the install and the scan

**Why:** Lint is the required check, two jobs carry that name, and neither may pass with a finding. The lint job of pr.yml already holds the other offline config gates as steps.

**Not chosen:**

- As steps of the lint job of pr.yml only: The push workflow has a second job with the required name Lint, and a check run of that name would then pass with a finding in the tree
- As a job of its own: The ruleset of main requires only Lint and the E2E check, so a new job would be red and would not block a merge until the owner edits the ruleset

---

### Where do the version and the sha256 of the scanner live?

> In Taskfile.yml, as two variables beside the tasks that use them

**Why:** It is the place of the library pilot, and the pin stands beside the only tasks that read it.

**Not chosen:**

- In a version file at the root, as the linter and the docs tool have: It would be a second form of the pin among the six repos of the hardening pass, and the file would need its own reader in the task

---

### Where are the scanner exceptions written?

> In one config file, .github/zizmor.yml, each with its reason in a comment

**Why:** One file shows everything that the repo accepts, and a shape test can hold it to exactly two rules.

**Not chosen:**

- As ignore comments on the lines of the workflows: The exceptions would be spread over five places, and a new ignore comment would look like any other comment in a review

---

### How is the docs-kit tag pin excepted?

> A pin policy for the docs-kit repository only: a ref is enough there, and every other action needs a full commit SHA

**Why:** The policy names what is accepted, one repository, and leaves the rule strict for everything else.

**Not chosen:**

- An ignore of the pin audit for docs.yml and release.yml: Every other action in those two files could then be pinned by tag unseen
- An ignore of the pin audit by file and line: The line numbers move with every edit of the files

---

### How is the trigger of the cascade gates excepted?

> An ignore of the trigger audit for the file cascade-gates.yml, in the config

**Why:** A spec of the repo requires that trigger in that one file, and the wiring check holds the file to one shape.

**Not chosen:**

- Turn the trigger audit off: The title check, or a new workflow, could then move to the unsafe trigger unseen
- An ignore by file and line: The line number moves with every edit of the file

---

### How is the token of the release App limited?

> The step names the owner, this repository, contents write and pull-requests write, as library does

**Why:** release-please pushes the release branch, makes the tag and the draft release (contents) and opens and labels the release pull request (pull-requests). Library has cut its releases with exactly this scope since October.

**Not chosen:**

- The step names the two permissions and no repository: The scanner is content, but the token still reaches every repository of the installation
- The step names this repository and no permission: The scanner still reports it, and the token keeps every permission of the App

---

### How do the docker login lines get the token and the actor?

> Through env: on the step, as two variables that the script quotes

**Why:** The value then reaches the shell as data, and the three lines keep their form.

**Not chosen:**

- Through the docker login action: One more third-party action in two jobs that hold packages write, for one line of shell

---

### How does CI install the OpenSpec CLI so that every package of it is fixed?

> A package.json with the one dependency at its exact version and its package-lock.json, in .github/openspec/, and npm ci in the two jobs

**Why:** A lockfile is what the audit asks for, npm ci refuses a tree that differs from it, and the folder lies under a path that needs a code owner review.

**Not chosen:**

- npm install -g of the package tarball with its integrity hash: The 65 packages that come with it would still float
- A copy of the package and its dependencies in the repo: About 67 packages of other people's code in the tree, and each bump a large diff

---

### Test seam of the workflow scan: where do its tests go?

> Through task workflows:scan, on small fixture trees and on the repository, with the real scanner at the pinned version and no network. Catches: a rule that stops refusing, an exception that stops holding, a finding in the repository, a scan with a scanner of another version. Misses: the audits that need the GitHub API, and the stricter levels

**Why:** The task is the one interface that CI and a developer use, and the real scanner is fast and needs no network, so nothing stands in for it.

---

### Test seam of the scanner install: where do its tests go?

> Through task workflows:scan:install, with a stand-in for curl on PATH that hands over a prepared archive. Catches: an archive that differs from the pin and is still extracted, and a matching archive that leaves no binary. Misses: that the real download works and that the pinned sha256 is the one of the real release

**Why:** The rule under test is the refusal before the extract, which needs a wrong archive that only a stand-in can hand over.

**Not chosen:**

- Through the same task with the real download: The test would need the network and a third-party server on every run, and the install step of CI makes the real download on every pull request anyway

---

### Test seam of the workflow and config files: where do their tests go?

> Through the files themselves, read as YAML or JSON: the workflows, dependabot.yml, zizmor.yml, Taskfile.yml and the two files of the OpenSpec lockfile. Catches: a removed or moved scan step, another trigger on the title check, a token step that names no repository, a missing cooldown, another exception in the config, an install of the OpenSpec CLI that is not from the lockfile, a check task without the scan. Misses: that GitHub runs the files as written

**Why:** The wiring check of the repo tests workflow files the same way, with the yq of the runner.

**Not chosen:**

- Only through the scan of the repository: The scanner does not see the repository of the App token, the types of the title check, the place of the scan steps or the content of the config file

---

### Test seam of what GitHub runs: where do its tests go?

> Not proven by a test. The pull request of this change shows the scan steps and the title check on the new trigger in a real run from a branch of the repo. The first push to main after the merge shows release-please with the limited token. The next beta release shows GoReleaser, the template publish and the fixture publish with no stored credential and with the login values in env

**Why:** No test of the repo can start a workflow, and each of the three real runs comes before 1.0.0.

**Not chosen:**

- A test repository in which the workflows run before the merge: It would need the release App, the release Environment and packages of its own, which is a project larger than this change

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| What does a caller of the scan use? | Three tasks: workflows:scan with an optional DIR for another tree, workflows:scan:install with a required DIR, and workflows:scan:test | agent |
| How does a caller tell a finding from a scanner that is missing? | The scan task refuses before it scans when the scanner on PATH is not the pinned version, and its message names the install task; a finding is the output of the scanner with a failed task | agent |
| What are the tasks, the files and the variables called? | The tasks workflows:scan, workflows:scan:install and workflows:scan:test; the pin ZIZMOR_VERSION and ZIZMOR_SHA256; the config .github/zizmor.yml; the test script .tasks/workflows-scan-test.sh with its trees under .tasks/workflows-scan/testdata/; the login variables GHCR_TOKEN and GHCR_USER; the lockfile folder .github/openspec/ | agent |
| Which spec holds the new rules? | workflow-security gets eight added requirements, and repo-automation gets the cooldown on Go modules | agent |
| Which local check tasks run the scan? | task check runs the scanner tests and the scan; task check:commit does not | agent |
| What does task openspec:install do after the change? | It installs the OpenSpec CLI for the developer as today, at the version that .github/openspec/package.json names, and holds no version of its own | agent |

### What does a caller of the scan use?

> Three tasks: workflows:scan with an optional DIR for another tree, workflows:scan:install with a required DIR, and workflows:scan:test

**Why:** It is the interface of the library pilot, so the six repos answer to the same three names.

**Not chosen:**

- One script with subcommands, which the tasks and CI call: The cli runs its other offline gates as tasks, and a second entry point would give the pin two readers

---

### How does a caller tell a finding from a scanner that is missing?

> The scan task refuses before it scans when the scanner on PATH is not the pinned version, and its message names the install task; a finding is the output of the scanner with a failed task

**Why:** A scan with another version can report other findings, so a wrong version must stop the task before it scans.

**Not chosen:**

- The scan task installs the scanner itself when it is missing: A check task would then download a binary on a developer machine with no word of the developer, and only for linux amd64

---

### What are the tasks, the files and the variables called?

> The tasks workflows:scan, workflows:scan:install and workflows:scan:test; the pin ZIZMOR_VERSION and ZIZMOR_SHA256; the config .github/zizmor.yml; the test script .tasks/workflows-scan-test.sh with its trees under .tasks/workflows-scan/testdata/; the login variables GHCR_TOKEN and GHCR_USER; the lockfile folder .github/openspec/

**Why:** The task names say what the task does and are those of the library pilot. The fixture trees stand under a testdata folder, which the test lock of the build covers. The lockfile folder lies under .github/, which needs a code owner review.

**Not chosen:**

- Names after the tool, such as zizmor:scan: A later change of the scanner would rename the tasks in six repos and in their docs

---

### Which spec holds the new rules?

> workflow-security gets eight added requirements, and repo-automation gets the cooldown on Go modules

**Why:** workflow-security is the home of the repository-wide rules on workflow tokens, and repo-automation holds every rule on Dependabot.

**Not chosen:**

- A new capability for the workflow scan: The rules on tokens in workflows would then stand in two capabilities, and workflow-security already holds the repository-wide ones

---

### Which local check tasks run the scan?

> task check runs the scanner tests and the scan; task check:commit does not

**Why:** task check is the full check before a change is finished, and CI runs the scan on every push and every pull request.

**Not chosen:**

- Both: Every commit of every build would then need the scanner on PATH, also for a change that touches no workflow

---

### What does task openspec:install do after the change?

> It installs the OpenSpec CLI for the developer as today, at the version that .github/openspec/package.json names, and holds no version of its own

**Why:** The version then has one home, and the lockfile binds what CI runs, which is what the scanner asks for.

**Not chosen:**

- It keeps its own version number, and a test holds it equal to the lockfile: Two places would name the version, and a bump would have to edit both
- It installs from the lockfile into a folder that the developer puts on PATH: Every developer and every agent session would have to change how the tool is found, in this repo only

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | Five slices: the scanner with its config, its tests and its install and test steps in CI; the checkouts; the release path (the login lines and the App token); the title check and the cooldown; the OpenSpec lockfile together with the scan of the repository in both Lint jobs and in task check | agent |

### How is the change cut into slices?

> Five slices: the scanner with its config, its tests and its install and test steps in CI; the checkouts; the release path (the login lines and the App token); the title check and the cooldown; the OpenSpec lockfile together with the scan of the repository in both Lint jobs and in task check

**Why:** Each fix slice starts from a scan that is red for exactly its kinds of finding and ends with none of them, and the scan of the repository is turned on with the last fix, so every slice ends green.

**Not chosen:**

- Two slices, as in library: the scanner, then every fix: The second slice would hold 25 fixes of five kinds in nine files, and a fault in one kind would hold back the others
