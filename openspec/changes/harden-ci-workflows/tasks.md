# Tasks

## 1. The scan task, its config and its tests

- [ ] 1.1 Add the tests: `.tasks/workflows-scan-test.sh` and its fixture trees under `.tasks/workflows-scan/testdata/`. They cover the scenarios "An action pinned by a tag is refused", "A dangerous trigger is refused", "A checkout that stores its credential is refused", "The actor name in script text is refused", "An App token with no permission named is refused", "A package installed outside a lockfile is refused", "A Dependabot entry with no cooldown is refused", "The docs-kit workflow at a release tag is accepted", "The cascade gates trigger is accepted", "The config holds no other exception", "No workflow carries an ignore comment", "The downloaded archive matches the pin", "The downloaded archive does not match the pin", "The scanner on PATH is another version" and "The pull request Lint job installs the scanner and runs the scanner tests". Verify: the script runs each case and prints one line for it.
- [ ] 1.2 `Taskfile.yml`: add the pin `ZIZMOR_VERSION` and `ZIZMOR_SHA256`, and the tasks `workflows:scan:install`, `workflows:scan` and `workflows:scan:test`, as the design gives them. Verify: `task workflows:scan:install DIR=<folder>` leaves `<folder>/zizmor`, and `<folder>/zizmor --version` prints the pinned version.
- [ ] 1.3 `.github/zizmor.yml`: add the config with the two exceptions, each with its reason in a comment. Verify: the cases of the two exceptions and of the config content pass.
- [ ] 1.4 `.github/workflows/pr.yml`, job `lint`: after the step "Verify the docs-kit pins agree", add the step that installs the scanner and puts its folder on the path, and the step that runs `task workflows:scan:test`. Verify: `task cascade:wiring:check` passes.
- [ ] 1.5 Gates: `task workflows:scan:test`, `task cascade:wiring:check`, `task lint`, `task check:commit` and `task test` pass.

## 2. No checkout stores its credential

- [ ] 2.1 Extend the tests in `.tasks/workflows-scan-test.sh`. They cover the scenario "No checkout of the repository stores its credential". Verify: the script runs the new case and prints one line for it.
- [ ] 2.2 `.github/workflows/`: set `persist-credentials: false` on the seventeen checkouts that lack it, in `cascade-task.yml`, `ci.yml`, `e2e-cluster.yml`, `labels.yml`, `pr.yml`, `publish-fixtures.yml` and `release.yml`. Change no other key of a checkout. Verify: the new case passes, and `task cascade:wiring:check` passes.
- [ ] 2.3 Gates: `task workflows:scan:test`, `task cascade:wiring:check`, `task lint`, `task check:commit` and `task test` pass.

## 3. The registry logins and the release App token

- [ ] 3.1 Extend the tests in `.tasks/workflows-scan-test.sh`. They cover the scenarios "No run step of the repository expands a secret or the actor name" and "The token step names one repository and two permissions". Verify: the script runs each new case and prints one line for it.
- [ ] 3.2 `.github/workflows/release.yml` and `.github/workflows/publish-fixtures.yml`: the three registry logins take the token and the user name from `env:`, as the design gives the step. Verify: the case of the run steps passes.
- [ ] 3.3 `.github/workflows/release.yml`, job `release-please`: the token step names `owner`, `repositories`, `permission-contents: write` and `permission-pull-requests: write`, and its comment says what the token may do. Verify: the case of the token step passes, and `task cascade:wiring:check` passes.
- [ ] 3.4 Gates: `task workflows:scan:test`, `task cascade:wiring:check`, `task lint`, `task check:commit` and `task test` pass.

## 4. The title check trigger and the cooldown on Go modules

- [ ] 4.1 Extend the tests in `.tasks/workflows-scan-test.sh`. They cover the scenarios "The title check has one trigger" and "The Go module entry has a cooldown". Verify: the script runs each new case and prints one line for it.
- [ ] 4.2 `.github/workflows/pr-title.yml`: run on `pull_request` with the same four types, and bring the comment of the job in line with the trigger. Verify: the case of the title check passes.
- [ ] 4.3 `.github/dependabot.yml`: give the `gomod` entry a cooldown of 7 days. Verify: the case of the Go module entry passes.
- [ ] 4.4 Gates: `task workflows:scan:test`, `task cascade:wiring:check`, `task lint`, `task check:commit` and `task test` pass.

## 5. The OpenSpec lockfile, and the scan of the repository in both Lint jobs

- [ ] 5.1 Extend the tests in `.tasks/workflows-scan-test.sh`. They cover the scenarios "The package file names one exact version and the lockfile agrees", "The OpenSpec jobs install from the lockfile", "The install task reads the version from the package file", "The repository has no finding", "The pull request Lint job scans the repository", "The push Lint job installs the scanner and scans the repository" and "The check task runs the scanner tests and the scan". Verify: the script runs each new case and prints one line for it.
- [ ] 5.2 `.github/openspec/`: add `package.json` with the one dependency `@fission-ai/openspec` at `2.1.1`, and write `package-lock.json` with `npm install --package-lock-only --ignore-scripts`. `.gitignore`: ignore `/.github/openspec/node_modules/`. Verify: `npm ci --ignore-scripts --prefix .github/openspec` passes, and `.github/openspec/node_modules/.bin/openspec --version` prints `2.1.1`.
- [ ] 5.3 `.github/workflows/ci.yml` and `.github/workflows/pr.yml`, job `openspec`: install the OpenSpec CLI with `npm ci` from the lockfile and put its folder on the path, as the design gives the step. Verify: the case of the OpenSpec jobs passes.
- [ ] 5.4 `Taskfile.yml`: the `openspec:install` task reads the version from `.github/openspec/package.json`. Verify: the case of the install task passes.
- [ ] 5.5 `.github/workflows/pr.yml`, job `lint`: after the step that runs `task workflows:scan:test`, add the step that runs `task workflows:scan`. `.github/workflows/ci.yml`, job `lint`: after the step "Verify the docs-kit pins agree", add the Task step, the step that installs the scanner and the step that runs `task workflows:scan`. Verify: the cases of the two `Lint` jobs pass, and `task cascade:wiring:check` passes.
- [ ] 5.6 `Taskfile.yml`: the `check` task runs `workflows:scan:test` and `workflows:scan`, and its description names them. Verify: the case of the check task passes.
- [ ] 5.7 Gates: `task workflows:scan`, `task workflows:scan:test`, `task cascade:wiring:check`, `task lint` and `task check` pass.
