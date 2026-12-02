// Package write removes keys from a YAML values file by deleting their
// lines, leaving every other byte of the file unchanged.
//
// It uses go.yaml.in/yaml/v3 only to find where keys are; values are never
// read with it.
package write

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Reasons a key is kept in the file.
const (
	ReasonFlow     = "inside a flow mapping"
	ReasonAnchor   = "uses YAML anchors/aliases"
	ReasonNotFound = "not found in file"
)

// Kept is a path that Remove left in place.
type Kept struct {
	Path   []string
	Reason string
}

// Result is the outcome of Remove.
type Result struct {
	// Out is the new file content.
	Out []byte
	// Removed lists the requested paths that were removed, in input order.
	Removed [][]string
	// Kept lists the requested paths that were left in place, in input order.
	Kept []Kept
}

// Remove deletes the keys at paths from the YAML document src. Each key goes
// with its value lines and the comment lines directly above it at the same
// indentation. A map whose keys are all removed is removed as well, because
// an empty key would be null, which Helm treats as "remove the default".
// Keys in flow mappings, keys involving anchors or aliases, and keys that
// aren't in the file are kept. A file with several documents is an error.
func Remove(src []byte, paths [][]string) (Result, error) {
	root, err := parse(src)
	if err != nil {
		return Result{}, err
	}

	var (
		res    Result
		marked = map[*yaml.Node]*yaml.Node{} // key -> value of pairs to delete
		owner  = map[*yaml.Node]*pair{}      // mapping -> pair whose value it is
	)
	for _, path := range paths {
		p, reason := find(root, path, owner)
		if reason != "" {
			res.Kept = append(res.Kept, Kept{Path: path, Reason: reason})
			continue
		}
		marked[p.key()] = p.value()
		res.Removed = append(res.Removed, path)
	}
	promoteEmptied(marked, owner)

	lines := splitLines(src)
	drop := make([]bool, len(lines))
	for key, value := range marked {
		start, end := extent(lines, key, value)
		for i := start; i <= end; i++ {
			drop[i] = true
		}
	}
	collapseBlanks(lines, drop)
	var out bytes.Buffer
	for i, l := range lines {
		if !drop[i] {
			out.WriteString(l)
		}
	}
	res.Out = out.Bytes()
	return res, nil
}

// pair is a key/value entry of a block mapping.
type pair struct {
	mapping *yaml.Node
	index   int   // index of the key in mapping.Content
	up      *pair // the pair whose value is mapping; nil for the root
}

func (p *pair) key() *yaml.Node   { return p.mapping.Content[p.index] }
func (p *pair) value() *yaml.Node { return p.mapping.Content[p.index+1] }

func parse(src []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(src))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil // empty file
		}
		return nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("file contains several YAML documents")
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, nil
	}
	return doc.Content[0], nil
}

// find locates path in the block mappings below root and records the owner
// of every mapping it passes. It returns a reason if the key can't be removed.
func find(root *yaml.Node, path []string, owner map[*yaml.Node]*pair) (*pair, string) {
	m := root
	var up *pair
	for i, seg := range path {
		switch {
		case m == nil:
			return nil, ReasonNotFound
		case m.Kind == yaml.AliasNode || m.Anchor != "":
			return nil, ReasonAnchor
		case m.Kind != yaml.MappingNode:
			return nil, ReasonNotFound
		case m.Style&yaml.FlowStyle != 0:
			return nil, ReasonFlow
		}
		if _, seen := owner[m]; !seen {
			owner[m] = up
		}
		idx, merge := -1, false
		for j := 0; j+1 < len(m.Content); j += 2 {
			k := m.Content[j]
			if k.Kind == yaml.ScalarNode && k.Tag == "!!merge" {
				merge = true
			}
			if k.Kind == yaml.ScalarNode && k.Value == seg {
				idx = j
			}
		}
		if idx < 0 {
			if merge {
				return nil, ReasonAnchor // may come from a merged alias
			}
			return nil, ReasonNotFound
		}
		p := &pair{mapping: m, index: idx, up: up}
		if p.key().Anchor != "" {
			return nil, ReasonAnchor
		}
		if i == len(path)-1 {
			if hasAnchorOrAlias(p.value()) {
				return nil, ReasonAnchor
			}
			return p, ""
		}
		m, up = p.value(), p
	}
	return nil, ReasonNotFound
}

func hasAnchorOrAlias(n *yaml.Node) bool {
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		return true
	}
	for _, c := range n.Content {
		if hasAnchorOrAlias(c) {
			return true
		}
	}
	return false
}

// promoteEmptied marks the parent key of every mapping whose keys are all
// marked, repeating until nothing changes.
func promoteEmptied(marked map[*yaml.Node]*yaml.Node, owner map[*yaml.Node]*pair) {
	for changed := true; changed; {
		changed = false
		for m, up := range owner {
			if up == nil || marked[up.key()] != nil || len(m.Content) == 0 {
				continue
			}
			all := true
			for j := 0; j < len(m.Content); j += 2 {
				if marked[m.Content[j]] == nil {
					all = false
					break
				}
			}
			if all {
				marked[up.key()] = up.value()
				changed = true
			}
		}
	}
}

// splitLines splits src into lines that keep their line endings.
func splitLines(src []byte) []string {
	s := string(src)
	var lines []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, s)
			break
		}
		lines = append(lines, s[:i+1])
		s = s[i+1:]
	}
	return lines
}

// extent returns the first and last line index (0-based, inclusive) that
// belong to the key/value pair starting at key.
func extent(lines []string, key, value *yaml.Node) (int, int) {
	indent := key.Column - 1
	start := key.Line - 1

	// Head comment: comment lines directly above at the same indentation,
	// unless they start the file (a file header).
	top := start
	for top > 0 && isComment(lines[top-1]) && indentOf(lines[top-1]) == indent {
		top--
	}
	if top > 0 {
		start = top
	}

	end := key.Line - 1
	if value != nil && value.Style&yaml.FlowStyle != 0 {
		end = flowEnd(lines, value)
	}
	blockSeq := value != nil && value.Kind == yaml.SequenceNode &&
		value.Style&yaml.FlowStyle == 0 && value.Column-1 == indent
	last := end
	for i := end + 1; i < len(lines); i++ {
		l := lines[i]
		if isBlank(l) {
			continue
		}
		ind := indentOf(l)
		t := strings.TrimSpace(l)
		switch {
		case ind > indent:
		case ind == indent && blockSeq && (t == "-" || strings.HasPrefix(t, "- ")):
		default:
			return start, last
		}
		last = i
	}
	return start, last
}

// flowEnd returns the line on which the flow collection starting at n ends,
// by matching brackets outside quotes and comments.
func flowEnd(lines []string, n *yaml.Node) int {
	depth := 0
	for i := n.Line - 1; i < len(lines); i++ {
		l := lines[i]
		from := 0
		if i == n.Line-1 {
			from = n.Column - 1
		}
		var quote byte
		for j := from; j < len(l); j++ {
			c := l[j]
			switch {
			case quote == '"' && c == '\\':
				j++ // skip the escaped character
			case quote != 0:
				if c == quote {
					quote = 0
				}
			case c == '"' || c == '\'':
				quote = c
			case c == '#' && (j == 0 || l[j-1] == ' ' || l[j-1] == '\t'):
				j = len(l)
			case c == '[' || c == '{':
				depth++
			case c == ']' || c == '}':
				depth--
				if depth == 0 {
					return i
				}
			}
		}
	}
	return n.Line - 1
}

func isComment(l string) bool {
	return strings.HasPrefix(strings.TrimSpace(l), "#")
}

func indentOf(l string) int {
	return len(l) - len(strings.TrimLeft(l, " "))
}

// collapseBlanks also drops the blank line after a removed run if the run
// was surrounded by blank lines or started the file, so removing a section
// doesn't leave a double blank line or a leading blank line behind.
func collapseBlanks(lines []string, drop []bool) {
	for i := 0; i < len(lines); i++ {
		if !drop[i] {
			continue
		}
		start := i
		for i+1 < len(lines) && drop[i+1] {
			i++
		}
		next := i + 1
		if next >= len(lines) || !isBlank(lines[next]) {
			continue
		}
		if start == 0 || isBlank(lines[start-1]) {
			drop[next] = true
			i = next
		}
	}
}

func isBlank(l string) bool {
	return strings.TrimSpace(l) == ""
}
