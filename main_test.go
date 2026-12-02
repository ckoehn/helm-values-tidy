package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/ckoehn/helm-values-tidy/internal/analyze"
	"github.com/ckoehn/helm-values-tidy/internal/report"
)

func TestResolveVersion(t *testing.T) {
	withVersion := func(v string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: v}}
	}
	tests := []struct {
		name    string
		ldflags string
		info    *debug.BuildInfo
		want    string
	}{
		{"ldflags wins", "v0.1.0", withVersion("v0.0.9"), "v0.1.0"},
		{"module version", "", withVersion("v0.1.0"), "v0.1.0"},
		{"devel", "", withVersion("(devel)"), "dev"},
		{"empty module version", "", withVersion(""), "dev"},
		{"no build info", "", nil, "dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveVersion(tt.ldflags, tt.info); got != tt.want {
				t.Errorf("resolveVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunPrintsVersion(t *testing.T) {
	for _, flag := range []string{"-V", "--tool-version"} {
		var out bytes.Buffer
		// No CHART or -f needed: the version flag short-circuits validation.
		if err := run([]string{flag}, &out); err != nil {
			t.Fatalf("run(%s): %v", flag, err)
		}
		if !strings.HasPrefix(out.String(), "helm-values-tidy ") {
			t.Errorf("run(%s) output = %q", flag, out.String())
		}
	}
}

func TestParseKinds(t *testing.T) {
	tests := []struct {
		in      []string
		want    []analyze.Kind
		wantErr bool
	}{
		{nil, []analyze.Kind{}, false},
		{[]string{"unknown"}, []analyze.Kind{analyze.Unknown}, false},
		{[]string{"Redundant", " unknown "}, []analyze.Kind{analyze.Redundant, analyze.Unknown}, false},
		{[]string{"bogus"}, nil, true},
		{[]string{"unknown", ""}, nil, true},
	}
	for _, tt := range tests {
		got, err := parseKinds(tt.in)
		if (err != nil) != tt.wantErr || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseKinds(%q) = %v, %v; want %v, err=%v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestRunFailOn(t *testing.T) {
	clean := filepath.Join(t.TempDir(), "clean.yaml")
	if err := os.WriteFile(clean, []byte("replicaCount: 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const mixed = "testdata/values.yaml" // has unknown and redundant values
	tests := []struct {
		name     string
		args     []string
		wantFail bool   // *findingsError (exit 2)
		wantErr  bool   // any other error (exit 1)
		wantMsg  string // substring of the findingsError message
	}{
		{"no flag", []string{"-f", mixed}, false, false, ""},
		{"unknown", []string{"-f", mixed, "--fail-on", "unknown"}, true, false, "4 unknown"},
		{"redundant", []string{"-f", mixed, "--fail-on", "redundant"}, true, false, "9 redundant"},
		{"both comma", []string{"-f", mixed, "--fail-on", "unknown,redundant"}, true, false, "4 unknown, 9 redundant"},
		{"both repeated", []string{"-f", mixed, "--fail-on", "redundant", "--fail-on", "unknown"}, true, false, "9 redundant, 4 unknown"},
		{"json", []string{"-f", mixed, "-o", "json", "--fail-on", "unknown"}, true, false, "4 unknown"},
		{"no schema", []string{"-f", mixed, "--no-schema", "--fail-on", "unknown"}, true, false, "9 unknown"},
		{"clean", []string{"-f", clean, "--fail-on", "unknown,redundant"}, false, false, ""},
		{"bad kind", []string{"-f", mixed, "--fail-on", "bogus"}, false, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			err := run(append(tt.args, "--free-form", "nodeSelector", "--free-form", "*.labels", "testdata/parent"), &out)
			var fe *findingsError
			isFail := errors.As(err, &fe)
			switch {
			case isFail != tt.wantFail:
				t.Fatalf("findingsError = %v, want %v (err: %v)", isFail, tt.wantFail, err)
			case !isFail && (err != nil) != tt.wantErr:
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if isFail && !strings.Contains(fe.Error(), tt.wantMsg) {
				t.Errorf("message %q doesn't contain %q", fe.Error(), tt.wantMsg)
			}
			if !tt.wantErr && !strings.Contains(out.String(), "parent@1.0.0") {
				t.Errorf("report missing from stdout:\n%s", out.String())
			}
		})
	}
}

// demoArgs are the flags `make demo` uses, so testdata/values.yaml's
// comments apply.
var demoArgs = []string{"--free-form", "nodeSelector", "--free-form", "*.labels", "testdata/parent"}

func analyzeFile(t *testing.T, file string) report.Report {
	t.Helper()
	var out bytes.Buffer
	if err := run(append([]string{"-o", "json", "-f", file}, demoArgs...), &out); err != nil {
		t.Fatal(err)
	}
	var r report.Report
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRunWrite(t *testing.T) {
	src, err := os.ReadFile("testdata/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "values.yaml")
	if err := os.WriteFile(file, src, 0o640); err != nil {
		t.Fatal(err)
	}
	before := analyzeFile(t, file)

	var out bytes.Buffer
	if err := run(append([]string{"-w", "-f", file}, demoArgs...), &out); err != nil {
		t.Fatal(err)
	}
	after := analyzeFile(t, file)
	if len(after.Redundant) != 0 {
		t.Errorf("redundant values left: %v", after.Redundant)
	}
	if !reflect.DeepEqual(after.Unknown, before.Unknown) {
		t.Errorf("unknown changed:\n%v\nwant\n%v", after.Unknown, before.Unknown)
	}

	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	// Every remaining line is unchanged from the original, in order, and only
	// lines marked redundant were removed.
	orig := strings.SplitAfter(string(src), "\n")
	i := 0
	for _, l := range strings.SplitAfter(string(got), "\n") {
		for i < len(orig) && orig[i] != l {
			if !strings.Contains(orig[i], "# redundant") {
				t.Errorf("removed a line not marked redundant: %q", orig[i])
			}
			i++
		}
		if i == len(orig) {
			t.Fatalf("line %q not in the original, or out of order", l)
		}
		i++
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("permissions not kept: %v %v", info.Mode(), err)
	}
}

func TestRunWriteNeedsOneFile(t *testing.T) {
	for _, args := range [][]string{
		{"-w", "testdata/parent"},
		{"-w", "-f", "testdata/values.yaml", "-f", "testdata/values.yaml", "testdata/parent"},
	} {
		if err := run(args, io.Discard); err == nil || !strings.Contains(err.Error(), "values file") {
			t.Errorf("run(%q) = %v, want a values-file error", args, err)
		}
	}
}
