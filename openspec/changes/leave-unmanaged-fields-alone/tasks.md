# Tasks

## 1. Leave named fields alone

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Add `leaveUnmanaged` and use it in the check before the first write, the apply, the takeover, the diff and the disk guard
- [x] 1.3 Read again, and leave out an object that cannot be read
- [x] 1.4 Print the lines in the apply, the dry run and the diff
- [ ] 1.5 Drop a warning about a line that another object of the component can follow
- [ ] 1.6 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
