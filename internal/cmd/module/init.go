package modulecmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cuelang.org/go/mod/modfile"
	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cueedit"
	"github.com/open-platform-model/cli/internal/cuemod"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/publish"
	"github.com/open-platform-model/cli/internal/scaffold"
)

// NewModuleInitCmd creates the module init command: fetch-based scaffolding
// from published template modules, and repair of an existing tree (enhancement 0011;
// the cli-template-modules change).
func NewModuleInitCmd(cfg *config.GlobalConfig) *cobra.Command {
	var fromFlag, templateFlag, dirFlag string
	var yesFlag bool

	c := &cobra.Command{
		Use:   "init [new-module-path] [template]",
		Short: "Scaffold a module from a published template, or repair an existing tree",
		Long: `Create a new OPM module by fetching a published template module and
re-identifying it to your module path, or repair an existing module tree.

A bare-word template (letters, digits, underscores) is a shortcut into the
official set at opmodel.dev/templates/<name>; run 'opm module template list'
to see it. A reference containing '/' or '.' is a literal module path and is
never expanded — any published module can seed a scaffold. An '@vN' suffix
floats to the newest release within that major (stable preferred), a full
SemVer pins the exact tag, and no suffix takes the template's default major.

Scaffolding requires the registry once for an uncached template; after any
successful fetch, CUE's module cache serves repeats offline. No template is
embedded in the binary.

The last segment of the module path is the module's name. It is refused when
it is a CUE keyword, is "identity" or has more than 63 characters. The
scaffold starts at version 0.1.0 on @v0, else at <major>.0.0. Without --dir,
init does not create a module inside a current directory that holds an OPM
module, or whose cue.mod already names that path.

Run against a directory that already holds a module, init detects a missing
or disagreeing cue.mod module line or identity package, shows exactly what
it would create or edit, and asks before writing. It never invents
identity: the module path and version always come from the tree or from
your arguments.

Exit codes: 0 scaffolded or repaired, 2 refused, 3 registry unreachable or
failing, 4 the registry refused access, 5 a template or version that is not
published.

Examples:
  # Scaffold from the default template (standard)
  opm mod init example.com/modules/my_app@v0

  # A specific official template, floating within its v1 line
  opm mod init example.com/modules/my_app@v0 standard@v1

  # Prompt for the module path (interactive)
  opm mod init standard

  # Clone any published module as the starting point
  opm mod init example.com/modules/my_app@v0 --from example.com/modules/donor@v2

  # Repair the module in the current directory
  opm mod init`,
		Args: cobra.MaximumNArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			return runModuleInit(c, cfg, args, initFlags{
				from: fromFlag, template: templateFlag, dir: dirFlag, yes: yesFlag,
			})
		},
	}

	c.Flags().StringVar(&fromFlag, "from", "", "Template reference or any published module path to clone")
	c.Flags().StringVarP(&templateFlag, "template", "t", "", "Alias for --from")
	c.Flags().StringVarP(&dirFlag, "dir", "d", "", "Module directory (defaults to the module path's leaf)")
	c.Flags().BoolVarP(&yesFlag, "yes", "y", false, "Repair without the second confirmation")

	return c
}

type initFlags struct {
	from, template, dir string
	yes                 bool
}

// runModuleInit routes one invocation: classify the positionals by shape
// (a module path has '/' or '.'; a template ref may not), then scaffold into
// a fresh directory or repair an existing one.
func runModuleInit(c *cobra.Command, cfg *config.GlobalConfig, args []string, flags initFlags) error {
	pathArg, templateArg, err := classifyArgs(args)
	if err != nil {
		return err
	}

	templateRef, err := pickTemplateRef(templateArg, flags)
	if err != nil {
		return err
	}

	// Interactive form: a template named but no module path — ask for one
	// (enhancement 0011 says the command "asks for one"); without a terminal there is nothing to ask.
	if pathArg == "" && templateRef != "" {
		pathArg, err = promptModulePath(c)
		if err != nil {
			return err
		}
	}

	targetDir := flags.dir
	if targetDir == "" {
		if pathArg == "" {
			targetDir = "."
		} else {
			targetDir = scaffold.Leaf(pathArg)
		}
	}

	if moduleish(targetDir) {
		if templateRef != "" {
			return cmdutil.ValidationError(fmt.Sprintf("%s already holds a module; a template only seeds a new tree", targetDir),
				"Rerun without the template to repair the existing tree, or scaffold\nelsewhere with --dir.")
		}
		return runRepair(c, cfg, targetDir, pathArg, flags.yes)
	}

	// No path, no template, and nothing to repair: an empty invocation in an
	// empty directory. Prompt for the path and scaffold the default.
	if pathArg == "" {
		pathArg, err = promptModulePath(c)
		if err != nil {
			return err
		}
		if flags.dir == "" {
			targetDir = scaffold.Leaf(pathArg)
		}
	}
	if templateRef == "" {
		templateRef = scaffold.DefaultTemplate
	}

	if err := refuseNesting(flags.dir, pathArg, targetDir); err != nil {
		return err
	}

	return runScaffold(c, cfg, pathArg, templateRef, targetDir)
}

// classifyArgs maps the positionals onto (new module path, template ref) by
// shape: with two, the first is the path; with one, a '/' or '.' makes it
// the path and a bare word makes it the template.
func classifyArgs(args []string) (pathArg, templateArg string, err error) {
	switch len(args) {
	case 0:
		return "", "", nil
	case 1:
		if pathShaped(args[0]) {
			return args[0], "", nil
		}
		return "", args[0], nil
	case 2:
		if !pathShaped(args[0]) {
			return "", "", cmdutil.ValidationError(fmt.Sprintf("the first argument must be the new module path; %q is not one", args[0]),
				"With two arguments the order is:  opm mod init <new-module-path> <template>")
		}
		return args[0], args[1], nil //nolint:gosec // G602: the enclosing case is len(args) == 2
	default:
		// Unreachable behind cobra.MaximumNArgs(2).
		return "", "", cmdutil.ValidationError("too many arguments", "Usage:  opm mod init [new-module-path] [template]")
	}
}

// pathShaped mirrors the template-ref grammar's discriminator: a reference
// containing '/' or '.' before any '@' suffix is a module path.
func pathShaped(s string) bool {
	head := s
	if i := strings.LastIndex(s, "@"); i >= 0 {
		head = s[:i]
	}
	return strings.ContainsAny(head, "/.")
}

// pickTemplateRef merges the positional template with the --from / -t
// spellings; naming two is refused rather than ranked.
func pickTemplateRef(templateArg string, flags initFlags) (string, error) {
	var set []string
	for _, s := range []string{templateArg, flags.from, flags.template} {
		if s != "" {
			set = append(set, s)
		}
	}
	switch len(set) {
	case 0:
		return "", nil
	case 1:
		return set[0], nil
	default:
		return "", cmdutil.ValidationError(fmt.Sprintf("the template is named more than once: %s", strings.Join(set, ", ")),
			"Name it once — positionally, or via --from / -t.")
	}
}

// moduleish reports whether dir exists and holds module content worth
// repairing: a cue.mod directory, an identity package, or any .cue file at
// the root.
func moduleish(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "cue.mod")); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, "identity", "identity.cue")); err == nil {
		return true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".cue") {
			return true
		}
	}
	return false
}

// refuseNesting refuses to scaffold into a directory below an OPM module:
// without --dir the new module goes into the current directory, which then
// must not be one. A plain CUE module of another path, such as the top of a
// monorepo, is no obstacle.
func refuseNesting(dirFlag, pathArg, targetDir string) error {
	if dirFlag != "" {
		return nil
	}
	// A module that lost its identity file still states its path in cue.mod.
	if declared, err := cueedit.ReadCueModModule("."); err == nil && declared == pathArg {
		return cmdutil.ValidationError(
			fmt.Sprintf("the current directory already is %s; %s would be a second copy inside it", pathArg, targetDir),
			fmt.Sprintf("To repair this module:  opm mod init %s --dir .", pathArg))
	}
	if _, err := os.Stat(filepath.Join("identity", "identity.cue")); err != nil {
		return nil //nolint:nilerr // no identity file: not an OPM module
	}
	return cmdutil.ValidationError(
		fmt.Sprintf("the current directory already holds a module; %s would be a second module inside it", targetDir),
		fmt.Sprintf("To repair this module:  opm mod init %s --dir .\n  To create another one here all the same:  --dir %s", pathArg, targetDir))
}

// runScaffold is the fetch-and-re-identify path.
func runScaffold(c *cobra.Command, cfg *config.GlobalConfig, newPath, templateRef, targetDir string) error {
	ref, err := scaffold.ParseTemplateRef(templateRef)
	if err != nil {
		return cmdutil.ValidationError(err.Error(), "List the official templates:  opm module template list")
	}
	if err := scaffold.ValidateNewModulePath(newPath); err != nil {
		return cmdutil.ValidationError(err.Error(), "Example:  opm mod init example.com/modules/my_app@v0")
	}
	// Lstat of the cleaned name: a dangling link is something that exists,
	// and a trailing slash would follow a link.
	if _, err := os.Lstat(filepath.Clean(targetDir)); err == nil {
		return cmdutil.ValidationError(fmt.Sprintf("directory already exists: %s", targetDir),
			"Choose another directory (--dir), or run inside a module tree to repair it.")
	}

	k := config.NewKernel(cfg.Registry)
	result, err := scaffold.Run(c.Context(), k, cfg.Registry, newPath, ref, targetDir)
	if noReg := cmdutil.UnservedError(cfg, err); noReg != nil {
		return noReg
	}
	var refusal interface{ Unserved() string }
	if errors.As(err, &refusal) && refusal.Unserved() != "" {
		if denied := cmdutil.DeniedError(c.Context(), cfg, nil, refusal.Unserved()); denied != nil {
			return denied
		}
	}
	if cuemod.IsCorruptDownload(err) {
		return cmdutil.FetchFailure(c.Context(), cfg, err, ref.LookupPath())
	}
	if err != nil {
		return initError(err)
	}

	output.Println(fmt.Sprintf("Scaffolded %s from %s %s\n", newPath, result.TemplatePath, result.TemplateVersion))
	entries := make([]output.FileEntry, 0, len(result.Files)+1)
	entries = append(entries, output.FileEntry{Path: result.Dir + "/", Description: "Module directory"})
	for _, f := range result.Files {
		entries = append(entries, output.FileEntry{Path: "  " + f})
	}
	output.Print(output.RenderFileTree(entries, 30))
	if usesCatalog5(result.Dir) {
		output.Println(fmt.Sprintf("\nThis module uses catalog 5 (%s): the Platform of your cluster must have it.", config.Catalog5Path))
	}
	output.Println(fmt.Sprintf("\nValidate it:  opm module vet %s", result.Dir))
	return nil
}

// usesCatalog5 reports whether the scaffold in dir depends on catalog 5. It
// reads the scaffold, so a template of another catalog says nothing.
func usesCatalog5(dir string) bool {
	name := filepath.Join(dir, "cue.mod", "module.cue")
	data, err := os.ReadFile(name)
	if err != nil {
		return false
	}
	mf, err := modfile.Parse(data, name)
	if err != nil {
		return false
	}
	_, ok := mf.Deps[config.Catalog5Path]
	return ok
}

// runRepair is the adopt-and-repair path (enhancement 0011): detect, show every file to
// be created or edited, confirm a second time, apply.
func runRepair(c *cobra.Command, cfg *config.GlobalConfig, dir, pathArg string, yes bool) error {
	k := config.NewKernel(cfg.Registry)
	plan, err := scaffold.DetectRepair(c.Context(), k, dir, pathArg)
	if err != nil {
		return initError(err)
	}

	if len(plan.Actions) == 0 {
		output.Println(fmt.Sprintf("Nothing to repair in %s — cue.mod and identity agree on %s.", dir, plan.ModulePath))
		output.Println(fmt.Sprintf("Full conformance check:  opm module vet %s", dir))
		return nil
	}

	output.Print(plan.Describe())
	if !yes {
		ok, err := confirm(c, "Apply these repairs? [y/N]: ")
		if err != nil {
			return err
		}
		if !ok {
			return cmdutil.ValidationError("repair declined", "Rerun with --yes to skip this confirmation.")
		}
	}

	if err := plan.Apply(); err != nil {
		return err
	}
	output.Println(fmt.Sprintf("Repaired %s to %s.", dir, plan.ModulePath))
	if plan.CreatesCueMod() {
		tidyRepaired(c.Context(), cfg, dir)
	}
	output.Println(fmt.Sprintf("Full conformance check:  opm module vet %s", dir))
	return nil
}

// promptModulePath asks for the new module path — interactively on a
// terminal, from injected input under test, and refusing on a plain
// non-interactive stdin.
func promptModulePath(c *cobra.Command) (string, error) {
	r, interactive := cmdutil.StdinReader(c)
	if !interactive {
		return "", cmdutil.Refuse(publish.Refusal{
			Headline:    "no module path given and standard input is not a terminal",
			Consequence: "The template-only form prompts for the new module path; a pipe has nobody\nto ask.",
			Action:      "Pass it:  opm mod init <new-module-path> <template>",
		})
	}
	path, err := cmdutil.PromptLine(r, "New module path (e.g. example.com/modules/my_app@v0): ", "module path")
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", cmdutil.ValidationError("module path must not be empty", "Example:  example.com/modules/my_app@v0")
	}
	return path, nil
}

// confirm reads a yes/no answer, refusing on a plain non-interactive stdin —
// the second confirmation cannot be defaulted through a pipe (enhancement 0011); --yes is
// the explicit bypass.
func confirm(c *cobra.Command, prompt string) (bool, error) {
	r, interactive := cmdutil.StdinReader(c)
	if !interactive {
		return false, cmdutil.Refuse(publish.Refusal{
			Headline:    "standard input is not a terminal, so the repair confirmation cannot be asked",
			Consequence: "Repair writes into a tree you own; the second confirmation is the whole\nof the safety mechanism.",
			Action:      "Rerun with --yes to consent up front.",
		})
	}
	line, err := cmdutil.PromptLine(r, prompt, "confirmation")
	if err != nil {
		return false, err
	}
	answer := strings.ToLower(line)
	return answer == "y" || answer == "yes", nil
}

// initError maps scaffold errors onto the house funnels: refusals print and
// exit 2, connectivity failures exit 3, the rest exit 1.
func initError(err error) error {
	var refusalErr *scaffold.RefusalError
	if errors.As(err, &refusalErr) {
		return cmdutil.Refuse(refusalErr.Refusal)
	}
	if failed := cmdutil.PublishError(err); failed != nil {
		return failed
	}
	return err
}

// tidyRepaired writes the dependencies of a cue.mod that the repair created:
// without them the module does not load. A registry that cannot answer leaves
// the repair done and names the command that finishes it.
func tidyRepaired(ctx context.Context, cfg *config.GlobalConfig, dir string) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, err := cuemod.Tidy(ctx, dir, cuemod.TidyOptions{Registry: cfg.Registry}); err != nil {
		output.Warn(fmt.Sprintf("the dependencies are not written yet; run: opm module tidy %s", dir), "error", err)
	}
}
