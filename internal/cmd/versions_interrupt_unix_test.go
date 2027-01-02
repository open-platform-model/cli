//go:build unix

package cmd

import (
	"context"
	"net/http"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

func TestApply_RemembersAVersionThatWasInterrupted(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			c := newVersionsCluster(t)
			c.applied(false, object{"port": 80})
			c.interruptAt(shopService, interrupts(t, sig))

			code, said := c.apply(c.files(object{"port": 8080}), apply.Options{Wait: true})

			assert.Equal(t, opmexit.ExitGeneralError, code, said)
			c.requireNumbers(1, 2)
			assert.Equal(t, object{"port": int64(8080)}, c.entry(2)["values"])
			assert.NotContains(t, c.entry(2), "healthyAt")
		})
	}
}

// interruptAt interrupts the command once, while it writes to path.
func (c *versionsCluster) interruptAt(path string, interrupt func()) {
	c.before = func(w change) int {
		if w.path == path && interrupt != nil {
			interrupt()
			interrupt = nil
		}
		return 0
	}
}

func TestRollback_Interrupted(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		for name, path := range map[string]string{"after the first object": shopService, "after the last object": shopDeployment, "during the record": shopPath} {
			t.Run(sig.String()+" "+name, func(t *testing.T) {
				c := newVersionsCluster(t)
				c.remembers(object{"port": 80, "image": object{"tag": "1"}}, object{"port": 8080, "image": object{"tag": "2"}})
				c.interruptAt(path, interrupts(t, sig))

				code, said := c.rollback("1")

				assert.Equal(t, opmexit.ExitGeneralError, code, said)
				assert.Contains(t, said, "interrupted")
				c.assertFinishedByTheSameCommand(said)
			})
		}
	}
}

// Everything is applied by then, and only the look at the health is missing.
func TestRollback_InterruptedWhileItWaits(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80, "image": object{"tag": "1"}}, object{"port": 8080, "image": object{"tag": "2"}})
	c.down[shopDeployment] = true
	interrupt := interrupts(t, syscall.SIGINT)
	c.answer = func(method, path string) int {
		list, _ := c.at("status")["revisions"].([]any)
		if method == http.MethodGet && path == shopDeployment && len(list) == 3 && interrupt != nil {
			interrupt()
			interrupt = nil
		}
		return 0
	}

	code, said := c.rollback("1")

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Contains(t, said, "interrupted")
	delete(c.down, shopDeployment)
	c.assertFinishedByTheSameCommand(said)
}

func TestRollback_InterruptedWithoutANumber(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3))
	c.neverHealthy(3)
	c.interruptAt(shopService, interrupts(t, syscall.SIGINT))

	code, said := c.rollback()

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Contains(t, said, "interrupted")
	c.assertFinishedWithoutANumber()
}

// Nothing is written before the second build is done.
func TestApply_InterruptedDuringTheSecondBuild(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		for name, gives := range map[string]bool{"the build stops": false, "the build goes on": true} {
			t.Run(sig.String()+" "+name, func(t *testing.T) {
				c := newCheckedCluster(t)
				c.remembers(web(1))
				before := c.snapshot()
				interrupt := interrupts(t, sig)
				c.alone = func(ctx context.Context, version revisions.Revision) (*render.Result, error) {
					interrupt()
					if gives {
						return c.plain(version), nil
					}
					return nil, ctx.Err()
				}

				code, said := c.apply(c.files(web(2)), apply.Options{})

				assert.Equal(t, opmexit.ExitGeneralError, code, said)
				assert.Contains(t, said, "interrupted")
				assert.NotContains(t, said, "context canceled")
				assert.Len(t, c.second, 1)
				c.assertUntouched(before)
			})
		}
	}
}
