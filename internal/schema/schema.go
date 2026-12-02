// Package schema extracts the structure of a chart's values.schema.json:
// which keys it declares and which maps it leaves open for arbitrary keys.
// It never validates values.
package schema

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Node describes one level of a values schema. A nil *Node means the schema
// says nothing about that level.
type Node struct {
	// Props holds the keys the schema declares at this level. Values are
	// never nil; a declared key without known structure has an empty Node.
	Props map[string]*Node
	// Open reports whether keys not in Props are allowed, because of
	// additionalProperties, patternProperties, or a property schema that
	// declares no properties at all (e.g. {"type": "object"} or {}).
	Open bool
}

// Child returns the node for a declared key, or nil if key isn't declared.
func (n *Node) Child(key string) *Node {
	if n == nil {
		return nil
	}
	return n.Props[key]
}

// IsOpen reports whether n allows undeclared keys. It is false for nil.
func (n *Node) IsOpen() bool {
	return n != nil && n.Open
}

// Merge returns the union of n and o: the keys of both (merged recursively)
// and Open if either is open. Neither input is modified; nil is the identity.
func (n *Node) Merge(o *Node) *Node {
	if n == nil {
		return o
	}
	if o == nil {
		return n
	}
	out := &Node{Open: n.Open || o.Open}
	if len(n.Props)+len(o.Props) > 0 {
		out.Props = make(map[string]*Node, len(n.Props)+len(o.Props))
		for k, c := range n.Props {
			out.Props[k] = c
		}
		for k, c := range o.Props {
			out.Props[k] = out.Props[k].Merge(c)
		}
	}
	return out
}

// Parse reads a JSON schema document. Local $refs ("#/…") are resolved,
// allOf/anyOf/oneOf branches are merged, and remote or cyclic $refs are
// treated as giving no information. It returns nil if the document says
// nothing about the structure of the values.
func Parse(data []byte) (*Node, error) {
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	p := parser{root: root, active: map[string]bool{}}
	// The root isn't a property schema: a root without properties tells us
	// nothing, rather than making every top-level key acceptable.
	return p.node(root, false), nil
}

type parser struct {
	root   any
	active map[string]bool // $refs being resolved, to stop cycles
}

// node converts the schema s. property is true for the schema of a declared
// key, where a schema without properties (and not additionalProperties:
// false) allows any keys.
func (p *parser) node(s any, property bool) *Node {
	m, ok := s.(map[string]any)
	if !ok {
		// The boolean schema true accepts anything.
		if b, ok := s.(bool); ok && b && property {
			return &Node{Open: true}
		}
		return nil
	}

	var n *Node
	if ref, ok := m["$ref"].(string); ok {
		n = n.Merge(p.ref(ref))
	}
	for _, kw := range []string{"allOf", "anyOf", "oneOf"} {
		branches, _ := m[kw].([]any)
		for _, b := range branches {
			n = n.Merge(p.node(b, false))
		}
	}
	if props, ok := m["properties"].(map[string]any); ok && len(props) > 0 {
		own := &Node{Props: make(map[string]*Node, len(props))}
		for k, ps := range props {
			c := p.node(ps, true)
			if c == nil {
				c = &Node{}
			}
			own.Props[k] = c
		}
		n = n.Merge(own)
	}

	additional, hasAdditional := m["additionalProperties"]
	closed := hasAdditional && additional == false
	pattern, _ := m["patternProperties"].(map[string]any)
	open := (hasAdditional && !closed) || len(pattern) > 0 ||
		(property && !closed && (n == nil || len(n.Props) == 0))
	if open {
		n = n.Merge(&Node{Open: true})
	}
	return n
}

// ref resolves a local JSON pointer reference such as "#/$defs/image".
func (p *parser) ref(ref string) *Node {
	if ref != "#" && !strings.HasPrefix(ref, "#/") {
		return nil // remote or anchor reference: not followed
	}
	if p.active[ref] {
		return nil
	}
	target, ok := p.resolve(strings.TrimPrefix(ref, "#"))
	if !ok {
		return nil
	}
	p.active[ref] = true
	defer delete(p.active, ref)
	return p.node(target, false)
}

func (p *parser) resolve(pointer string) (any, bool) {
	cur := p.root
	if pointer == "" {
		return cur, true
	}
	for _, tok := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		tok = strings.NewReplacer("~1", "/", "~0", "~").Replace(tok)
		switch c := cur.(type) {
		case map[string]any:
			v, ok := c[tok]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			i, err := strconv.Atoi(tok)
			if err != nil || i < 0 || i >= len(c) {
				return nil, false
			}
			cur = c[i]
		default:
			return nil, false
		}
	}
	return cur, true
}
