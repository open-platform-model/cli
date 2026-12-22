## 1. Name the missing registry

Seam: the cobra commands and `runControllerInstall`, against a central registry that serves nothing.
Evidence: none.

- [x] 1.1 Add tests for the scenarios "Install with no registry configured", "A module or template lookup with no registry configured" and "No registry configured" of registry check
- [x] 1.2 Mark a refusal of an empty listing, and turn it into the no-registry error in each command
- [x] 1.3 Run `task lint`, `task test:unit` and `task openspec:check`
