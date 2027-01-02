package kubernetes

import "strings"

// printedField is a field path as OPM prints it. A list without keys names an
// entry by its value, such as .spec.tokens[="abc"], and that can be a password.
// So everything from there on is hidden: .spec.tokens[an entry].
func printedField(path string) string {
	brackets, quoted := false, false
	for i := 0; i < len(path); i++ {
		switch c := path[i]; {
		case quoted && c == '\\':
			i++
		case brackets && c == '"':
			quoted = !quoted
		case quoted:
		case c == '[':
			if strings.HasPrefix(strings.TrimSpace(path[i+1:]), "=") {
				return path[:i] + "[an entry]"
			}
			brackets = true
		case c == ']':
			brackets = false
		}
	}
	return path
}
