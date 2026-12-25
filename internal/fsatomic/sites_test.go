package fsatomic

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// allowedFileSites are the only functions of the CLI that may delete, replace,
// rename, create or truncate a local file, as
// "<file relative to the repo root>:<function>", each with the reason it
// cannot destroy a file of the user. opm deletes or replaces a local file only
// when it can prove that it wrote it, or when the user asked for that file to
// be edited; anything else goes through this package after that check.
var allowedFileSites = map[string]string{
	"internal/fsatomic/fsatomic.go:CreateNew":   "creates with O_EXCL; removes only the file it just created",
	"internal/fsatomic/fsatomic.go:WriteFile":   "replaces a path its caller has judged; removes only its own temporary file",
	"internal/fsatomic/fsatomic.go:NewDir":      "removes only its staging folder and the empty parents it made",
	"internal/instinit/write.go:writeFiles":     "writes into the staging folder of NewDir",
	"internal/scaffold/scaffold.go:copyFetched": "writes into the staging folder of NewDir",
	"internal/platform/generate.go:writeCached": "owns the content-addressed cache folder beside the config file",
	"internal/publish/compat.go:compatScan":     "removes its own temporary folder",
	"internal/publish/upload.go:remove":         "removes its own temporary folder",
	"internal/publish/upload.go:fill":           "writes into its own temporary folder",
}

// testSupportPackages hold helpers of tests only, so no built opm runs them.
var testSupportPackages = []string{"cmdutiltest", "cuemodtest"}

// guardedOS are the functions of package os that can destroy a file.
var guardedOS = []string{
	"Create", "CreateTemp", "OpenFile", "Remove", "RemoveAll", "Rename", "Symlink", "Truncate", "WriteFile",
}

// TestFileWriteSites fails when a function outside the allowed list names one
// of the guarded functions of package os, or calls a WriteTo method (the
// writer of the library's platformmodule.Files replaces what it finds). It
// reads the non-test Go files under internal/, cmd/ and pkg/.
func TestFileWriteSites(t *testing.T) {
	root := filepath.Join("..", "..")
	got := map[string]bool{}
	fset := token.NewFileSet()
	for _, dir := range []string{"internal", "cmd", "pkg"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if slices.Contains(testSupportPackages, d.Name()) {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			for _, site := range fileSites(file) {
				got[filepath.ToSlash(rel)+":"+site] = true
			}
			return nil
		})
		require.NoError(t, err)
	}
	assert.Equal(t, keys(allowedFileSites), keys(got),
		"write a local file through internal/fsatomic, after checking that opm may replace it; a new exception needs a reason in allowedFileSites")
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestFileSites_Matcher pins what the matcher sees, so the guard cannot go
// blind: a function value counts as much as a call, under any import name.
func TestFileSites_Matcher(t *testing.T) {
	const src = `package x

import (
	"os"
	stdos "os"
)

func call() { _ = os.Remove("f") }

func renamed() { _ = stdos.RemoveAll("f") }

var value = os.Rename

func writer() { _ = files.WriteTo("d") }

func reads() { _, _ = os.ReadFile("f"); _ = root.Remove("f") }
`
	file, err := parser.ParseFile(token.NewFileSet(), "x.go", src, parser.SkipObjectResolution)
	require.NoError(t, err)
	assert.Equal(t, []string{"call", "renamed", "package-level declaration", "writer"}, fileSites(file))
}

// fileSites returns, in source order, the top-level declarations of file that
// name a guarded function: a function or method by its name, anything else as
// "package-level declaration".
func fileSites(file *ast.File) []string {
	osNames := map[string]bool{}
	for _, imp := range file.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err != nil || path != "os" {
			continue
		}
		name := "os"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		osNames[name] = true
	}

	var sites []string
	for _, decl := range file.Decls {
		found := false
		ast.Inspect(decl, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && osNames[pkg.Name] {
				found = found || slices.Contains(guardedOS, sel.Sel.Name)
				return true
			}
			found = found || sel.Sel.Name == "WriteTo"
			return true
		})
		if !found {
			continue
		}
		name := "package-level declaration"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			name = fn.Name.Name
		}
		sites = append(sites, name)
	}
	return sites
}
