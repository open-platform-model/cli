# Tasks

## 1. Say it in the dry run and in the diff

Seam: the apply workflow and `executeInstanceDiff` against a fake cluster.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster.

- [ ] 1.1 Add tests for the scenarios of the deltas
- [ ] 1.2 Split the plan of `TakeOverRefused` from its sending
- [ ] 1.3 Print the plan in the dry run and count the objects as applied
- [ ] 1.4 Print it in the diff, for both owners of an instance
- [ ] 1.5 Run `task check:commit`, `task test:unit` and `task cite-lint`
