package cmd

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// printedStrings is every string literal of the code that is linked into opm,
// with the place it stands at.
func printedStrings(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	fset := token.NewFileSet()
	for _, root := range []string{"..", "../../pkg"} {
		require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
				strings.Contains(path, "test/") {
				return err
			}
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				if value, err := strconv.Unquote(lit.Value); err == nil {
					out[value] = fset.Position(lit.Pos()).String()
				}
				return true
			})
			return nil
		}))
	}
	return out
}

// hinted is the rest of a line from each "opm " on, up to what ends a command
// in a sentence.
// A colon ends it only before a space or the end: a version has one inside.
var hinted = regexp.MustCompile(`\bopm ((?:[^'"` + "`" + `\n;:,()]|:[^\s'"` + "`" + `])*)`)

// flagWord is a flag as a message writes it.
var flagWord = regexp.MustCompile(`(?:^|[\s'"(=` + "`" + `\[])(--[a-z][a-z0-9-]*)`)

// checkHint says what is wrong with the command line, "" when the tree takes
// it or it is not one.
func checkHint(root *cobra.Command, line string) string {
	words := strings.Fields(line)
	cmd := root
	for len(words) > 0 {
		next := child(cmd, words[0])
		if next == nil {
			break
		}
		cmd, words = next, words[1:]
	}
	if cmd == root || (len(words) > 0 && (words[0] == "is" || words[0] == "prepares")) {
		return "" // prose that says "opm"
	}
	// A group takes no argument, so a plain word after it names no command.
	if cmd.HasSubCommands() && !cmd.Runnable() && len(words) > 0 && regexp.MustCompile(`^[a-z][a-z-]*$`).MatchString(words[0]) && words[0] != "commands" {
		return "no command " + words[0] + " under " + cmd.CommandPath()
	}
	if len(words) > 0 && takesNoArgument(cmd) && regexp.MustCompile(`^[a-z][a-z-]*$`).MatchString(words[0]) {
		return cmd.CommandPath() + " takes no argument, and the line gives " + words[0]
	}
	return checkFlags(cmd, words)
}

// takesNoArgument reports a command that runs and refuses any argument.
func takesNoArgument(cmd *cobra.Command) bool {
	return cmd.Runnable() && cmd.ValidateArgs(nil) == nil && cmd.ValidateArgs([]string{"x"}) != nil
}

// checkFlags says which of the flags in words cmd does not have, up to a
// comment.
func checkFlags(cmd *cobra.Command, words []string) string {
	for _, word := range words {
		if word == "#" {
			break
		}
		if !strings.HasPrefix(word, "-") || word == "-" || word == "--" {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimRight(word, ".]"), "=")
		if flagOf(cmd, name) == nil {
			return cmd.CommandPath() + " has no flag " + name
		}
	}
	return ""
}

func child(cmd *cobra.Command, name string) *cobra.Command {
	for _, c := range cmd.Commands() {
		if c.Name() == name || c.HasAlias(name) {
			return c
		}
	}
	return nil
}

func flagOf(cmd *cobra.Command, word string) *pflag.Flag {
	cmd.InheritedFlags() // merges the persistent flags of the parents
	if long, ok := strings.CutPrefix(word, "--"); ok {
		return cmd.Flags().Lookup(long)
	}
	return cmd.Flags().ShorthandLookup(word[1:2])
}

// Every opm command that a message or a help text names exists, with its
// flags.
func TestHintedCommandsExist(t *testing.T) {
	root := NewRootCmd()
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	seen := 0
	for value, at := range printedStrings(t) {
		for _, m := range hinted.FindAllStringSubmatch(value, -1) {
			seen++
			assert.Empty(t, checkHint(root, m[1]), "%s: opm %s", at, m[1])
		}
	}
	assert.Greater(t, seen, 50, "the scan reads the messages")
}

func TestCheckHint(t *testing.T) {
	root := NewRootCmd()
	assert.Empty(t, checkHint(root, "instance status web -n apps"))
	assert.NotEmpty(t, checkHint(root, "instance events --instance-name x"))
	assert.NotEmpty(t, checkHint(root, "instance upgrade web"))
	assert.NotEmpty(t, checkHint(root, "controller install now please"))
	m := hinted.FindStringSubmatch("run: opm module apply example.com/m@v1:1.0.0 --remove-finalizers")
	assert.NotEmpty(t, checkHint(root, m[1]), "a colon inside a word does not cut the line")
}

// A flag a message names without its command is a flag of some command.
func TestNamedFlagsExist(t *testing.T) {
	known := map[string]bool{"--help": true}
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		c.InheritedFlags()
		c.Flags().VisitAll(func(f *pflag.Flag) { known["--"+f.Name] = true })
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(NewRootCmd())

	for value, at := range printedStrings(t) {
		// The flags of other tools, and the selector flags of the shared
		// helper, which no command registers.
		if strings.Contains(value, "kubectl") || strings.Contains(value, "cue ") || strings.Contains(at, "cmdutil/flags.go") {
			continue
		}
		for _, m := range flagWord.FindAllStringSubmatch(value, -1) {
			assert.True(t, known[m[1]], "%s: %s is a flag of no command: %q", at, m[1], value)
		}
	}
}
