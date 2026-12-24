## 1. Scaffold names, version and nesting, parents, values hint

Seam: `scaffold.ValidateNewModulePath`, `scaffold.Reidentify`, `opm module init`, `instinit.Write`, `render.FromInstanceFile`.
Evidence: none.

- [x] 1.1 Add tests for the new scenarios
- [x] 1.2 Refuse the names, start at the path major and do not nest
- [x] 1.3 Create the parents of the instance directory
- [x] 1.4 Add the override hint
- [x] 1.5 Run `task check:commit` and `task test:unit`
