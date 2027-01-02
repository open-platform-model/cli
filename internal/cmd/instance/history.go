package instance

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	utiljson "k8s.io/apimachinery/pkg/util/json"
	"sigs.k8s.io/yaml"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/workflow/query"
	"github.com/open-platform-model/cli/internal/workflow/rollback"
)

// NewInstanceHistoryCmd creates the instance history command.
func NewInstanceHistoryCmd(cfg *config.GlobalConfig) *cobra.Command {
	var (
		kf         cmdutil.K8sFlags
		namespace  string
		outputFlag string
		revision   int64
	)

	c := &cobra.Command{
		Use:   "history <name>",
		Short: "Show the versions of an instance that were applied",
		Long: `Show the versions of an instance that were applied, the oldest first.

Each apply that changes the module, its version or its values adds a revision to
the ModuleInstance. The list says when a revision was applied, whether it was
seen healthy and what it changed: the module, its version, and the names of the
settings. It never shows the value of a setting. The line of the version that
runs now says so.

The ModuleInstance remembers ten revisions, or as many as
spec.revisionHistoryLimit says. With 0 it remembers none, and the next apply
removes those that there are. The newest one and the last healthy one that an app
can go back to always stay. Values above 256 KiB in all revisions together are
not kept. 'opm instance rollback' brings a revision back. One that says "only
from its files" had more than its values: a field that only its files set, or a
module from a folder. Only an apply of those files brings it back.

--revision shows one revision with the values of its settings, which can hold a
password. With -o yaml that is a values file that -f of other commands takes.

Exit codes: 0 also when nothing is remembered yet; 1 for a usage error; 2 when
the ModuleInstance definition in the cluster cannot hold revisions; 3, 4 and 5
as listed in 'opm --help'.

Examples:
  # See which versions there were
  opm instance history shop -n shop

  # Write the values of an earlier version into a file
  opm instance history shop -n shop --revision 2 -o yaml > values.yaml`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			format, err := query.ParseStatusOutputFormat(outputFlag)
			if err != nil {
				return err
			}
			if c.Flags().Changed("revision") && revision < 1 {
				return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("--revision is a number from 1, not %d", revision)}
			}
			return runInstanceHistory(c.Context(), args[0], cfg, &kf, namespace, revision, format)
		},
	}

	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace")
	c.Flags().Int64Var(&revision, "revision", 0, "Show this revision with its values")
	c.Flags().StringVarP(&outputFlag, "output", "o", "table", "Output format (table, wide, yaml, json)")

	return c
}

func runInstanceHistory(ctx context.Context, identifier string, cfg *config.GlobalConfig, kf *cmdutil.K8sFlags, namespaceFlag string,
	revision int64, format output.Format,
) error {
	target, err := cmdutil.ResolveInstanceTarget(ctx, identifier, cfg, kf, namespaceFlag)
	if err != nil {
		return err
	}
	client, err := cmdutil.NewK8sClient(target.K8sConfig, cfg.Log.Kubernetes.APIWarnings)
	if err != nil {
		return err
	}
	rec, err := query.ResolveRecord(ctx, client, target.Selector, target.Namespace, output.InstanceLogger(target.LogName))
	if err != nil {
		return err
	}
	if err := rollback.RequireList(ctx, client, rec); err != nil {
		return err
	}
	if revision > 0 {
		one, err := rollback.Find(rec, revision)
		if err != nil {
			return err
		}
		if err := rollback.HasValues(rec, one); err != nil {
			return err
		}
		return printRevision(rec, one, format)
	}
	all := historyOf(rec)
	all.turnedOff = rec.RevisionLimit() == 0
	return printHistory(all, format)
}

// instanceHistory is the list as -o json and -o yaml show it. It holds no value
// of a setting.
type instanceHistory struct {
	Name      string        `json:"name"`
	Namespace string        `json:"namespace"`
	Owner     string        `json:"owner"`
	Revisions []revisionRow `json:"revisions"`

	turnedOff bool
}

type revisionRow struct {
	Revision     int64         `json:"revision"`
	Module       moduleVersion `json:"module"`
	AppliedAt    string        `json:"appliedAt"`
	HealthyAt    string        `json:"healthyAt,omitempty"`
	RenderDigest string        `json:"renderDigest"`
	RestoredFrom int64         `json:"restoredFrom,omitempty"`
	// Restore says whether the record alone can build this version again.
	Restore string `json:"restore,omitempty"`
	// PackageFields names the fields that only the files of this version set.
	PackageFields []string `json:"packageFields,omitempty"`
	// Changed names what is not as in the revision before. It names no setting
	// next to a revision without its values.
	Changed []string `json:"changed"`
	// Current says that this version runs now.
	Current bool `json:"current"`

	// unknown: the values of this or of the revision before were not kept.
	unknown bool
}

type moduleVersion struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

func rowOf(r *revisions.Revision) revisionRow {
	row := revisionRow{
		Revision: r.Number, Module: moduleVersion{r.ModulePath, r.ModuleVersion}, AppliedAt: r.AppliedAt.Format(time.RFC3339),
		RenderDigest: r.RenderDigest, RestoredFrom: r.RestoredFrom, Restore: string(r.Restore), PackageFields: r.PackageFields, Changed: []string{},
	}
	if !r.HealthyAt.IsZero() {
		row.HealthyAt = r.HealthyAt.Format(time.RFC3339)
	}
	return row
}

func historyOf(rec *inventory.Record) instanceHistory {
	versions := rec.Versions()
	all := instanceHistory{
		Name: rec.Name, Namespace: rec.Namespace, Owner: inventory.DisplayOwner(rec.Owner), Revisions: make([]revisionRow, 0, len(versions)),
	}
	for i := range versions {
		row := rowOf(&versions[i])
		if i > 0 {
			row.Changed = append(row.Changed, changedNames(&versions[i-1], &versions[i])...)
			row.unknown = versions[i-1].Restore == revisions.TooLarge
		}
		// Somebody can have written the record after the newest revision.
		row.Current = i == len(versions)-1 && rec.Holds(versions[i])
		all.Revisions = append(all.Revisions, row)
	}
	return all
}

// changedNames names what differs between two revisions: module, version, and
// the path of each setting. It never holds a value.
func changedNames(before, after *revisions.Revision) []string {
	var names []string
	if before.ModulePath != after.ModulePath {
		names = append(names, "module")
	}
	if before.ModuleVersion != after.ModuleVersion {
		names = append(names, "version")
	}
	if before.Restore == revisions.TooLarge || after.Restore == revisions.TooLarge {
		return names
	}
	names = append(names, changedSettings("", settingsOf(before), settingsOf(after))...)
	if len(names) == 0 && !revisions.SameVersion(*before, *after) {
		names = append(names, "files of the instance")
	}
	return names
}

func settingsOf(r *revisions.Revision) map[string]any {
	var values map[string]any
	if len(r.Values) == 0 || utiljson.Unmarshal(r.Values, &values) != nil {
		return nil
	}
	return values
}

// changedSettings are the paths below prefix that differ, sorted. A block is
// followed as long as both sides have it; a list goes by its own name.
func changedSettings(prefix string, before, after map[string]any) []string {
	var names []string
	for key, was := range before {
		now, there := after[key]
		wasBlock, isBlock := was.(map[string]any)
		nowBlock, staysBlock := now.(map[string]any)
		switch {
		case isBlock && staysBlock:
			names = append(names, changedSettings(prefix+settingName(key)+".", wasBlock, nowBlock)...)
		case !there || !reflect.DeepEqual(was, now):
			names = append(names, prefix+settingName(key))
		}
	}
	for key := range after {
		if _, had := before[key]; !had {
			names = append(names, prefix+settingName(key))
		}
	}
	slices.Sort(names)
	return names
}

// settingName is a key as part of a path.
func settingName(key string) string {
	if key == "" || strings.ContainsAny(key, ". \t\n\"") {
		return strconv.Quote(key)
	}
	return key
}

func printHistory(all instanceHistory, format output.Format) error {
	switch format { //nolint:exhaustive // ParseStatusOutputFormat lets these through only
	case output.FormatJSON, output.FormatYAML:
		return printData(all, format)
	}
	switch {
	case len(all.Revisions) == 0 && all.turnedOff:
		output.DetailLine(fmt.Sprintf("No version of %s is remembered: %s.", all.Name, rollback.TurnedOff))
		return nil
	case len(all.Revisions) == 0:
		output.DetailLine(fmt.Sprintf("No version of %s is remembered yet. The next apply adds the first.", all.Name))
		return nil
	case all.turnedOff:
		output.DetailLine("The next apply removes this list: " + rollback.TurnedOff + ".")
	}
	wide := format == output.FormatWide
	headers := []string{"REVISION", "VERSION", "APPLIED", "HEALTHY", "CHANGED"}
	if wide {
		headers = []string{"REVISION", "MODULE", "VERSION", "APPLIED", "HEALTHY", "CHANGED"}
	}
	table := output.NewTable(headers...)
	for i := range all.Revisions {
		row := &all.Revisions[i]
		healthy := "no"
		if row.HealthyAt != "" {
			healthy = "yes"
		}
		cells := []string{strconv.FormatInt(row.Revision, 10), row.Module.Version, minuteOf(row.AppliedAt), healthy, row.changedCell(wide)}
		if wide {
			cells = slices.Insert(cells, 1, row.Module.Path)
		}
		table.Row(cells...)
	}
	output.Println(table.String())
	return nil
}

// shownNames is how many names of settings a line of the table has.
const shownNames = 4

func (row *revisionRow) changedCell(all bool) string {
	names := row.Changed
	more := ""
	if n := len(names) - shownNames; n > 0 && !all {
		names, more = names[:shownNames], fmt.Sprintf(" and %d more", n)
	}
	cell := strings.Join(names, ", ") + more
	if cell == "" {
		cell = "-"
		if row.unknown {
			cell = "?"
		}
	}
	switch revisions.Restore(row.Restore) {
	case revisions.TooLarge:
		cell += " (values too large, not kept)"
	case revisions.PackageFields, revisions.LocalModule:
		cell += " (only from its files)"
	case revisions.Exact:
	}
	if row.RestoredFrom != 0 {
		cell += fmt.Sprintf(" (back to %d)", row.RestoredFrom)
	}
	if row.Current {
		cell += "  <- runs now"
	}
	return cell
}

// minuteOf shortens a time of the record for a table.
func minuteOf(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	return t.Format("2006-01-02 15:04")
}

// printRevision prints one revision with its values: as YAML a values file.
func printRevision(rec *inventory.Record, r *revisions.Revision, format output.Format) error {
	values := r.Values
	if len(values) == 0 {
		values = json.RawMessage("{}")
	}
	file := map[string]json.RawMessage{"values": values}
	switch format { //nolint:exhaustive // ParseStatusOutputFormat lets these through only
	case output.FormatYAML:
		return printData(file, format)
	case output.FormatJSON:
		type entry struct {
			revisionRow
			Values json.RawMessage `json:"values"`
		}
		all := historyOf(rec)
		at := slices.IndexFunc(all.Revisions, func(row revisionRow) bool { return row.Revision == r.Number })
		return printData(entry{all.Revisions[at], values}, format)
	}
	healthy := "never seen healthy"
	if !r.HealthyAt.IsZero() {
		healthy = "seen healthy " + r.HealthyAt.Format("2006-01-02 15:04")
	}
	output.Println(fmt.Sprintf("Revision %d of %s: %s %s, applied %s, %s", r.Number, rec.Name, r.ModulePath, r.ModuleVersion,
		r.AppliedAt.Format("2006-01-02 15:04"), healthy))
	return printData(file, output.FormatYAML)
}

func printData(v any, format output.Format) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err == nil && format == output.FormatYAML {
		data, err = yaml.JSONToYAML(data)
	}
	if err != nil {
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("the output cannot be written as %s", format)}
	}
	output.Println(strings.TrimSpace(string(data)))
	return nil
}
