package kubernetes

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
)

func TestPrintedField(t *testing.T) {
	for path, want := range map[string]string{
		`.spec.replicas`: `.spec.replicas`,
		`.spec.template.spec.containers[name="web"].image`: `.spec.template.spec.containers[name="web"].image`,
		`.spec.ports[port=80,protocol="TCP"]`:              `.spec.ports[port=80,protocol="TCP"]`,
		`.spec.tokens[="s3cret"]`:                          `.spec.tokens[an entry]`,
		`.spec.pins[=1234]`:                                `.spec.pins[an entry]`,
		`.spec.tokens[="s3[=\"cret\"]"]`:                   `.spec.tokens[an entry]`,
		`.spec.tokens[ = "s3cret"]`:                        `.spec.tokens[an entry]`,
		`.spec.users[name="a"].tokens[="s3cret"]`:          `.spec.users[name="a"].tokens[an entry]`,
		`.spec.env[name="a[=b"].value`:                     `.spec.env[name="a[=b"].value`,
		`.spec.env[name="a\"[=b"].value`:                   `.spec.env[name="a\"[=b"].value`,
		`.spec.users[name="a\"b"].tokens[="s3cret"]`:       `.spec.users[name="a\"b"].tokens[an entry]`,
		`.metadata.labels.a"b[="s3cret"]`:                  `.metadata.labels.a"b[an entry]`,
		`.spec.tokens[an entry]`:                           `.spec.tokens[an entry]`,
	} {
		assert.Equal(t, want, printedField(path))
	}
}

// The value of a list entry can be a password, and the output of an apply
// stands in the log of a pipeline.
func TestNoLineHoldsTheValueOfAListEntry(t *testing.T) {
	const path, printed = `.spec.tokens[="s3cret"]`, ".spec.tokens[an entry]"
	held := fieldowner.TakenField{Manager: "kubectl-edit", Field: path}
	taken := TakenOver{Kind: "Vault", Name: "shop", Fields: []fieldowner.TakenField{held}}
	unsure := taken
	unsure.Unsure = true
	left := LeftAlone{Kind: "Vault", Name: "shop", Fields: []string{path}, Ignored: []string{path}}

	lines := slices.Concat(
		taken.TookLines(), taken.WouldTakeLines(), taken.DiffLines(true), taken.DiffLines(false),
		taken.OwnershipLines(), unsure.OwnershipLines(), taken.LostApplyLines(),
		left.Lines(), left.Warnings(),
		[]string{HeldByText(held), (&keptFieldError{err: errors.New("refused"), fields: left.Fields}).Error()},
	)

	assert.Len(t, lines, 11)
	for _, line := range lines {
		assert.Contains(t, line, printed)
		assert.NotContains(t, line, "s3cret")
	}
}
