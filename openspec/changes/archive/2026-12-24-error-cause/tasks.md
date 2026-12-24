## 1. Print the causes of a wrapped error

Seam: `GroupedErrorsFromError` in `pkg/errors`.
Evidence: none.

- [x] 1.1 Add tests for the scenarios "A missing embed file", "Errors that differ only in their cause" and "A message that already states its cause"
- [x] 1.2 Append the wrapped causes to the grouped message
- [x] 1.3 Run `task check:commit` and `task test:unit`
