package defaults

import (
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/chartutil"
)

func TestBuild(t *testing.T) {
	c, err := loader.Load("../../testdata/parent")
	if err != nil {
		t.Fatal(err)
	}
	d := chartutil.Values(Build(c))

	tests := []struct {
		path string
		want any
	}{
		{"replicaCount", float64(1)},
		{"db.port", float64(5433)},          // parent overrides subchart default
		{"db.user", "admin"},                // subchart default under alias
		{"db.enabled", false},               // parent-only key
		{"global.region", "eu"},             // parent global
		{"global.storageClass", "standard"}, // subchart global
		{"db.labels.app", "child"},          // subchart map default under alias
	}
	for _, tt := range tests {
		got, err := d.PathValue(tt.path)
		if err != nil {
			t.Errorf("%s: %v", tt.path, err)
			continue
		}
		if got != tt.want {
			t.Errorf("%s = %v, want %v", tt.path, got, tt.want)
		}
	}

	if _, ok := d["child"]; ok {
		t.Error("aliased subchart should not appear under its chart name")
	}
	if ns, _ := d["nodeSelector"].(map[string]any); ns["kubernetes.io/os"] != "linux" {
		t.Errorf("nodeSelector = %v, want kubernetes.io/os: linux", d["nodeSelector"])
	}
	if _, ok := d["extra"]; !ok {
		t.Error("null default key should be kept")
	}
}

func TestSchema(t *testing.T) {
	c, err := loader.Load("../../testdata/parent")
	if err != nil {
		t.Fatal(err)
	}
	n, warns := Schema(c)
	if len(warns) > 0 {
		t.Fatalf("unexpected warnings: %v", warns)
	}
	declared := [][]string{
		{"image", "digest"},         // parent, via $ref
		{"serviceAccount", "name"},  // parent
		{"db", "tls", "enabled"},    // subchart schema under alias
		{"global", "clusterDomain"}, // subchart global merged into top level
		{"db", "global", "clusterDomain"},
	}
	for _, path := range declared {
		node := n
		for _, k := range path {
			node = node.Child(k)
		}
		if node == nil {
			t.Errorf("%v not declared", path)
		}
	}
	if n.Child("child") != nil {
		t.Error("aliased subchart schema should not appear under its chart name")
	}
	if !n.Child("env").IsOpen() || !n.Child("commonLabels").IsOpen() {
		t.Error("env and commonLabels should be open")
	}
	if n.IsOpen() || n.Child("db").IsOpen() || n.Child("db").Child("tls").IsOpen() {
		t.Error("root, db and db.tls should not be open")
	}
}

func TestSchemaInvalid(t *testing.T) {
	c, err := loader.Load("../../testdata/parent")
	if err != nil {
		t.Fatal(err)
	}
	c.Dependencies()[0].Schema = []byte(`{not json`)
	n, warns := Schema(c)
	if len(warns) != 1 || !strings.Contains(warns[0], "chart child: values.schema.json") {
		t.Fatalf("warnings = %q, want one about chart child", warns)
	}
	if n.Child("db") != nil || n.Child("image").Child("digest") == nil {
		t.Error("broken subchart schema should be skipped, parent schema kept")
	}
}
