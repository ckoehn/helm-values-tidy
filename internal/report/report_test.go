package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ckoehn/helm-values-tidy/internal/analyze"
)

func sample() Report {
	return New("demo@1.0.0", []analyze.Finding{
		{Path: "image.tag", Kind: analyze.Redundant, Value: "1.25"},
		{Path: "image.pulPolicy", Kind: analyze.Unknown, Value: "Always", Suggestion: "image.pullPolicy"},
		{Path: "legacyKey", Kind: analyze.Unknown, Value: float64(1)},
	})
}

func TestWriteText(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteText(&buf, sample()); err != nil {
		t.Fatal(err)
	}
	want := `Chart: demo@1.0.0

Redundant (equal to chart default): 1
  image.tag = 1.25

Unknown (not defined by chart): 2
  image.pulPolicy = Always  (did you mean image.pullPolicy?)
  legacyKey = 1
`
	if got := buf.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriteJSONSuggestion(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, sample()); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if n := strings.Count(got, `"suggestion"`); n != 1 {
		t.Errorf("want exactly one suggestion field, got %d:\n%s", n, got)
	}
	if !strings.Contains(got, `"suggestion": "image.pullPolicy"`) {
		t.Errorf("missing suggestion:\n%s", got)
	}
}
