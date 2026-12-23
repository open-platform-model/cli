## 1. Read `--instance-name` on build and apply

Seam: the cobra commands `module build` and `module apply`, against a local module that stops at synthesis.
Evidence: none.

- [x] 1.1 Add tests for the scenarios "Deprecated alias names the instance" and "Both spellings together are refused"
- [x] 1.2 Share the `--name` flag setup of `module vet` with `module build` and `module apply`
- [x] 1.3 Run `task lint`, `task test:unit` and `task openspec:check`
