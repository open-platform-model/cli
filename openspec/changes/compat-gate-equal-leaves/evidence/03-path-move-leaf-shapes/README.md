# Runnable check: which leaf shapes pass a move of the import path

Run on 2026-12-13, in the fix round after the first verify of the build, on the code of the change
(commit `b5dd1b7c`, the strict rule in place).

## Question

The verify of the build found one leaf that is still refused when the schema moves to another import
path with no other change: a leaf with a default whose type comes from the moved schema. The owner
chose to narrow the text of the plan, and not to widen the rule. Which other leaf shapes are still
refused under a path move, so that the narrowed text is true?

## Setup

- `path_move_shapes_test.go.txt`: a throwaway test of the publish package. It uses the fixture of the
  gate tests of this change: two schema modules that hold the same name type under two module paths,
  `example.com/schema@v2` and `example.com/schema@v1`. The name type holds a pattern and two length
  validators (`strings.MinRunes(1)`, `strings.MaxRunes(63)`).
- For each shape, the predecessor build and the next build hold the same extra field `x` in `spec`.
  The only change between the two builds is the import path of the schema. The gate runs on the next
  build, with the in-process registry of the gate tests. Nothing leaves the machine.

## Run

From the root of a cli checkout at the commit above:

```sh
cp <this folder>/path_move_shapes_test.go.txt internal/publish/zz_probe_test.go
go test ./internal/publish -run TestZZProbeShapes -v -count=1
```

Remove the `zz_probe_test.go` file afterwards. The check ran in a detached worktree outside the
repo, which was removed.

## Outcome

Log: `path-move-shapes.txt`, one line for each shape.

| Shape of the field | Verdict |
| --- | --- |
| `x: string` (control, not typed by the schema) | GO |
| `x: c.#NameType` | GO |
| `x?: c.#NameType` | GO |
| `x!: c.#NameType` | GO |
| `x: c.#NameType & =~"^a"` | GO |
| `x: c.#NameType \| int` | GO |
| `x: c.#NameType \| null` | GO |
| `x: {n: c.#NameType}` | GO |
| `x: {[string]: c.#NameType}` | GO |
| `x: *"a" \| c.#NameType` | refused, `domain narrowed` at `spec.x` |
| `x?: *"a" \| c.#NameType` | refused, `domain narrowed` at `spec.x` |
| `x: *"a" \| string` (a default of a builtin type) | GO |
| `x: *c.#NameType \| int` | refused, `default changed` and `domain narrowed` at `spec.x` |
| `x: [...c.#NameType]` | GO |
| `x: [c.#NameType, c.#NameType]` | GO |
| `x: *["a"] \| [...c.#NameType]` | GO |
| `x: [*"a" \| c.#NameType]` | refused, `domain narrowed` at `spec.x[0]` |
| `x: {a: c.#NameType} \| int` | refused, `domain narrowed` at `spec.x` |
| `x: {a?: c.#NameType} \| int` | refused, `domain narrowed` at `spec.x` |
| `x: {[string]: c.#NameType} \| int` | refused, `domain narrowed` at `spec.x` |
| `x: [...c.#NameType] \| int` | GO |
| `x: {n: *"a" \| c.#NameType}` | refused, `domain narrowed` at `spec.x.n` |

Every refusal carries the same error text as the false refusal that this change repairs for plain
leaves: `does not satisfy strings.MinRunes(1)`.

What the runs show:

- A leaf that the equal-value rule covers passes the move: a plain leaf of the moved type, also as an
  optional or a required field, with one more constraint, in a disjunction with another scalar, and
  as a field of a nested struct.
- A leaf with a default whose type is the moved name type is still refused, at every depth: as a
  field, as an optional field, as a field of a nested struct and as an element of a closed list. With
  the moved type as the default branch, `default changed` is reported too.
- A disjunction with a struct branch that holds the moved name type is still refused.
- The lists that were tried pass: an open list, a closed list, a list with a default and a
  disjunction with a list branch.

The same test on the code before the fix (commit `ab002f8f`, the tests commit, which holds the fixture
and the unchanged comparator), log `path-move-shapes-unchanged-code.txt`: every shape that is refused
above was reported at `spec.x` there too, with the same kinds. So the fix made no shape worse. The
fix cleared the plain leaves (the second to the eighth row) and the closed list of the moved type.
In that log every build is refused, because the two leaves of the fixture itself are reported; read
the lines for `spec.x`.

Limits of the check: one type was tried, a name type with length validators. A moved type with no
builtin validator was not tried.
