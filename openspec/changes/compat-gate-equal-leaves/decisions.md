# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### How much of the leaf comparison does this change repair?

> Only the false refusal of a leaf that holds the same plain value: one more rule in the leaf step

**Doubt:** Two harmless rewrites are still refused, a defaulted leaf rewritten to the same value and the operands of a constraint in another order, so another catalog author can still meet a false refusal.

### Which leaves does the new rule accept as unchanged?

> The strict rule: neither leaf is an error, neither has a default, neither has a struct or a list in its kind, and the two are equal

**Doubt:** The documentation of CUE calls the result of its value equality undefined for values that are not concrete, so a later CUE version could answer another way for a constraint, and the table tests pin only the classes that they list.

### What does this change do about a dependency that narrows a type behind an unchanged import path?

> Nothing: the gap is named in the design and reported for the release work

**Doubt:** A later release of core on the same import path that narrows a name type passes the catalog gate unseen, and if that happens before the gap has a change of its own, a published contract breaks with no refusal.

### Which seam proves that the real first-party catalog passes the gate after its move?

> Not proven by a test: the dry run of the real moved catalog in the evidence reports 0 refused, and the dry run of the catalog with the released cli shows it again before the catalog releases

**Doubt:** The moved catalog was run against the strict rule once, by hand, at one commit of the catalog, so a member that changes before the catalog releases is first seen by the dry run of the release work.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| How does the first-party catalog get past the false refusal of the compatibility gate? | The gate is fixed first: one cli beta, still on core major 2, with the small fix; then the catalog pins that cli and moves | owner |
| How much of the leaf comparison does this change repair? | Only the false refusal of a leaf that holds the same plain value: one more rule in the leaf step | agent |
| Which leaves does the new rule accept as unchanged? | The strict rule: neither leaf is an error, neither has a default, neither has a struct or a list in its kind, and the two are equal | agent |
| What does this change do about a dependency that narrows a type behind an unchanged import path? | Nothing: the gap is named in the design and reported for the release work | agent |

### How does the first-party catalog get past the false refusal of the compatibility gate?

> The gate is fixed first: one cli beta, still on core major 2, with the small fix; then the catalog pins that cli and moves

**Why:** recommendation: The fix is small and belongs to the cli alone, and the false refusal hits any catalog author who makes the same move.

**Not chosen:**

- The catalog moves on a prerelease line first, and the gate is fixed inside the move of the cli: The catalog needs prerelease settings that it does not have, and three betas depend on a release candidate
- The catalog moves last, after the tools, with the fixed cli: It rests on the kernel working on a graph that holds both core majors, which nobody has run

---

### How much of the leaf comparison does this change repair?

> Only the false refusal of a leaf that holds the same plain value: one more rule in the leaf step

**Why:** The owner asked for the small fix first. The rule covers the case that blocks the catalog and the general case of an equal rewrite, and it leaves every other verdict as it is. The wider comparison is a follow-up of the release work.

**Not chosen:**

- A leaf comparison that knows the validators: it also accepts operands in another order and defaulted leaves, and it finds the narrowings that the subsumption check misses: It is a new comparison of 30 to 60 lines with the highest risk of a missed narrowing, it needs a design of its own, and the catalog waits for this release
- Compare the leaves with their imports written out, as text: It still refuses a name type that is unified with itself, and the source records that writing out the imports of a member fails on a hidden helper of core

---

### Which leaves does the new rule accept as unchanged?

> The strict rule: neither leaf is an error, neither has a default, neither has a struct or a list in its kind, and the two are equal

**Why:** The strict rule clears both false refusals of the real catalog and turns no refusal of a real change into an accept. A wrong accept breaks every module that is compiled against the published contract; a false refusal that stays costs an author a rewrite.

**Not chosen:**

- The first rule: the two leaves are equal, and both have a default or neither has one: It accepts eleven real changes of the check that the gate refuses today, such as a defaulted option list that loses an option, and no existing test fails on it

---

### What does this change do about a dependency that narrows a type behind an unchanged import path?

> Nothing: the gap is named in the design and reported for the release work

**Why:** The gap exists before and after this change, and the new rule compares values where the path moved, so it makes the gap no wider. Its repair is a scope decision of the owner.

**Not chosen:**

- Close it here: compare the value behind an imported reference: It changes the whole-member fast path and every leaf with an import, which is a wider change than the owner asked for, with its own risk of false refusals

---

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| A leaf that holds the same plain scalar value on both sides reports nothing | public-contract | The rule decides that a changed leaf is no narrowing, so a wrong rule lets a catalog release break the modules that are compiled against the published contract. | agent |
| The equal-value rule applies to no leaf with a default, an error, a struct or a list | public-contract | The value equality of CUE is blind in these four cases, so without this limit a real narrowing of a published contract passes the gate with no report. | agent |
| Catalog publish judges a member by its values when its schema moves to another import path | public-contract | The verdict of the publish command decides whether a catalog release is refused or goes out, and catalog authors and their release jobs rely on it. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Where does the fix live? | In the comparator package of the cli, internal/compat, in the leaf step of the walk | rule |
| Does the whole-member fast path of the gate change too? | No: only the leaf step changes | agent |
| Test seam of the equal-value rule: where do its tests go? | The comparator: compat.Check on pairs of definitions that are compiled from strings in one CUE context. Catches: which leaf pairs report nothing, that every real narrowing of the table is still reported, and each case of the limit. Misses: values that two module builds load, and the fast path of the gate. Outside systems: none | agent |
| Test seam of the gate verdict: where do the tests of the import path move go? | The publish gate: publish.Run on a catalog tree, with a predecessor build and two schema modules pushed into the in-process registry of the gate tests. Catches: that the path move alone passes, that a rewrite to the same value passes, and that a real narrowing beside the path move is refused with only its own path. Misses: the command line with its exit code, the real catalog and the public registry. Outside systems: the registry is the in-process one that the gate tests use | agent |
| Which seam proves that the real first-party catalog passes the gate after its move? | Not proven by a test: the dry run of the real moved catalog in the evidence reports 0 refused, and the dry run of the catalog with the released cli shows it again before the catalog releases | agent |

### Where does the fix live?

> In the comparator package of the cli, internal/compat, in the leaf step of the walk

**Why:** The spec says that the comparison walk is owned by the cli. The rule of the repo guide names the kernel, the built platform value, matching and transformer execution; it names no comparison of catalog builds, and the constitution holds no rule on the place of the comparator.

---

### Does the whole-member fast path of the gate change too?

> No: only the leaf step changes

**Why:** With the new rule the walk gives the right verdict for every member of the real catalog, and the fast path stays the plain text compare that it is.

**Not chosen:**

- Yes: the fast path also ignores the import lines: Another import path can hold other types, so a text compare that ignores it could pass a real change; the walk already clears every member whose values are equal

---

### Test seam of the equal-value rule: where do its tests go?

> The comparator: compat.Check on pairs of definitions that are compiled from strings in one CUE context. Catches: which leaf pairs report nothing, that every real narrowing of the table is still reported, and each case of the limit. Misses: values that two module builds load, and the fast path of the gate. Outside systems: none

**Why:** The package tests every rule of the walk at this seam, in one table.

---

### Test seam of the gate verdict: where do the tests of the import path move go?

> The publish gate: publish.Run on a catalog tree, with a predecessor build and two schema modules pushed into the in-process registry of the gate tests. Catches: that the path move alone passes, that a rewrite to the same value passes, and that a real narrowing beside the path move is refused with only its own path. Misses: the command line with its exit code, the real catalog and the public registry. Outside systems: the registry is the in-process one that the gate tests use

**Why:** The gate tests already publish builds into that registry, and one existing test pushes a build with a dependency the same way.

---

### Which seam proves that the real first-party catalog passes the gate after its move?

> Not proven by a test: the dry run of the real moved catalog in the evidence reports 0 refused, and the dry run of the catalog with the released cli shows it again before the catalog releases

**Why:** The fixture reproduces the refusal with the same error text as the real catalog, and the real case was run by hand against the strict rule.

**Not chosen:**

- A test that loads the real catalog and the public registry: It needs the network and a checkout of another repo; the real-tree test that exists skips without them, so it would prove nothing in CI

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| What form does the rule take in the code? | One unexported function beside the byte-equality function, called after it in the leaf step; Check and CheckAtLevel keep their signatures and their results | agent |
| Where do the new tests and their fixture live? | New rows in the table test of the comparator, and gate tests beside the existing ones with the schema modules as a helper of the same test file | agent |

### What form does the rule take in the code?

> One unexported function beside the byte-equality function, called after it in the leaf step; Check and CheckAtLevel keep their signatures and their results

**Why:** A caller of the comparator learns nothing new: the same call reports fewer false violations. The limit of the rule stands in one place, with its reason.

**Not chosen:**

- The rule is folded into the byte-equality function: That function has one meaning, the same text, and its name and its comment would no longer be true

---

### Where do the new tests and their fixture live?

> New rows in the table test of the comparator, and gate tests beside the existing ones with the schema modules as a helper of the same test file

**Why:** A reader finds the new cases beside the ones they extend, in the style of each package.

**Not chosen:**

- A fixture tree under a testdata folder: The gate tests build their fixtures as maps of strings in Go, and a tree would be the only one of its kind in the package

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | One slice: the rule with its limit, proven at the comparator and at the gate | agent |

### How is the change cut into slices?

> One slice: the rule with its limit, proven at the comparator and at the gate

**Why:** One behaviour changes. Its guard tests belong before its code, in the same slice, and the gate case is the reason for the change.

**Not chosen:**

- Two slices: the rule at the comparator first, then tests only at the gate: The second slice would change no behaviour, and between the two the case that blocks the catalog would stand unproven at the seam where it fails today
