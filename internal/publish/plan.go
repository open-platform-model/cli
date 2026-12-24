package publish

import (
	"fmt"
	"strings"
)

// renderIdentity writes one row per identity field: state, its qualifiers
// (default, filled by --version) and the value when concrete.
func (p *Plan) renderIdentity(b *strings.Builder) {
	for _, f := range p.Identity {
		state := string(f.State)
		if f.Defaulted {
			state += " (default)"
		}
		if f.Filled {
			state += " (filled by --version)"
		}
		v := ""
		if f.Value != "" {
			v = " = " + f.Value
		}
		fmt.Fprintf(b, "  %-15s %-11s %s%s\n", "identity", f.Name, state, v)
	}
}

// Render prints the resolved plan in experiment 02's measured format: kind,
// declared path, cue.mod path, repository, major, tag and its source, one
// line per identity field, the override gate, then the verdict. The plan
// prints on every invocation before any push — it is #PublishPlan rendered,
// and it doubles as the dry run.
//
// Refusal details are not repeated here; they print through the validation
// funnel. The verdict line carries the count.
func (p *Plan) Render() string {
	var b strings.Builder
	row := func(label, value string) {
		if value == "" {
			value = "—"
		}
		fmt.Fprintf(&b, "  %-15s %s\n", label, value)
	}

	row("kind", string(p.Kind))
	row("declaredPath", p.DeclaredPath)
	row("cueModPath", p.CueModPath)
	row("registryRepo", p.RegistryRepo)
	row("major", p.Major)
	row("tag", p.Tag)
	if p.TagSource != "" {
		row("tag from", p.TagSource)
	}
	p.renderIdentity(&b)
	override := fmt.Sprintf("%v", p.OverridePresent)
	if p.OverrideWaived {
		override += " (gate waived by --skip-override-check; replacements are ignored either way)"
	}
	row("local override", override)
	if p.KernelChecked {
		kernel := "refused"
		if p.KernelAccepted {
			kernel = "accepted"
		}
		row("kernel loader", kernel)
	}

	// The catalog gates' per-gate outcomes (enhancement 0011). Text-only — plan --json
	// remains deferred.
	if p.Kind == KindCatalog {
		p.renderCatalogGates(row)
	}

	p.renderFiles(&b, row)
	p.renderLeftOut(&b, row)

	p.renderVerdict(&b)
	return b.String()
}

// renderVerdict closes the plan: GO, INCOMPLETE or REFUSED.
func (p *Plan) renderVerdict(b *strings.Builder) {
	// A catalog's registry work is done only when the compatibility walk
	// finished too — a walk aborted mid-flight must not render the GO the
	// gates never finished earning.
	registryDone := p.RegistryChecked && (p.Kind != KindCatalog || p.CompatChecked)

	switch {
	case p.Go() && registryDone && p.DryRun:
		fmt.Fprintf(b, "\n  GO (dry run): a publish would push %s:%s; nothing was pushed\n", p.RegistryRepo, p.Tag)
	case p.Go() && registryDone:
		fmt.Fprintf(b, "\n  GO — pushing %s:%s\n", p.RegistryRepo, p.Tag)
	case p.Go():
		// Every local gate passed but the already-published lookup never
		// completed (registry unreachable): a GO here would be a verdict the
		// gates never finished earning.
		fmt.Fprintf(b, "\n  INCOMPLETE — every local gate passed, but the registry could not be\n  reached for the already-published check; nothing was pushed\n")
	default:
		noun := "refusal"
		if len(p.Refusals) != 1 {
			noun = "refusals"
		}
		fmt.Fprintf(b, "\n  REFUSED — %d %s\n", len(p.Refusals), noun)
	}
}

// compatDevExemptRow is the compat row for a dev build (enhancement 0011): the gate ran,
// and the exemption is stated rather than left to look like a clean compare.
const compatDevExemptRow = "dev-exempt (dev builds are neither judged nor a baseline)"

// renderCatalogGates prints the catalog-only per-gate outcome rows.
func (p *Plan) renderCatalogGates(row func(label, value string)) {
	g := p.CatalogGates
	row("member gate", fmt.Sprintf("%d members checked, %d refused", g.MembersChecked, g.MembersRefused))
	row("posture gate", fmt.Sprintf("%d traits checked, %d refused", g.TraitsChecked, g.TraitsRefused))
	compat := fmt.Sprintf("%d compared, %d refused, %d alpha-exempt, %d prerelease-exempt, %d new",
		g.CompatCompared, g.CompatRefused, g.CompatAlpha, g.CompatPrerelease, g.CompatNew)
	if !p.CompatChecked {
		compat = "not completed"
	}
	if g.CompatDevExempt {
		compat = compatDevExemptRow
	}
	row("compat gate", compat)
}

// renderFiles lists every file the publish uploads, then their number and
// total size.
func (p *Plan) renderFiles(b *strings.Builder, row func(label, value string)) {
	if len(p.Files) == 0 {
		return
	}
	row("files", fmt.Sprintf("%d to upload, %s in all", len(p.Files), byteSize(p.TotalSize)))
	for _, f := range p.Files {
		fmt.Fprintf(b, "    %s  (%s)\n", f.Path, byteSize(f.Size))
	}
}

// byteSize prints a size in the largest binary unit that keeps it above one.
func byteSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// LeftOutPaths lists the paths of the symbolic links the publish leaves out.
func (p *Plan) LeftOutPaths() []string {
	paths := make([]string, 0, len(p.LeftOut))
	for _, l := range p.LeftOut {
		paths = append(paths, l.Path)
	}
	return paths
}

// renderLeftOut lists the symbolic links that are not uploaded.
func (p *Plan) renderLeftOut(b *strings.Builder, row func(label, value string)) {
	if len(p.LeftOut) == 0 {
		return
	}
	noun := "symbolic links"
	if len(p.LeftOut) == 1 {
		noun = "symbolic link"
	}
	row("left out", fmt.Sprintf("%d %s, not uploaded", len(p.LeftOut), noun))
	for _, l := range p.LeftOut {
		fmt.Fprintf(b, "    %s → %s\n", l.Path, l.Target)
	}
}
