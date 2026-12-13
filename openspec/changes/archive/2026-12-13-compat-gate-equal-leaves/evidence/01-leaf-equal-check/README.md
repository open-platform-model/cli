# Runnable check: which equal-leaf rule is safe

## Hypothesis

A leaf step that also accepts two leaves that are equal in value removes the false refusals of the compatibility gate, and lets through no change that the gate refuses today.

Two forms of the rule were run:

- The first rule: the two leaves are equal by CUE's `Equals`, and both have a default or neither has one.
- The strict rule: neither leaf is an error, neither has a default, neither has a struct or a list in its kind, and the two are equal by `Equals`.

## Setup

- A copy of the cli tree at commit `1bf78417` (`main`), CUE Go SDK `v0.17.1`.
- `leaf_pairs_test.go.txt`: a throwaway test of the comparator package. It compiles pairs of definitions in one CUE context, as the package tests do, and logs for each pair what the leaf step sees and what `Check` reports.
- `gate_check_test.go.txt`: a throwaway test of the publish package. It pushes a predecessor catalog and two schema modules into the in-process registry that the gate tests already use, then runs the gate on the next build. The two schema modules hold the same name type under two module paths, `example.com/schema@v2` and `example.com/schema@v1`.
- `first-rule.diff` and `strict-rule.diff`: the two forms of the rule, as diffs of `internal/compat/compat.go`.
- The real case: the first-party catalog with its source moved from `opmodel.dev/core@v2` to `opmodel.dev/core@v1`, checked with `opm catalog publish <src> --dry-run --version 4.9.0` against the published history. A dry run pushes nothing.

## Run

From the root of a cli checkout at the commit above:

```sh
cp <this folder>/leaf_pairs_test.go.txt internal/compat/zz_check_test.go
cp <this folder>/gate_check_test.go.txt internal/publish/zz_check_test.go
go test ./internal/compat -run TestZZPairs -v -count=1
go test ./internal/publish -run TestZZGate -v -count=1
git apply <this folder>/strict-rule.diff     # or first-rule.diff
go test ./internal/compat -run TestZZPairs -v -count=1
go test ./internal/publish -run TestZZGate -v -count=1
go test ./internal/compat/... ./internal/publish/... -count=1
```

Remove the two `zz_check_test.go` files and the diff afterwards.

## Outcome

Logs: `leaf-pairs-*.txt` (one for each form of the code), `gate-*.txt`, `packages-*.txt`, `real-catalog-*.txt`.

The defect on the unchanged code:

- At the comparator: a name type that is unified with itself, and a length bound that is written twice, are reported as `domain narrowed`. The two values are equal.
- At the gate: the same member typed against the same schema under another module path is refused at two leaves, with the same error text as the real catalog (`does not satisfy strings.MinRunes(1)`). A name type unified with itself is refused too.
- The real catalog: `36 compared, 2 refused`.

The first rule is not safe. It passes every existing test of the two packages (`packages-first-rule.txt`), and it accepts eleven real changes that the gate refuses today (`leaf-pairs-first-rule.txt`, the lines marked "only the first rule"):

- A defaulted option list that loses an option (`*"a" | "b" | "c"` to `*"a" | "b"`), a defaulted string that becomes an option list, a defaulted integer that gains a bound. `Equals` compares only the defaults of two defaulted values.
- A pattern type or an optional field type that is narrowed inside a branch of a struct disjunction. `Equals` ignores optional fields and patterns.
- Every changed expression that is not yet complete (an interpolation, arithmetic, `len`, a conditional). `Equals` treats all errors as equal.

The strict rule holds:

- It turns exactly two refusals of today into an accept, and both are harmless: the self-unified name type and the length bound written twice (`leaf-pairs-strict-rule.txt`).
- Every real narrowing of the table stays refused, the eleven above included.
- At the gate, the schema path move and the self-unified name type pass; a removed option, a tighter regular expression and a default made concrete are refused, each with the path move in place (`gate-strict-rule.txt`).
- The existing tests of the two packages pass (`packages-strict-rule.txt`).
- The real moved catalog: `36 compared, 0 refused`, `GO` (`real-catalog-strict-rule.txt`).

What the strict rule does not cover, by design: a defaulted leaf that is rewritten to the same value (`*"a" | T` to `*"a" | (T & T)`) and the operands of a constraint in another order are still refused, as they are today.

What the source of CUE `v0.17.1` says, which explains the runs:

- `cue/types.go`, `Value.Equals`: "Equals reports whether two values are equal, ignoring optional fields. The result is undefined for incomplete values." It calls the equality of `internal/core/adt/equality.go` with no flag.
- With no flag, `Equal` first takes the default of each value, so two defaulted values are compared by their defaults alone.
- With no flag, `equalVertex` compares neither optional fields nor whether a struct or a list is closed.
- `equalTerminal` holds any two errors for equal ("All errors are logically the same"). It compares basic types by kind, bounds by operator and value, builtin validators by builtin and arguments, and conjunctions and disjunctions operand by operand in their order.

Where the import path case can be tested: the tests of the comparator package compile strings, and a compiled string cannot import a module (`package "example.com/schema@v1" imported but not defined`). The gate tests can: they already push builds into an in-process registry, so the case stands there with no outside registry.

One finding outside the hypothesis, the same before and after: when a dependency narrows a type behind an unchanged import path, the member text is unchanged and the gate accepts the build (`gate-*.txt`, the last case). The gate reads a reference to an imported definition as the reference, not as its value.

Hypothesis refuted for the first rule, held for the strict rule. Evidence: the first rule lets `*"a" | "b" | "c"` to `*"a" | "b"` through with no report; the strict rule reports it as `domain narrowed` and still clears the real catalog.
