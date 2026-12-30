## 1. What the controller does

Seam: RecordFromCluster; CommandOutput

- [ ] 1.1 Read `status.prune` into the record, with `spec.prune` when it is absent, what decided, and whether the controller has looked at the last change.
- [ ] 1.2 Use it in the question, the dry run, the wait and the closing lines of a controller-managed delete.
- [ ] 1.3 Use it in `instance diff`, in the dry run of a controller-managed apply, and in the refusals of `--no-prune` and of an empty render.
- [ ] 1.4 Say it in the help. Gates: `task lint`, `task test:unit`.

## 2. The warnings

Seam: CommandOutput

- [ ] 2.1 Read the two annotations of a Namespace, with no error when it cannot be read.
- [ ] 2.2 Warn in `instance apply` and `module apply`, for a suspended namespace and before objects are removed that the annotation protects.
- [ ] 2.3 Name both in the question of a delete of an app the CLI owns, and warn when it asks nothing.
- [ ] 2.4 Say it in the help. Gates: `task lint`, `task test:unit`.
