package schema

import (
	"sort"
	"strings"
	"testing"
)

// dump renders n compactly: "nil", or "{a b:{…}}" with a leading "*" when
// open. A declared key without structure shows just its name.
func dump(n *Node) string {
	if n == nil {
		return "nil"
	}
	keys := make([]string, 0, len(n.Props))
	for k := range n.Props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		c := n.Props[k]
		if c.Open || len(c.Props) > 0 {
			parts[i] = k + ":" + dump(c)
		} else {
			parts[i] = k
		}
	}
	s := "{" + strings.Join(parts, " ") + "}"
	if n.Open {
		s = "*" + s
	}
	return s
}

func TestParse(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"empty document", `{}`, "nil"},
		{"root without properties is not open", `{"type": "object"}`, "nil"},
		{"properties", `{"properties": {"a": {"type": "string"}, "b": {"type": "integer"}}}`, "{a:*{} b:*{}}"},
		{"nested", `{"properties": {"a": {"properties": {"b": {"type": "string"}}}}}`, "{a:{b:*{}}}"},
		{"additionalProperties true",
			`{"properties": {"a": {"properties": {"x": {"type": "string"}}, "additionalProperties": true}}}`, "{a:*{x:*{}}}"},
		{"additionalProperties schema",
			`{"properties": {"a": {"properties": {"x": {"type": "string"}}, "additionalProperties": {"type": "string"}}}}`, "{a:*{x:*{}}}"},
		{"additionalProperties false",
			`{"properties": {"a": {"type": "object", "additionalProperties": false}}}`, "{a}"},
		{"properties without additionalProperties are closed",
			`{"properties": {"a": {"properties": {"x": {"type": "string"}}}}}`, "{a:{x:*{}}}"},
		{"patternProperties", `{"properties": {"a": {"patternProperties": {"^x": {}}}}}`, "{a:*{}}"},
		{"type object without properties", `{"properties": {"a": {"type": "object"}}}`, "{a:*{}}"},
		{"bare property", `{"properties": {"a": {}}}`, "{a:*{}}"},
		{"boolean property schema", `{"properties": {"a": true, "b": false}}`, "{a:*{} b}"},
		{"ref definitions",
			`{"properties": {"a": {"$ref": "#/definitions/x"}}, "definitions": {"x": {"properties": {"y": {"type": "string"}}}}}`,
			"{a:{y:*{}}}"},
		{"ref $defs at root",
			`{"$ref": "#/$defs/root", "$defs": {"root": {"properties": {"y": {"type": "string"}}}}}`, "{y:*{}}"},
		{"ref to open map", `{"properties": {"a": {"$ref": "#/$defs/m"}}, "$defs": {"m": {"type": "object"}}}`, "{a:*{}}"},
		{"escaped pointer",
			`{"properties": {"a": {"$ref": "#/$defs/x~1y~0z"}}, "$defs": {"x/y~z": {"properties": {"b": {}}}}}`, "{a:{b:*{}}}"},
		{"ref cycle",
			`{"properties": {"a": {"$ref": "#/$defs/n"}}, "$defs": {"n": {"properties": {"next": {"$ref": "#/$defs/n"}}}}}`,
			"{a:{next:*{}}}"},
		{"remote ref gives no information",
			`{"properties": {"a": {"$ref": "https://example.com/s.json", "additionalProperties": false}}}`, "{a}"},
		{"missing ref target", `{"properties": {"a": {"$ref": "#/$defs/nope", "additionalProperties": false}}}`, "{a}"},
		{"allOf merges branches",
			`{"properties": {"a": {"allOf": [{"properties": {"x": {}}}, {"properties": {"y": {}}}, {"required": ["x"]}]}}}`,
			"{a:{x:*{} y:*{}}}"},
		{"anyOf open if any branch is open",
			`{"properties": {"a": {"anyOf": [{"properties": {"x": {}}}, {"properties": {"y": {}}, "additionalProperties": true}]}}}`,
			"{a:*{x:*{} y:*{}}}"},
		{"oneOf scalar branches", `{"properties": {"a": {"oneOf": [{"type": "integer"}, {"type": "null"}]}}}`, "{a:*{}}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n, err := Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if got := dump(n); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	if _, err := Parse([]byte(`{"properties": `)); err == nil {
		t.Fatal("want error for invalid JSON")
	}
}

func TestMerge(t *testing.T) {
	a := &Node{Props: map[string]*Node{"x": {Props: map[string]*Node{"p": {}}}}}
	b := &Node{Open: true, Props: map[string]*Node{"x": {Props: map[string]*Node{"q": {}}}, "y": {}}}
	if got, want := dump(a.Merge(b)), "*{x:{p q} y}"; got != want {
		t.Errorf("Merge = %s, want %s", got, want)
	}
	if got := dump(a); got != "{x:{p}}" {
		t.Errorf("Merge modified its receiver: %s", got)
	}
	var nilNode *Node
	if nilNode.Merge(a) != a || a.Merge(nil) != a {
		t.Error("nil should be the identity for Merge")
	}
	if nilNode.Child("x") != nil || nilNode.IsOpen() {
		t.Error("nil node should have no children and not be open")
	}
}
