package write

import (
	"reflect"
	"strings"
	"testing"
)

func p(s ...string) []string { return s }

func TestRemove(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		paths [][]string
		want  string
		kept  []Kept
	}{
		{"top-level scalar",
			"a: 1\nb: 2\n", [][]string{p("a")},
			"b: 2\n", nil},
		{"nested scalar",
			"image:\n  repository: nginx\n  tag: x\n", [][]string{p("image", "repository")},
			"image:\n  tag: x\n", nil},
		{"block list",
			"ports:\n  - 80\n  - 443\nb: 1\n", [][]string{p("ports")},
			"b: 1\n", nil},
		{"list at key indentation",
			"ports:\n- 80\n- 443\nb: 1\n", [][]string{p("ports")},
			"b: 1\n", nil},
		{"flow list",
			"a: 1\nports: [80, 443]   # comment\nb: 1\n", [][]string{p("ports")},
			"a: 1\nb: 1\n", nil},
		{"multi-line flow list",
			"ports: [\n  80, \"]\\\"\",\n]\nb: 1\n", [][]string{p("ports")},
			"b: 1\n", nil},
		{"block literal",
			"script: |\n  echo hi\n\n  echo there\nb: 1\n", [][]string{p("script")},
			"b: 1\n", nil},
		{"quoted key",
			"nodeSelector:\n  \"kubernetes.io/os\": linux\n  disk: ssd\n", [][]string{p("nodeSelector", "kubernetes.io/os")},
			"nodeSelector:\n  disk: ssd\n", nil},
		{"head comment removed",
			"a: 1\n# about b\n# more\nb: 2\nc: 3\n", [][]string{p("b")},
			"a: 1\nc: 3\n", nil},
		{"comment separated by blank line kept",
			"a: 1\n\n# section\n\nb: 2\n", [][]string{p("b")},
			"a: 1\n\n# section\n\n", nil},
		{"file header kept",
			"# header\nb: 2\nc: 3\n", [][]string{p("b")},
			"# header\nc: 3\n", nil},
		{"deeper comment above is not a head comment",
			"a:\n  x: 1\n  # end of a\nb: 2\n", [][]string{p("b")},
			"a:\n  x: 1\n  # end of a\n", nil},
		{"blank lines between sections kept",
			"a: 1\n\nb:\n  x: 1\n\nc: 3\n", [][]string{p("b")},
			"a: 1\n\nc: 3\n", nil},
		{"no leading blank line left",
			"b: 1\n\nc: 3\n", [][]string{p("b")},
			"c: 3\n", nil},
		{"single blank separator kept",
			"a: 1\nb: 2\n\nc: 3\n", [][]string{p("b")},
			"a: 1\n\nc: 3\n", nil},
		{"sibling line comment kept",
			"image:\n  repository: nginx  # gone\n  tag: x  # stays\n", [][]string{p("image", "repository")},
			"image:\n  tag: x  # stays\n", nil},
		{"emptied parent removed",
			"a: 1\nimage:\n  repository: nginx\n  tag: x\nb: 2\n", [][]string{p("image", "repository"), p("image", "tag")},
			"a: 1\nb: 2\n", nil},
		{"emptied parents removed recursively",
			"a: 1\nx:\n  y:\n    z: 1\n", [][]string{p("x", "y", "z")},
			"a: 1\n", nil},
		{"parent with remaining key kept",
			"x:\n  y:\n    z: 1\n  w: 2\n", [][]string{p("x", "y", "z")},
			"x:\n  w: 2\n", nil},
		{"whole file",
			"a: 1\n", [][]string{p("a")},
			"", nil},
		{"flow mapping kept",
			"image: {repository: nginx, tag: x}\n", [][]string{p("image", "repository")},
			"image: {repository: nginx, tag: x}\n", []Kept{{p("image", "repository"), ReasonFlow}}},
		{"anchored value kept",
			"a: &x {b: 1}\nc: *x\n", [][]string{p("a")},
			"a: &x {b: 1}\nc: *x\n", []Kept{{p("a"), ReasonAnchor}}},
		{"below anchor kept",
			"a: &x\n  b: 1\n  d: 2\nc: *x\n", [][]string{p("a", "b")},
			"a: &x\n  b: 1\n  d: 2\nc: *x\n", []Kept{{p("a", "b"), ReasonAnchor}}},
		{"alias kept",
			"a: &x\n  b: 1\nc: *x\n", [][]string{p("c")},
			"a: &x\n  b: 1\nc: *x\n", []Kept{{p("c"), ReasonAnchor}}},
		{"via merge key kept",
			"base: &b\n  x: 1\nc:\n  <<: *b\n  y: 2\n", [][]string{p("c", "x")},
			"base: &b\n  x: 1\nc:\n  <<: *b\n  y: 2\n", []Kept{{p("c", "x"), ReasonAnchor}}},
		{"missing path kept",
			"a: 1\n", [][]string{p("b"), p("a", "x")},
			"a: 1\n", []Kept{{p("b"), ReasonNotFound}, {p("a", "x"), ReasonNotFound}}},
		{"CRLF",
			"a: 1\r\nb: 2\r\nc: 3\r\n", [][]string{p("b")},
			"a: 1\r\nc: 3\r\n", nil},
		{"no trailing newline",
			"a: 1\nb: 2", [][]string{p("a")},
			"b: 2", nil},
		{"empty file",
			"", [][]string{p("a")},
			"", []Kept{{p("a"), ReasonNotFound}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Remove([]byte(tt.in), tt.paths)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(res.Out); got != tt.want {
				t.Errorf("output:\n%q\nwant:\n%q", got, tt.want)
			}
			if !reflect.DeepEqual(res.Kept, tt.kept) {
				t.Errorf("kept = %v, want %v", res.Kept, tt.kept)
			}
			if want := len(tt.paths) - len(tt.kept); len(res.Removed) != want {
				t.Errorf("removed %d paths, want %d", len(res.Removed), want)
			}
		})
	}
}

func TestRemoveSeveralDocuments(t *testing.T) {
	_, err := Remove([]byte("a: 1\n---\nb: 2\n"), [][]string{p("a")})
	if err == nil || !strings.Contains(err.Error(), "several YAML documents") {
		t.Fatalf("err = %v, want several documents error", err)
	}
}
