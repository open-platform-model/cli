## MODIFIED Requirements

### Requirement: A .github change reaches the cli only through a pin pull request

A `.github` change SHALL reach this repository only through a pull request titled `ci(deps): pin the cascade to .github <first 7 of the SHA>` that moves every reference together, or in one squash commit with a change of a cascade file whose checksum the org workflow repo records. `.github/dependabot.yml` SHALL ignore `open-platform-model/.github*` for `github-actions`.

**Source**: owner decision 24 and the supervisor's extension to the reusable workflows and the resolver checkout; owner decision 29; workspace RELEASING.md, sections "Pinning the cascade code", "Two-job split" and "Moving the cascade pin"; Phase 3 wiring contract (version 3.1) §2.4 and §10.1 items 2, 3, 6 and 7; `open-platform-model/.github` README at `6df4000`, "The wiring check".

#### Scenario: A .github change arrives as one pin pull request
- **WHEN** a `.github` change reaches this repository with no change of a recorded cascade file
- **THEN** it arrives only through a pull request titled `ci(deps): pin the cascade to .github <first 7 of the SHA>` that moves every reference together

#### Scenario: The pinned commit records the tree's cascade files
- **WHEN** the full set of `task -x deps:cascade:test` runs
- **THEN** it reads the pinned SHA from the workflows and the checksums that the org workflow repo records for this repository at that commit, and it fails naming the file when one checksum differs from the file in the tree
