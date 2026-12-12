# Reader notes: npm @fission-ai/openspec 2.1.1

Written by the session on 2026-12-12, from the sheet, the npm registry and the GitHub API. No
separate reader agent ran. The library is not new to the repo: CI and `task openspec:install`
install this version today. The change keeps the version and adds a lockfile for it.

- Flag "Maintainers: 1": real. npm names one maintainer of the package. The repo already depends on
  the package in every OpenSpec check, so the change adds no new trust. The lockfile narrows it: the
  65 packages that come with it are then fixed by their checksums.
- Look-alike name: none found. The package belongs to the scope of the GitHub project
  `Fission-AI/OpenSpec`, which is not archived and holds a `SECURITY.md`.
- Install scripts: none on the sheet, and no package of the trial lockfile has one. CI installs with
  `--ignore-scripts` as before.
