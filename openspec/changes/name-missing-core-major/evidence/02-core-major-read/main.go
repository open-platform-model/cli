// Runnable check: the loop of coreMajorOf, copied from internal/modref, over
// the dependency list of a release that lists two core majors. It counts the
// answers of 1000 runs of the loop.
package main

import (
	"fmt"
	"strings"
)

const corePath = "opmodel.dev/core"

// coreMajor is the loop of coreMajorOf: the first core entry that the range
// over the map gives.
func coreMajor(deps map[string]struct{}) string {
	for dep := range deps {
		if p, m, ok := strings.Cut(dep, "@"); ok && p == corePath {
			return m
		}
	}
	return ""
}

func main() {
	deps := map[string]struct{}{
		"opmodel.dev/catalogs/opm@v4": {},
		"opmodel.dev/core@v1":         {},
		"opmodel.dev/core@v2":         {},
	}
	counts := map[string]int{}
	for i := 0; i < 1000; i++ {
		counts[coreMajor(deps)]++
	}
	fmt.Printf("v1: %d\nv2: %d\n", counts["v1"], counts["v2"])
}
