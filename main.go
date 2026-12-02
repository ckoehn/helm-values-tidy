// Command helm-values-tidy reports settings in Helm values files that either equal
// the chart's defaults or aren't defined by the chart at all.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	flag "github.com/spf13/pflag"
	"helm.sh/helm/v3/pkg/chartutil"

	"github.com/ckoehn/helm-values-tidy/internal/analyze"
	"github.com/ckoehn/helm-values-tidy/internal/chartload"
	"github.com/ckoehn/helm-values-tidy/internal/defaults"
	"github.com/ckoehn/helm-values-tidy/internal/report"
)

// version is set at build time by release builds with
// -ldflags "-X main.version=v1.2.3". When empty, it is taken from the module
// build info (see toolVersion).
var version string

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		var fe *findingsError
		if errors.As(err, &fe) {
			fmt.Fprintln(os.Stderr, fe)
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// findingsError is returned by run when --fail-on matches a finding. It
// makes the process exit with code 2 instead of 1.
type findingsError struct{ msg string }

func (e *findingsError) Error() string { return e.msg }

// parseKinds validates the --fail-on values, ignoring case and surrounding
// spaces.
func parseKinds(values []string) ([]analyze.Kind, error) {
	kinds := make([]analyze.Kind, 0, len(values))
	for _, v := range values {
		switch k := analyze.Kind(strings.ToLower(strings.TrimSpace(v))); k {
		case analyze.Unknown, analyze.Redundant:
			kinds = append(kinds, k)
		default:
			return nil, fmt.Errorf("--fail-on: unknown kind %q (want unknown or redundant)", v)
		}
	}
	return kinds, nil
}

// checkFailOn returns a *findingsError if r has findings of any of kinds.
func checkFailOn(kinds []analyze.Kind, r report.Report) error {
	var parts []string
	seen := map[analyze.Kind]bool{}
	for _, k := range kinds {
		if seen[k] {
			continue
		}
		seen[k] = true
		n := len(r.Unknown)
		if k == analyze.Redundant {
			n = len(r.Redundant)
		}
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, k))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return &findingsError{msg: fmt.Sprintf("found %s value(s) (--fail-on)", strings.Join(parts, ", "))}
}

func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("helm-values-tidy", flag.ContinueOnError)
	fs.SortFlags = false
	fs.Usage = func() {
		_, _ = fmt.Fprintf(os.Stderr, "helm-values-tidy %s\n\nUsage: helm-values-tidy [flags] CHART\n\n"+
			"CHART is a local directory, a .tgz, repo/name, a URL or oci://...\n\nFlags:\n", toolVersion())
		fs.PrintDefaults()
	}
	var (
		valueFiles []string
		version    string
		printVer   bool
		repoURL    string
		output     string
		freeForm   []string
		failOn     []string
		noSchema   bool
	)
	fs.StringArrayVarP(&valueFiles, "values", "f", nil, "values `file` (repeatable, merged in order)")
	fs.StringVar(&version, "version", "", "chart version constraint")
	fs.StringVar(&repoURL, "repo", "", "chart repository `URL`")
	fs.StringVarP(&output, "output", "o", "text", "output `format`: text or json")
	fs.StringArrayVar(&freeForm, "free-form", nil, "treat `PATH` as a free-form map: keys at or below it are never unknown\n(repeatable, * matches one key, e.g. '*.labels')")
	fs.StringSliceVar(&failOn, "fail-on", nil, "exit with code 2 if there are findings of `KINDS`:\nunknown, redundant (comma-separated or repeated)")
	fs.BoolVar(&noSchema, "no-schema", false, "ignore the chart's values.schema.json")
	fs.BoolVarP(&printVer, "tool-version", "V", false, "print the helm-values-tidy version and exit")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if printVer {
		_, err := fmt.Fprintln(stdout, "helm-values-tidy", toolVersion())
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return errors.New("exactly one CHART argument is required")
	}
	if len(valueFiles) == 0 {
		return errors.New("at least one values file (-f) is required")
	}
	if output != "text" && output != "json" {
		return fmt.Errorf("unknown output format %q", output)
	}
	kinds, err := parseKinds(failOn)
	if err != nil {
		return err
	}
	opts := analyze.Options{FreeForm: freeForm}
	if err := opts.Validate(); err != nil {
		return err
	}

	user := map[string]any{}
	for _, f := range valueFiles {
		vals, err := chartutil.ReadValuesFile(f)
		if err != nil {
			return fmt.Errorf("reading %s: %w", f, err)
		}
		user = mergeOver(user, vals.AsMap())
	}

	c, err := chartload.Load(fs.Arg(0), chartload.Options{Version: version, RepoURL: repoURL})
	if err != nil {
		return err
	}

	if !noSchema {
		node, warns := defaults.Schema(c)
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, "warning:", w)
		}
		opts.Schema = node
	}

	findings, err := analyze.Analyze(user, defaults.Build(c), opts)
	if err != nil {
		return err
	}
	r := report.New(c.Name()+"@"+c.Metadata.Version, findings)
	write := report.WriteText
	if output == "json" {
		write = report.WriteJSON
	}
	if err := write(stdout, r); err != nil {
		return err
	}
	return checkFailOn(kinds, r)
}

// toolVersion returns the version of this binary: the one set with -ldflags,
// else the module version recorded by the Go toolchain (set by
// `go install ...@v1.2.3`, or derived from VCS for local builds), else "dev".
func toolVersion() string {
	info, _ := debug.ReadBuildInfo()
	return resolveVersion(version, info)
}

func resolveVersion(ldflags string, info *debug.BuildInfo) string {
	if ldflags != "" {
		return ldflags
	}
	if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

// mergeOver deep-merges src into dst, with src winning, like Helm does for
// successive -f files.
func mergeOver(dst, src map[string]any) map[string]any {
	for k, sv := range src {
		if sm, ok := sv.(map[string]any); ok {
			if dm, ok := dst[k].(map[string]any); ok {
				dst[k] = mergeOver(dm, sm)
				continue
			}
		}
		dst[k] = sv
	}
	return dst
}
