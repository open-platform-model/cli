package output

import "regexp"

// requestAroundUnreachable is what net/http and the callers put before the
// words of a cluster that gave no answer: the read they were doing and the
// request. A structured value writes the quotes of the request with a
// backslash.
var requestAroundUnreachable = regexp.MustCompile(
	`(?:reading cluster Platform: )?(?:Get|Post|Put|Patch|Delete) \\*"[^"]*": (cannot reach the cluster at )`)

// Plain is text without the request in front of "cannot reach the cluster",
// so that an unreachable cluster reads the same in every command.
func Plain(text string) string {
	return requestAroundUnreachable.ReplaceAllString(text, "$1")
}
